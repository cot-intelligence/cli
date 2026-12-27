package finding

import (
	"fmt"
	"strings"

	"github.com/cot-intelligence/cli/internal/guard"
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
	if g := guard.Find(f.Name); f.Kind == Guard && g != nil {
		lines = append(lines, g.When+"  "+g.Does)
	}
	if len(f.Hide) > 0 {
		lines = append(lines, strings.Join(f.Hide, ", "))
	}
	if f.Text != "" {
		lines = append(lines, strings.Split(f.Text, "\n")...)
	}
	return lines
}
