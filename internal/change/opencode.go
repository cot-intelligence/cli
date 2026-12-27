package change

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/jsonc"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/guard"
	"github.com/cot-intelligence/cli/internal/permission"
	"github.com/cot-intelligence/cli/internal/session"
)

const (
	openRules = "permissions"
	openLimit = "tool_output"
)

var openConfigs = []string{"opencode.json", "opencode.jsonc"}

// OpenCode is the setup of OpenCode.
type OpenCode struct {
	// ConfigDir is usually ~/.config/opencode, and ClaudeDir ~/.claude, some of
	// which OpenCode reads too.
	ConfigDir, ClaudeDir string
	// Outdated reports whether it is version 1, which has other settings. It is
	// only asked when that matters. Nil means that it is not.
	Outdated func() (bool, error)
}

// Name implements Target.
func (OpenCode) Name() string { return session.OpenCode }

func (o OpenCode) place(fix finding.Fix, taken []string) (string, finding.Fix) {
	fix = forOpenCode(fix)
	dir, claude := o.ConfigDir, o.ClaudeDir
	if fix.Dir != "" {
		dir, claude = filepath.Join(fix.Dir, ".opencode"), filepath.Join(fix.Dir, ".claude")
	}
	switch fix.Kind {
	case finding.Instruction:
		return o.instructions(fix.Dir, taken), fix
	case finding.Command:
		return filepath.Join(dir, "commands", fix.Name+".md"), fix
	case finding.Skill:
		if shared := filepath.Join(claude, "skills", fix.Name, "SKILL.md"); slices.Contains(taken, shared) {
			return shared, fix // OpenCode reads the skills of Claude Code too
		}
		return filepath.Join(dir, "skills", fix.Name, "SKILL.md"), fix
	case finding.Setting, finding.Guard:
		for _, name := range openConfigs {
			if path := filepath.Join(dir, name); isFile(path) {
				return path, fix
			}
		}
		return filepath.Join(dir, openConfigs[0]), fix
	}
	return "", fix
}

// instructions returns the file that OpenCode reads. Without an AGENTS.md that
// is CLAUDE.md, which a new AGENTS.md would put out of use.
func (o OpenCode) instructions(project string, taken []string) string {
	own, shared := filepath.Join(o.ConfigDir, "AGENTS.md"), filepath.Join(o.ClaudeDir, "CLAUDE.md")
	if project != "" {
		own, shared = filepath.Join(project, "AGENTS.md"), filepath.Join(project, "CLAUDE.md")
	}
	if !isFile(own) && (isFile(shared) || slices.Contains(taken, shared)) {
		return shared
	}
	return own
}

// forOpenCode returns the fix in a form that OpenCode has. It cannot run the
// hooks of a guard, so those become an instruction.
func forOpenCode(fix finding.Fix) finding.Fix {
	if g := guard.Find(fix.Name); fix.Kind == finding.Guard && g != nil && g.Instruction != "" {
		return finding.Fix{Kind: finding.Instruction, About: fix.About, Dir: fix.Dir, Text: g.Instruction}
	}
	return fix
}

// add adds rules or a limit to a config of OpenCode.
func (o OpenCode) add(path, text string, fix finding.Fix) (Settings, string, error) {
	var added Settings
	if o.Outdated != nil {
		if old, err := o.Outdated(); err != nil {
			return added, "", fmt.Errorf("find the version of OpenCode: %w", err)
		} else if old {
			return added, "", errors.New("your OpenCode is version 1, which has no such settings. Update it first")
		}
	}
	if strings.TrimSpace(text) == "" {
		text = "{}\n"
	}
	if !json.Valid([]byte(text)) || !gjson.Parse(text).IsObject() {
		return added, "", errors.New("it has comments or is not valid JSON, so cot leaves it alone")
	}
	e := editor{text: text}
	if g := guard.Find(fix.Name); fix.Kind == finding.Guard && g != nil {
		if gjson.Get(text, openLimit).Exists() {
			return added, "", errSet
		}
		added.OpenLimit = g.OutputLimit
		e.set(openLimit, map[string]int{"max_bytes": g.OutputLimit})
		return added, tidy(text, e.text), e.err
	}

	if list := gjson.Get(text, openRules); list.Exists() && !list.IsArray() {
		return added, "", errors.New("its permissions are not a list, so cot leaves it alone")
	}
	var raw []json.RawMessage
	for _, r := range gjson.Get(text, openRules).Array() {
		raw = append(raw, json.RawMessage(r.Raw))
	}
	rules := permission.Rules(text)
	insert := func(at int, r permission.Rule) error {
		data, err := encode(r)
		if err != nil {
			return err
		}
		rules, raw = slices.Insert(rules, at, r), slices.Insert(raw, at, data)
		added.OpenRules = append(added.OpenRules, data)
		return nil
	}
	for _, ask := range openCodeRules(fix.Ask, permission.Ask) {
		if slices.Contains(rules, ask) {
			continue
		}
		at, err := beforeDenied(rules, ask)
		if err == nil && slices.ContainsFunc(o.deniedElsewhere(path, text, fix.Dir), ask.Overlaps) {
			err = errLoosens
		}
		if err == nil {
			err = insert(at, ask)
		}
		if err != nil {
			return Settings{}, "", err
		}
	}
	for _, deny := range openCodeRules(fix.Deny, permission.Deny) {
		if !slices.Contains(rules, deny) {
			if err := insert(len(rules), deny); err != nil {
				return Settings{}, "", err
			}
		}
	}
	if len(added.OpenRules) == 0 {
		return added, "", errSet
	}
	e.set(openRules, raw)
	return added, tidy(text, e.text), e.err
}

func openCodeRules(rules []string, effect string) []permission.Rule {
	var all []permission.Rule
	for _, rule := range rules {
		for _, r := range permission.ForOpenCode(rule, effect) {
			if !slices.Contains(all, r) {
				all = append(all, r)
			}
		}
	}
	return all
}

var errLoosens = errors.New("it blocks some of this already, and asking first would loosen that")

// beforeDenied finds the place for a rule that asks. The last rule that matches
// wins, so it must come before what is denied, or it would allow that after a yes.
func beforeDenied(rules []permission.Rule, ask permission.Rule) (int, error) {
	at := slices.IndexFunc(rules, func(r permission.Rule) bool { return r.Effect == permission.Deny && r.Overlaps(ask) })
	if at < 0 {
		return len(rules), nil
	}
	if slices.ContainsFunc(rules[at:], func(r permission.Rule) bool { return r.Effect != permission.Deny && r.Overlaps(ask) }) {
		return 0, errLoosens // no place is right
	}
	return at, nil
}

// deniedElsewhere returns what other config files block, and this one in the
// form of OpenCode 1. All of that can come before the rules in this file.
func (o OpenCode) deniedElsewhere(path, text, project string) []permission.Rule {
	rules := permission.OldRules(text)
	dirs := []string{o.ConfigDir}
	if project != "" {
		dirs = append(dirs, project, filepath.Join(project, ".opencode"))
	}
	for _, dir := range dirs {
		for _, name := range openConfigs {
			other := filepath.Join(dir, name)
			data, err := os.ReadFile(other)
			if err != nil || other == path {
				continue
			}
			config := string(jsonc.ToJSON(data))
			rules = slices.Concat(rules, permission.OldRules(config), permission.Rules(config))
		}
	}
	return slices.DeleteFunc(rules, func(r permission.Rule) bool { return r.Effect != permission.Deny })
}

// removeOpen takes out what was added, unless the person changed it since.
func (e *editor) removeOpen(added Settings) {
	if n := added.OpenLimit; n != 0 {
		limit := gjson.Get(e.text, openLimit)
		if len(limit.Map()) == 1 && limit.Get("max_bytes").Raw == strconv.Itoa(n) {
			e.remove(openLimit)
		}
	}
	if len(added.OpenRules) == 0 || !gjson.Get(e.text, openRules).IsArray() {
		return
	}
	gone := map[string]int{}
	for _, r := range added.OpenRules {
		gone[compact(r)]++
	}
	left := []json.RawMessage{}
	for _, r := range gjson.Get(e.text, openRules).Array() {
		if key := compact([]byte(r.Raw)); gone[key] > 0 {
			gone[key]--
			continue
		}
		left = append(left, json.RawMessage(r.Raw))
	}
	if len(left) == 0 {
		e.remove(openRules)
	} else {
		e.set(openRules, left)
	}
}
