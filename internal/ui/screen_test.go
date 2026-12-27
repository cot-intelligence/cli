package ui

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func render(t *testing.T, width int, build func(*Screen)) string {
	t.Helper()
	var b bytes.Buffer
	s := newScreen(&b, width, Colors{})
	build(s)
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func page(s *Screen) {
	s.Header("a-project-with-a-fairly-long-name", "23 sessions, last 30 days")
	c := s.Section("SECURITY", Alert, "A title that is long enough to need more than one line in a small window.")
	c.Dim(strings.Repeat("some words to wrap ", 12))
	c.Bars([]Bar{{Label: "日本語のラベル", Value: 9, Text: "9 times"}, {Label: strings.Repeat("long", 20), Value: 1, Text: "1 time"}, {Label: "3 others", Value: 99, Text: "99 times", Rest: true}})
	c.Labeled("Try", strings.Repeat("advice ", 20))
	c.Rows([][2]string{{"name", strings.Repeat("text ", 30)}})
	c.Entry("2026-01-01 10:00", "shop", strings.Repeat("what happened ", 10), "session 1")
}

func TestNothingIsWiderThanTheTerminal(t *testing.T) {
	for _, width := range []int{40, 60, 80, 200} {
		out := render(t, width, page)
		for line := range strings.SplitSeq(out, "\n") {
			if got := lipgloss.Width(line); got > min(width, maxWidth) {
				t.Errorf("at width %d a line takes %d columns: %q", width, got, line)
			}
			if strings.HasSuffix(line, " ") {
				t.Errorf("at width %d a line ends in a space: %q", width, line)
			}
		}
	}
}

func TestCommandsAreNeverBroken(t *testing.T) {
	const command = "cot show long-output --project '/some/quite/long/path' --since 90d"
	out := render(t, 40, func(s *Screen) { s.Plain().Command("See", command) })
	if !strings.Contains(out, command) {
		t.Errorf("got %q", out)
	}
}

func TestBars(t *testing.T) {
	out := render(t, 80, func(s *Screen) {
		s.Plain().Bars([]Bar{{Label: "big", Value: 100, Text: "100"}, {Label: "tiny", Value: 1, Text: "1"}, {Label: "rest", Value: 900, Text: "900", Rest: true}})
	})
	var full []int
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		full = append(full, strings.Count(line, "━"))
	}
	if len(full) != 3 || full[0] != barWidth || full[1] != 1 || full[2] != 0 {
		t.Errorf("filled = %v, want the largest full, the smallest visible, and none for the rest", full)
	}
	if out := render(t, 80, func(s *Screen) { s.Plain().Bars([]Bar{{Label: "only", Value: 5, Text: "5"}}) }); strings.Contains(out, "━") {
		t.Error("a single row has nothing to be compared with")
	}
}

func TestCut(t *testing.T) {
	for _, tt := range []struct {
		in    string
		width int
		want  string
	}{{"short", 5, "short"}, {"longer", 5, "long…"}, {"a bcd", 3, "a…"}, {"日本語", 4, "日…"}} {
		if got := Cut(tt.in, tt.width); got != tt.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", tt.in, tt.width, got, tt.want)
		}
	}
}

func TestLogo(t *testing.T) {
	large := func(s *Screen) {
		s.Masthead(Masthead{Title: "3 things to fix", Done: 1, Total: 4, About: "shop"}, true)
	}
	out := ansi.Strip(render(t, 80, large))
	for _, want := range []string{"▟", "█", "3 things to fix", "━━━━━━──────────────────", "shop", website} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q:\n%s", want, out)
		}
	}
	if out := ansi.Strip(render(t, 50, large)); strings.Contains(out, "█") || !strings.Contains(out, "cot.") {
		t.Errorf("the large logo does not fit here:\n%s", out)
	}
	for i, line := range strings.Split(strings.TrimPrefix(wordmark, "\n"), "\n") {
		if len(line) != 36 {
			t.Errorf("row %d of the wordmark takes %d columns", i, len(line))
		}
	}
}

// TestMastheadShowsAllOfIt: beside the logo there is room for a second line.
func TestMastheadShowsAllOfIt(t *testing.T) {
	const about = "All projects, 16 OpenCode sessions, last 30 days"
	for width := 40; width <= 100; width++ {
		out := ansi.Strip(render(t, width, func(s *Screen) {
			s.Masthead(Masthead{Title: "2 things to fix", Total: 2, About: about}, true)
		}))
		if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) > logoHeight {
			t.Errorf("%d columns: %d lines", width, len(lines))
		}
		for _, word := range strings.Fields(about) {
			if width >= len(about) && !strings.Contains(out, word) {
				t.Errorf("%d columns: %q is missing:\n%s", width, word, out)
			}
		}
	}
}

func TestLogoStaysGreen(t *testing.T) {
	// 22 is the dark green among the 256 colors; its neighbor 23 is teal.
	if got := ansi.Convert256(brandGroundOfFew); got != 22 {
		t.Errorf("the ground of the logo becomes color %d", got)
	}
}

func TestProgressWithoutTerminal(t *testing.T) {
	var b bytes.Buffer
	p := NewProgress(&b)
	p.Start("Taking a look", "3 sessions", []string{"Security", "Cost"}, "Choosing")
	p.Finish("Cost", "2 findings", false)
	p.Finish("Security", "failed: no answer", true)
	out := b.String()
	if strings.Contains(out, "\x1b") || strings.Count(out, "Cost") != 1 || !strings.Contains(out, "! Security") {
		t.Errorf("got %q", out)
	}
}

func TestStatus(t *testing.T) {
	var b bytes.Buffer
	l := &Status{s: newScreen(&b, 60, Colors{})}
	l.Say("Reading", 1, 2)
	if l.Clear(); b.Len() != 0 {
		t.Errorf("wrote %q although nobody is watching", b.String())
	}
	l.s.terminal = true
	l.Say("Reading 1 of 2", 1, 2)
	l.Say("Reading 1 of 2", 1, 2)
	l.Clear()
	if out := b.String(); strings.Count(out, "Reading") != 1 || strings.Contains(out, "\n") || !strings.HasSuffix(out, "\r"+ansi.EraseLineRight) {
		t.Errorf("got %q", out)
	}
}

func TestProgressInTerminal(t *testing.T) {
	var b bytes.Buffer
	p := &Progress{s: newScreen(&b, 60, Colors{})}
	p.s.terminal = true
	p.Start("Taking a look", "3 sessions", []string{"Security", "Cost"}, "Choosing what matters")
	defer p.Stop()
	p.Doing("Cost", "searching for x")
	if out := b.String(); !strings.Contains(out, "searching for x") || !strings.Contains(out, "waiting") || !strings.Contains(out, "0:00") {
		t.Errorf("does not say what is going on: %q", out)
	}
	b.Reset()
	p.Finish("Cost", strings.Repeat("long\nreason ", 20), true)
	// The list is drawn again over itself, so its height must never change.
	if out := b.String(); !strings.HasPrefix(out, ansi.CursorUp(4)) || strings.Count(out, "\n") != 4 || !strings.Contains(out, "1 of 2 done") {
		t.Errorf("got %q", out)
	}
	p.Finish("Security", "1 finding", false)
	if !strings.Contains(b.String(), "Choosing what matters") {
		t.Error("does not say what comes after the last step")
	}
}
