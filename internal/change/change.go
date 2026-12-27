// Package change makes a fix real: it writes to a person's setup of Claude Code
// or OpenCode, and can take exactly that back.
//
// It only ever adds. What is already in a file stays as it is, a file it does
// not understand is left alone, and settings can only become stricter.
package change

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

// ErrChanged means that a file no longer holds what cot wrote.
var ErrChanged = errors.New("it was edited since, so cot leaves it alone")

// Setup is the setup that is changed.
type Setup struct {
	// ConfigDir is that of Claude Code, usually ~/.claude.
	ConfigDir string
	// OpenCodeDir is usually ~/.config/opencode.
	OpenCodeDir string
	// OpenCodeOutdated reports whether it is version 1, which has other settings.
	// It is only asked when that matters. Nil means that it is not.
	OpenCodeOutdated func() (bool, error)
	// Program is the full path of cot, which a guard needs.
	Program string
}

// Receipt says what was done, so that it can be undone.
type Receipt struct {
	Path string `json:"path"`
	// Created is set if the file did not exist before.
	Created bool `json:"created,omitempty"`
	// Text is what was added to a text file.
	Text string `json:"text,omitempty"`
	// Settings is what was added to a settings file.
	Settings *Settings `json:"settings,omitempty"`
	// Also is what the same fix changed for another agent.
	Also []Receipt `json:"also,omitempty"`
}

// Paths returns the files that a fix changes, or none if cot cannot make it.
func (s Setup) Paths(fix finding.Fix) []string {
	var paths []string
	for _, t := range s.targets(fix) {
		paths = append(paths, t.path)
	}
	return paths
}

// target is a file to change, and the fix in the form that belongs there.
type target struct {
	agent, path string
	fix         finding.Fix
}

func (s Setup) targets(fix finding.Fix) []target {
	var targets []target
	claude := ""
	for _, name := range agentsOf(fix) {
		t := target{agent: name, fix: fix}
		if name == session.OpenCode {
			t.fix = forOpenCode(fix)
			t.path = s.openCodePath(t.fix, claude)
		} else {
			t.path = s.claudePath(fix)
			claude = t.path
		}
		if t.path != "" && !slices.ContainsFunc(targets, func(o target) bool { return o.path == t.path }) {
			targets = append(targets, t)
		}
	}
	return targets
}

func (s Setup) claudePath(fix finding.Fix) string {
	dir, settings := s.ConfigDir, "settings.json"
	if fix.Dir != "" {
		// Settings and commands are the person's own way of working, so they do
		// not go into the settings that a team shares.
		dir, settings = filepath.Join(fix.Dir, ".claude"), "settings.local.json"
	}
	switch fix.Kind {
	case finding.Instruction:
		if fix.Dir != "" {
			return projectInstructions(fix.Dir)
		}
		return filepath.Join(dir, "CLAUDE.md")
	case finding.Command:
		return filepath.Join(dir, "commands", fix.Name+".md")
	case finding.Skill:
		return filepath.Join(dir, "skills", fix.Name, "SKILL.md")
	case finding.Setting, finding.CleanUp, finding.Guard:
		return filepath.Join(dir, settings)
	}
	return ""
}

// projectInstructions finds the file where a project keeps its instructions.
// Many keep them in AGENTS.md, and only point to it from CLAUDE.md.
func projectInstructions(dir string) string {
	own, shared := filepath.Join(dir, "CLAUDE.md"), filepath.Join(dir, "AGENTS.md")
	data, err := os.ReadFile(own)
	if err != nil || !isFile(shared) {
		return own
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) == "@AGENTS.md" {
			return shared
		}
	}
	return own
}

// Apply makes a fix, for every agent that it is for or for none. The ID of the
// finding marks the place.
func (s Setup) Apply(id string, fix finding.Fix) (Receipt, error) {
	if err := Check(fix); err != nil {
		return Receipt{}, err
	}
	var made []Receipt
	var set error
	for _, t := range s.targets(fix) {
		r, err := s.apply(id, t)
		switch {
		case errors.Is(err, errSet):
			set = err // the other agent may still need it
		case err != nil:
			for _, m := range made {
				err = errors.Join(err, Undo(m))
			}
			return Receipt{}, err
		default:
			made = append(made, r)
		}
	}
	if len(made) == 0 {
		return Receipt{}, cmp.Or(set, errors.New("cot does not know where it belongs"))
	}
	r := made[0]
	r.Also = made[1:]
	return r, nil
}

func (s Setup) apply(id string, t target) (Receipt, error) {
	fix, r := t.fix, Receipt{Path: t.path}
	old, err := os.ReadFile(r.Path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.Created = true
	case err != nil:
		return Receipt{}, fmt.Errorf("read setup: %w", err)
	}

	var text string
	switch fix.Kind {
	case finding.Setting, finding.CleanUp, finding.Guard:
		var added Settings
		if t.agent == session.OpenCode {
			added, text, err = s.addOpenSettings(r.Path, string(old), fix)
		} else {
			added, text, err = addSettings(string(old), fix, s.Program)
		}
		if err != nil {
			return Receipt{}, fmt.Errorf("%s: %w", r.Path, err)
		}
		r.Settings = &added
	case finding.Instruction:
		r.Text = instruction(id, fix.Text, string(old))
		if strings.Contains(string(old), strings.TrimSpace(r.Text)) {
			return Receipt{}, fmt.Errorf("%s: %w", r.Path, errSet)
		}
		text = string(old) + r.Text
	default:
		if !r.Created {
			return Receipt{}, fmt.Errorf("%s already exists", r.Path)
		}
		r.Text = document(fix)
		text = r.Text
	}
	if err := write(r.Path, text); err != nil {
		return Receipt{}, err
	}
	return r, nil
}

// AddLine adds a line with a comment above it to a text file, such as the one
// that a shell reads when it starts. It is not for a fix that an agent wrote.
func AddLine(path, comment, line string) (Receipt, error) {
	if strings.ContainsAny(comment+line, "\r\n") {
		return Receipt{}, errors.New("it is more than one line")
	}
	r := Receipt{Path: path}
	old, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.Created = true
	case err != nil:
		return Receipt{}, fmt.Errorf("read file: %w", err)
	}
	r.Text = gap(string(old)) + "# " + comment + "\n" + line + "\n"
	if err := write(path, string(old)+r.Text); err != nil {
		return Receipt{}, err
	}
	return r, nil
}

// Undo takes back what a receipt describes, and nothing else. If one of the
// files cannot be restored, none is changed.
func Undo(r Receipt) error {
	var steps []func() error
	for _, one := range append([]Receipt{r}, r.Also...) {
		step, err := undo(one)
		if err != nil {
			return err
		}
		steps = append(steps, step)
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// undo works out how to restore one file, and returns what does it.
func undo(r Receipt) (func() error, error) {
	data, err := os.ReadFile(r.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return func() error { return nil }, nil // it is gone already
	}
	if err != nil {
		return nil, fmt.Errorf("read setup: %w", err)
	}
	text := string(data)
	if r.Settings != nil {
		if text, err = removeSettings(text, *r.Settings); err != nil {
			return nil, fmt.Errorf("%s: %w", r.Path, err)
		}
	} else {
		before, after, found := strings.Cut(text, r.Text)
		if !found {
			return nil, fmt.Errorf("%s: %w", r.Path, ErrChanged)
		}
		text = before + after
	}
	if !r.Created || strings.TrimSpace(text) != "" && strings.TrimSpace(text) != "{}" {
		return func() error { return write(r.Path, text) }, nil
	}
	return func() error {
		if err := os.Remove(r.Path); err != nil {
			return fmt.Errorf("undo: %w", err)
		}
		// A skill has a folder of its own. It stays if anything else is in it.
		if filepath.Base(r.Path) == "SKILL.md" {
			_ = os.Remove(filepath.Dir(r.Path))
		}
		return nil
	}, nil
}

func instruction(id, text, old string) string {
	return fmt.Sprintf("%s<!-- added by cot: %s -->\n%s\n<!-- end of %s -->\n", gap(old), id, text, id)
}

// gap is what leaves an empty line between a text and what is added to it.
func gap(old string) string {
	switch {
	case old == "":
		return ""
	case strings.HasSuffix(old, "\n"):
		return "\n"
	}
	return "\n\n"
}

// document writes a command or skill. The header is built here, because it can
// grant permissions and run hooks.
func document(fix finding.Fix) string {
	var b strings.Builder
	b.WriteString("---\n")
	if fix.Kind == finding.Skill {
		fmt.Fprintf(&b, "name: %s\n", fix.Name)
	}
	description, _ := json.Marshal(fix.About) // a JSON string is valid YAML
	fmt.Fprintf(&b, "description: %s\n---\n\n%s\n", description, fix.Text)
	return b.String()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// write replaces a file in one step, so that it is never half written. It
// follows links, since many people link their setup from somewhere else.
func write(path, text string) error {
	mode := fs.FileMode(0o644)
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("change setup: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".cot-*")
	if err != nil {
		return fmt.Errorf("change setup: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, writeErr := temp.WriteString(text)
	if err := errors.Join(writeErr, temp.Chmod(mode), temp.Close()); err != nil {
		return fmt.Errorf("change setup: %w", err)
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return fmt.Errorf("change setup: %w", err)
	}
	return nil
}

// reserved are names of commands that Claude Code or OpenCode has itself. The
// first does not load a custom one with the same name, and the second replaces its own.
var reserved = []string{
	"add-dir", "agents", "bug", "clear", "code-review", "compact", "config", "context", "cost", "doctor", "exit", "export", "fast",
	"help", "hooks", "ide", "init", "login", "logout", "loop", "mcp", "memory", "model", "permissions", "plan", "plugin", "resume",
	"review", "rewind", "run", "schedule", "security-review", "ship", "simplify", "skills", "status", "statusline", "steward", "tasks",
	"terminal-setup", "theme", "todos", "usage", "vim",
	"connect", "details", "editor", "models", "new", "redo", "sessions", "share", "summarize", "themes", "thinking", "undo", "unshare",
}

// Usable returns a fix that has the effect it is meant to have. A command or
// skill with a name that Claude Code uses itself gets another.
func Usable(fix finding.Fix) finding.Fix {
	fix.Deny, fix.Ask = usableRules(fix.Deny), usableRules(fix.Ask)
	if !slices.Contains(reserved, fix.Name) {
		return fix
	}
	old := fix.Name
	fix.Name = "my-" + old
	fix.About = strings.ReplaceAll(fix.About, "/"+old, "/"+fix.Name)
	fix.Text = strings.ReplaceAll(fix.Text, "/"+old, "/"+fix.Name)
	return fix
}
