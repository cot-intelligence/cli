package permission

import (
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/cot-intelligence/cli/internal/session"
)

// Rule is a permission rule of OpenCode 2. The last one that matches wins.
type Rule struct {
	Action   string `json:"action"`
	Resource string `json:"resource"`
	Effect   string `json:"effect"`
}

// The effects of a Rule.
const (
	Deny = "deny"
	Ask  = "ask"
)

// showsFile are the commands that agents use to look at a file. OpenCode does
// not hold them against the rules for reading, as Claude Code does.
var showsFile = []string{"cat", "head", "tail"}

// For writes a rule the way an agent needs it, and reports whether that is
// another way than cot's own, which is that of Claude Code.
func For(agent, rule, effect string) ([]Rule, bool) {
	if agent != session.OpenCode {
		return nil, false
	}
	return ForOpenCode(rule, effect), true
}

// ForOpenCode writes a rule of Claude Code the way OpenCode 2 needs it. It
// returns nothing for a kind of rule that has no counterpart. All of this was
// tried with OpenCode 2.5.1.
func ForOpenCode(rule, effect string) []Rule {
	kind, pattern := split(rule)
	switch kind {
	case "Bash":
		// There is no way to write a star that was typed, but ? is any one character.
		return []Rule{{"shell", strings.ReplaceAll(pattern, `\*`, "?"), effect}}
	case "Read":
		rules := pathRules("read", pattern, effect)
		name := strings.TrimPrefix(rules[len(rules)-1].Resource, "*/")
		name = strings.TrimLeft(strings.TrimPrefix(name, "~"), "/")
		for _, program := range showsFile {
			rules = append(rules, Rule{"shell", program + " *" + name, effect})
		}
		return rules
	case "Edit", "Write":
		return pathRules("edit", pattern, effect)
	}
	return nil
}

// pathRules: * also matches slashes, so ** needs no other form. A path within
// the project has nothing in front of it.
func pathRules(action, pattern, effect string) []Rule {
	anywhere := strings.HasPrefix(pattern, "**/")
	pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "**/"), "./")
	if strings.HasPrefix(pattern, "/") {
		// Claude Code writes the root of the disk with two.
		if pattern = pattern[1:]; !strings.HasPrefix(pattern, "/") {
			anywhere = false
		}
	}
	pattern = strings.ReplaceAll(pattern, "**", "*")
	rules := []Rule{{action, pattern, effect}}
	if anywhere {
		rules = append(rules, Rule{action, "*/" + pattern, effect})
	}
	return rules
}

// Overlaps reports whether something could match both rules.
func (r Rule) Overlaps(other Rule) bool {
	return overlap(r.Action, other.Action) && overlap(r.Resource, other.Resource)
}

// overlap reports whether a text exists that two patterns match.
func overlap(a, b string) bool {
	x, y := []rune(a), []rune(b)
	// reach[j] says whether what is left of x and of y[j:] can match the same.
	reach := make([]bool, len(y)+1)
	for i := len(x); i >= 0; i-- {
		next := reach
		reach = make([]bool, len(y)+1)
		for j := len(y); j >= 0; j-- {
			switch {
			case i == len(x) && j == len(y):
				reach[j] = true
			case i < len(x) && x[i] == '*':
				reach[j] = next[j] || j < len(y) && reach[j+1]
			case j < len(y) && y[j] == '*':
				reach[j] = reach[j+1] || i < len(x) && next[j]
			case i < len(x) && j < len(y):
				reach[j] = next[j+1] && (x[i] == y[j] || x[i] == '?' || y[j] == '?')
			}
		}
	}
	return reach[0]
}

// OldRules reads the permissions as OpenCode 1 wrote them, which version 2
// still follows. They come before those in the new form.
func OldRules(config string) []Rule {
	var rules []Rule
	names := map[string]string{"bash": "shell", "task": "subagent"}
	all := gjson.Get(config, "permission")
	if all.Type == gjson.String {
		return []Rule{{"*", "*", all.String()}}
	}
	all.ForEach(func(key, value gjson.Result) bool {
		action := key.String()
		if name, ok := names[action]; ok {
			action = name
		}
		if value.Type == gjson.String {
			rules = append(rules, Rule{action, "*", value.String()})
		}
		if value.IsObject() {
			value.ForEach(func(pattern, effect gjson.Result) bool {
				rules = append(rules, Rule{action, pattern.String(), effect.String()})
				return true
			})
		}
		return true
	})
	return rules
}

// Rules reads the permissions in a config of OpenCode 2.
func Rules(config string) []Rule {
	var rules []Rule
	for _, r := range gjson.Get(config, "permissions").Array() {
		var rule Rule
		_ = json.Unmarshal([]byte(r.Raw), &rule)
		rules = append(rules, rule)
	}
	return rules
}
