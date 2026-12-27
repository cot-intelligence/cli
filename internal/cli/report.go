package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/buildinfo"
	"github.com/cot-intelligence/cli/internal/text"
	"github.com/cot-intelligence/cli/internal/ui"
)

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// writeReport lists the findings where nobody can browse them, such as in a
// script. The flags are repeated in the suggested command, so that it looks at
// the same sessions.
func writeReport(w io.Writer, r *analysis.Report, flags, note string) error {
	page := ui.NewScreen(w)
	page.Header(scopeName(r), extent(r))
	c := page.Plain()
	switch {
	case r.Sessions == 0:
		writeNoSessions(page, r)
	case len(r.Findings) == 0:
		c.Title("Nothing to change right now.")
	default:
		var rows [][2]string
		for _, f := range r.Findings {
			rows = append(rows, [2]string{f.ID, f.Title})
		}
		c.Rows(rows)
		page.Space()
		c.Command("See one:", program()+" show <name>"+flags)
	}
	for _, s := range []string{stopped(r), failures(r), used(r), waiting(r), leftOut(r), note, unreadable(r)} {
		if s != "" {
			page.Space()
			c.Dim(s)
		}
	}
	return page.Flush()
}

// program is how to start this program again, also when another cot comes first
// on the PATH, such as the full app's, or when it is not there at all.
func program() string {
	self, err := os.Executable()
	if err != nil {
		return buildinfo.Name
	}
	for _, name := range []string{buildinfo.Name, buildinfo.Alias} {
		if first, err := exec.LookPath(name); err == nil && sameFile(first, self) {
			return name
		}
	}
	return shellQuote(self)
}

func sameFile(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// stopped says that a limit ended the investigations, and how to go on.
func stopped(r *analysis.Report) string {
	left, never := 0, 0
	for _, a := range r.Areas {
		if a.Left {
			left++
			if a.At.IsZero() {
				never++
			}
		}
	}
	if left == 0 {
		return ""
	}
	s := fmt.Sprintf("Stopped early: %s. %d of %d areas are not done.", r.Stopped, left, len(r.Areas))
	if never > 0 {
		return s + " Start cot again later to go on with them."
	}
	return s + " What was found there earlier still counts."
}

// used says what the agents of this run used, also if they failed.
func used(r *analysis.Report) string {
	switch tokens := text.Thousands(int(r.Tokens)) + " tokens"; {
	case r.Tokens == 0 && r.CostUSD == 0:
		return ""
	case r.CostUSD == 0:
		return "This run used " + tokens + " of a model without a known price, so the spending limits did not count."
	case r.Tokens == 0:
		return fmt.Sprintf("This run used about $%.2f at API prices.", r.CostUSD)
	default:
		return fmt.Sprintf("This run used about $%.2f at API prices (%s).", r.CostUSD, tokens)
	}
}

// failures names the areas that agents could not investigate.
func failures(r *analysis.Report) string {
	var failed []string
	for _, a := range r.Areas {
		if a.Error != "" {
			failed = append(failed, fmt.Sprintf("%s (%s)", area.Name(a.ID), a.Error))
		}
	}
	if len(failed) == 0 {
		return ""
	}
	return "Not investigated this time: " + strings.Join(failed, "; ") + "."
}

// waiting says that there is more to come.
func waiting(r *analysis.Report) string {
	if len(r.Waiting) == 0 {
		return ""
	}
	return text.Count(len(r.Waiting), "more finding") + " held up once. The next time you start cot, they get a second look."
}

// leftOut says that some findings are missing on purpose.
func leftOut(r *analysis.Report) string {
	if len(r.SetAside) == 0 {
		return ""
	}
	return "Left out: " + text.Count(len(r.SetAside), "finding") + " that did not hold up when challenged. --json lists them."
}

func writeNoSessions(page *ui.Screen, r *analysis.Report) {
	c := page.Plain()
	if r.Agent != "" {
		// Maybe the other agent has some. This is also the way out for whoever
		// chose one agent in the settings.
		c.Title("No " + r.Agent + " sessions here yet.")
		c.Dim("Look at the sessions of every agent:")
		c.Space()
		c.Command("", program()+" --sessions all")
		return
	}
	c.Title("No Claude Code or OpenCode sessions here yet.")
	if r.Project != "" {
		c.Dim("Look at every project, or further back:")
		c.Space()
		c.Command("", program()+" --global")
		c.Command("", program()+" --since 90d")
		return
	}
	c.Dim("Look further back, or check where cot looks:")
	c.Space()
	c.Command("", program()+" --since 90d")
	c.Command("", program()+" doctor")
}

func unreadable(r *analysis.Report) string {
	if r.UnreadableFiles == 0 && r.UnreadableLines == 0 {
		return ""
	}
	return fmt.Sprintf("Left out: %s and %s that could not be read. The doctor command has details.",
		text.Count(r.UnreadableFiles, "file"), text.Count(r.UnreadableLines, "line"))
}

func scopeName(r *analysis.Report) string {
	if r.Project == "" {
		return "All projects"
	}
	return filepath.Base(r.Project)
}

func extent(r *analysis.Report) string {
	return fmt.Sprintf("%s, last %s", text.Count(r.Sessions, strings.TrimSpace(r.Agent+" session")), text.Count(r.Days, "day"))
}
