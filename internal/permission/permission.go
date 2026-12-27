// Package permission works out what Claude Code's permission rules match, to
// tell what a rule would have stopped. It follows Claude Code 2.1.347, as far as
// trials showed how that behaves.
package permission

import (
	"regexp"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
)

// Known reports whether this package can tell what a rule matches.
func Known(rule string) bool {
	kind, _ := split(rule)
	return kind == "Bash" || kind == "Read"
}

// Matches reports whether a rule applies to a tool call. A rule for Bash is held
// against each command in a line, and one for Read also against the files that
// a command names.
func Matches(rule string, call *session.Call) bool {
	kind, pattern := split(rule)
	var commands []*shell.Command
	if call.Op == session.OpRun {
		commands = shell.Parse(call.Target)
	}
	switch kind {
	case "Bash":
		re := commandPattern(pattern)
		return slices.ContainsFunc(commands, func(c *shell.Command) bool { return re.MatchString(strings.Join(c.Args, " ")) })
	case "Read":
		re := pathPattern(pattern)
		return call.Op == session.OpRead && re.MatchString(call.Target) ||
			slices.ContainsFunc(commands, func(c *shell.Command) bool { return slices.ContainsFunc(c.Operands(), re.MatchString) })
	}
	return false
}

func split(rule string) (kind, pattern string) {
	kind, rest, _ := strings.Cut(rule, "(")
	return kind, strings.TrimSuffix(rest, ")")
}

// commandPattern: * is any text, \* is a star, and the rest is exact. It does
// not cover variables: no rule ever matched "$HOME" in a trial.
func commandPattern(pattern string) *regexp.Regexp {
	const star = "\x00"
	pattern = regexp.QuoteMeta(strings.ReplaceAll(pattern, `\*`, star))
	pattern = strings.ReplaceAll(pattern, `\*`, "(?s:.*)")
	return regexp.MustCompile("^" + strings.ReplaceAll(pattern, star, `\*`) + "$")
}

// pathPattern: ** is any folder, and * any text within a name. A path that
// starts at the home directory is recognized by how it ends.
func pathPattern(pattern string) *regexp.Regexp {
	const deep = "\x00"
	pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "**/"), "~/")
	pattern = strings.TrimLeft(strings.TrimPrefix(pattern, "./"), "/")
	pattern = regexp.QuoteMeta(strings.ReplaceAll(pattern, "**", deep))
	pattern = strings.ReplaceAll(pattern, `\*`, "[^/]*")
	return regexp.MustCompile("(?:^|/)" + strings.ReplaceAll(pattern, deep, ".*") + "$")
}
