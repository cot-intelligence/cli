package browse

import (
	"errors"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// withSettings gives a screen two settings that remember what they are set to.
func withSettings(s *screen) *screen {
	days, ai := "30 days", ""
	m := s.m.(model)
	m.Settings = func() []Setting {
		return []Setting{
			{ID: "days", Name: "Look back", About: "How far back cot looks.", Value: days, Values: []string{"7 days", "30 days", "90 days"}},
			{ID: "ai", Name: "AI investigation", About: "Parts of your sessions go to Anthropic.", Value: ai, Values: []string{"on", "off"}},
		}
	}
	m.Set = func(id, value string) (string, error) {
		s.log = append(s.log, id+" = "+value)
		if s.err == nil {
			*map[string]*string{"days": &days, "ai": &ai}[id] = value
		}
		return "Saved.", s.err
	}
	s.m = m
	return s
}

func TestSettings(t *testing.T) {
	s := withSettings(open(t, 80, 24, 2))
	s.shows("Findings", "Settings", "tab settings", "Habit number 0")
	s.press("tab").shows("› Look back", "30 days", "How far back cot looks.", "enter change", "tab findings")
	s.press("enter").shows("90 days", "Saved.")
	s.press("enter").shows("7 days") // around to the first
	s.press("left").shows("90 days")
	s.press("right", "right").shows("30 days")
	s.did("days = 90 days, days = 7 days, days = 90 days, days = 7 days, days = 30 days")

	// What a yes means is on the screen before it can be given.
	s.press("down").shows("› AI investigation", "not set", "go to Anthropic")
	s.press("enter").shows("on")

	// The keys for findings do nothing here, and the place in the list is kept.
	s.press("x", "u", "w")
	s.press("tab").shows("› ○ Habit number 0", "enter fix it")
	if len(s.hidden) > 0 || strings.Contains(strings.Join(s.log, ","), "fix") {
		t.Errorf("a key reached the findings: %v %v", s.hidden, s.log)
	}
}

func TestSettingsWithoutFindings(t *testing.T) {
	s := withSettings(open(t, 80, 24, 0))
	s.shows("tab settings")
	s.press("tab").shows("› Look back")
}

func TestSettingThatCannotBeSaved(t *testing.T) {
	s := withSettings(open(t, 80, 24, 1))
	s.err = errors.New("no space left")
	s.press("tab", "enter").shows("Not saved: no space left", "30 days")
}

func TestSettingsFit(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 24}, {140, 40}} {
		s := withSettings(open(t, size[0], size[1], 5)).press("tab", "down")
		s.shows("AI investigation", "Anthropic")
		view := s.m.View().Content
		if lines := strings.Count(view, "\n") + 1; lines != size[1] {
			t.Errorf("%v takes %d lines", size, lines)
		}
		for line := range strings.SplitSeq(view, "\n") {
			if ansi.StringWidth(line) > size[0] {
				t.Errorf("%v: too wide: %q", size, ansi.Strip(line))
			}
		}
	}
}

// TestNoYesWithoutReading: what a choice means may not fit in a tiny window.
func TestNoYesWithoutReading(t *testing.T) {
	s := open(t, 40, 14, 1)
	m := s.m.(model)
	m.Settings = func() []Setting {
		return []Setting{{ID: "ai", Name: "AI", About: strings.Repeat("It sends things. ", 40), Values: []string{"on"}}}
	}
	m.Set = func(string, string) (string, error) { t.Error("it was changed"); return "", nil }
	s.m = m
	s.press("tab", "enter").shows("Make the window larger")
}
