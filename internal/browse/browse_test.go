package browse

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/cot-intelligence/cli/internal/finding"
)

// screen drives the model the way a person would.
type screen struct {
	t      *testing.T
	m      tea.Model
	log    []string
	hidden map[string]bool
	err    error
}

func open(t *testing.T, width, height, findings int) *screen {
	s := &screen{t: t, hidden: map[string]bool{}}
	set := func(what string, at time.Time) func(finding.Finding) (finding.Finding, error) {
		return func(f finding.Finding) (finding.Finding, error) {
			s.log = append(s.log, what+" "+f.ID)
			f.Fixed = at
			return f, s.err
		}
	}
	c := Content{
		About: "All projects", Extent: "23 sessions",
		Place: func(finding.Fix) string { return "~/.claude/CLAUDE.md" },
		Fix:   set("fix", time.Now()), Undo: set("undo", time.Time{}),
		Open: func(url string) error { s.log = append(s.log, "open "+url); return s.err },
		Hide: func(id string, hidden bool) error { s.hidden[id] = hidden; return s.err },
	}
	for i := range findings {
		c.Findings = append(c.Findings, finding.Finding{
			ID: fmt.Sprint("f", i), Subject: finding.You, Title: fmt.Sprintf("Habit number %d.", i), Impact: "It takes time.", Sessions: 3,
			Fix:      &finding.Fix{Kind: finding.Instruction, About: "The agent does it well.", Text: strings.Repeat("Do it well. ", 60)},
			Evidence: []finding.Evidence{{SessionID: "a", Dir: "/w/shop", Detail: "do the thing"}},
		})
	}
	s.m = newModel(c)
	s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return s
}

func (s *screen) press(keys ...string) *screen {
	for _, key := range keys {
		msg := tea.KeyPressMsg{Text: key}
		switch key {
		case "enter":
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "down":
			msg = tea.KeyPressMsg{Code: tea.KeyDown}
		case "tab":
			msg = tea.KeyPressMsg{Code: tea.KeyTab}
		case "left":
			msg = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			msg = tea.KeyPressMsg{Code: tea.KeyRight}
		case "esc":
			msg = tea.KeyPressMsg{Code: tea.KeyEscape}
		}
		s.m, _ = s.m.Update(msg)
	}
	return s
}

func (s *screen) shows(wants ...string) {
	s.t.Helper()
	got := ansi.Strip(s.m.View().Content)
	for _, want := range wants {
		if !strings.Contains(got, want) {
			s.t.Errorf("screen does not show %q:\n%s", want, got)
		}
	}
}

func (s *screen) did(want string) {
	s.t.Helper()
	if got := strings.Join(s.log, ", "); got != want {
		s.t.Errorf("did %q, want %q", got, want)
	}
}

func TestOneLookAndOneKey(t *testing.T) {
	s := open(t, 80, 24, 3)
	// Without pressing anything: what happens, what changes, where, and how.
	s.shows("3 things to fix", "› ○ Habit number 0 ", "It takes time. Seen in at least 3 sessions.", "The agent does it well.", "Adds to ~/.claude/CLAUDE.md", "Do it well.", "enter fix it")
	s.press("enter").shows("2 things to fix, 1 fixed", "Fixed. Your next", "fixed", "u undo")
	s.did("fix f0")

	s.press("enter").shows("fixed already") // a second press must not do it twice
	s.did("fix f0")
	s.press("u").shows("3 things to fix", "Undone.")
	s.did("fix f0, undo f0")
	s.press("u").shows("Nothing to undo")
}

func TestMore(t *testing.T) {
	s := open(t, 80, 14, 2).press("down")
	s.shows("Press w to see all")
	s.press("w").shows("Habit number 1.")
	for range 40 {
		s.press("down")
	}
	s.shows("Where it was seen", "shop", "do the thing")
	s.press("enter").did("fix f1")
	s.press("esc").shows("› ✓ Habit number 1 ")
}

func TestLongListsAreShortened(t *testing.T) {
	s := open(t, 80, 24, 1)
	fix := &finding.Fix{Kind: finding.CleanUp, About: "Fewer skills."}
	for i := range 40 {
		fix.Hide = append(fix.Hide, fmt.Sprint("skill", i))
	}
	s.m.(model).Findings[0].Fix = fix
	s.shows("skill5, and 34 more")
	if len(fix.Hide) != 40 {
		t.Error("the fix itself was shortened")
	}
	s.press("w").shows("skill39")
}

func TestHideAndUndo(t *testing.T) {
	s := open(t, 80, 24, 2).press("down", "x")
	s.shows("1 thing to fix", "Press u to undo.")
	if !s.hidden["f1"] {
		t.Error("not hidden")
	}
	s.press("u").shows("2 things to fix", "› ○ Habit number 1 ")
	if s.hidden["f1"] {
		t.Error("still hidden")
	}
	s.press("x", "x").shows("Nothing to fix right now.")
	s.press("enter", "x", "down", "w") // must not fail without findings
}

func TestWhatCotCannotDo(t *testing.T) {
	s := open(t, 80, 24, 2)
	m := s.m.(model)
	m.Findings[0].Fix = &finding.Fix{Kind: finding.Tool, Name: "rtk", URL: "https://example.com/rtk", About: "Output gets shorter."}
	m.Findings[1].Fix = &finding.Fix{Kind: finding.Manual, About: "Replace the key."}
	s.shows("enter open its page", "does not install it", "https://example.com/rtk")
	s.press("enter").shows("Opened in your browser", "2 things to fix")
	s.press("down").shows("You need to do this yourself", "Replace the key.")
	s.press("enter").shows("cannot do this one")
	s.did("open https://example.com/rtk")
}

func TestFailuresAreShown(t *testing.T) {
	s := open(t, 80, 24, 1)
	s.err = errors.New("no space left")
	s.press("enter").shows("Not fixed: no space left", "1 thing to fix")
	s.press("x").shows("Could not hide it")
}

func TestEverythingFits(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 24}, {100, 34}, {120, 20}, {140, 40}, {200, 60}} {
		s := open(t, size[0], size[1], 30)
		for step, keys := range [][]string{{}, {"down", "down", "down"}, {"enter"}, {"w"}, {"down", "down"}} {
			view := s.press(keys...).m.View().Content
			if lines := strings.Count(view, "\n") + 1; lines != size[1] {
				t.Errorf("%v step %d takes %d lines", size, step, lines)
			}
			for line := range strings.SplitSeq(view, "\n") {
				if ansi.StringWidth(line) > size[0] {
					t.Errorf("%v step %d: too wide: %q", size, step, ansi.Strip(line))
				}
			}
		}
	}
	s := open(t, 80, 24, 30)
	for range 29 {
		s.press("down")
	}
	s.shows("› ○ Habit number 29 ")
}

func TestTheLogoStaysInPlace(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 34}, {140, 40}} {
		s := open(t, size[0], size[1], 12)
		head := func() string {
			return strings.Join(strings.Split(s.m.View().Content, "\n")[:2], "\n")
		}
		want := head()
		for _, key := range []string{"down", "w", "down", "down", "esc"} {
			if got := s.press(key).m; head() != want {
				t.Errorf("%v: %q moved the logo:\n%s", size, key, ansi.Strip(got.View().Content))
			}
		}
	}
}

func TestAShellFixNeedsANewTerminal(t *testing.T) {
	if got := fixedMessage(finding.Alias); !strings.Contains(got, "new terminal") {
		t.Errorf("message = %q", got)
	}
}
