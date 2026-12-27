package finding

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/guard"
	"github.com/cot-intelligence/cli/internal/permission"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// Seen says how often a finding came up.
func (f Finding) Seen() string {
	if f.Sessions == 0 {
		return ""
	}
	// An agent gives examples, while a local check counts everything.
	atLeast := "at least "
	if f.Counted {
		atLeast = ""
	}
	s := fmt.Sprintf("Seen in %s%s.", atLeast, text.Count(f.Sessions, "session"))
	if t := f.Trend; t != nil && t.Now != t.Before {
		s += fmt.Sprintf(" That is %d%% of them, compared with %d%% on %s.", t.Now, t.Before, t.Since.Local().Format("2 January"))
	}
	return s
}

// Lines returns what a fix adds, one item per line, exactly as it will be.
func (f Fix) Lines() []string {
	var lines []string
	for _, rule := range f.Deny {
		lines = append(lines, "never      "+rule)
	}
	for _, rule := range f.Ask {
		lines = append(lines, "ask first  "+rule)
	}
	openCode := slices.Contains(f.Agents, session.OpenCode)
	if g := guard.Find(f.Name); f.Kind == Guard && g != nil {
		if !openCode || len(f.Agents) > 1 || g.Instruction == "" {
			lines = append(lines, g.When+"  "+g.Does)
		}
		if openCode && g.Instruction != "" {
			lines = append(lines, "OpenCode is told  "+g.Instruction)
		}
	}
	if f.Kind == Setting && openCode {
		n := 0
		for _, rule := range slices.Concat(f.Deny, f.Ask) {
			n += len(permission.ForOpenCode(rule, ""))
		}
		lines = append(lines, "for OpenCode, written as "+text.Count(n, "rule")+" of its own")
	}
	if len(f.Hide) > 0 {
		lines = append(lines, strings.Join(f.Hide, ", "))
	}
	if f.Text != "" {
		lines = append(lines, strings.Split(f.Text, "\n")...)
	}
	return lines
}
