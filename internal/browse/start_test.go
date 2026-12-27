package browse

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestStart(t *testing.T) {
	project, who := "All", ""
	projects := []string{"All", "shop", "site", "a/quiz", "b/jam", "c/kiosk"}
	values := map[string]*string{"project": &project, "harness": &who}
	s := &screen{t: t, m: newStarting(Start{
		Title: "What should cot look at?", About: "It finds things.",
		Rows: func() []Setting {
			return []Setting{
				{ID: "project", Name: "Project", Value: project, Values: projects, Remarks: []string{"9 sessions", "7 sessions"}},
				{ID: "harness", Name: "Analyzed by", Value: who, Values: []string{"One", "Two"}},
			}
		},
		Set: func(id, value string) { *values[id] = value },
		Means: func() string {
			return "Parts go to the provider of " + who + ". " + strings.Repeat("More words. ", 20) + "The end."
		},
		Missing: func() (string, string) {
			if who == "" {
				return "harness", "Choose who."
			}
			return "", ""
		},
	})}
	size := func(width, height int) { s.m, _ = s.m.Update(tea.WindowSizeMsg{Width: width, Height: height}) }
	started := func() bool { return s.m.(starting).agreed }

	size(80, 24)
	s.shows("What should cot look at?", "› Analyzed by", "choose ▼", "The end.", "enter change")
	// Without a choice it does not start, and goes to where one is missing.
	if s.press("down", "enter").shows("› Analyzed by", "Choose who."); started() {
		t.Error("it started without a choice")
	}
	s.press("enter").shows("› One", "Two", "enter choose")
	s.press("down", "enter").shows("Two ▼", "provider of Two", "›  Start", "enter start")

	// The list shows all there is, and typing narrows it down. Keys such as q
	// are letters there.
	s.press("up", "up", "enter").shows("› All", "9 sessions", "7 sessions", "c/kiosk", "Type to search 6 entries")
	s.press("q").shows("Search: q", "› a/quiz")
	s.press("backspace", "K", "backspace", "x").shows("Nothing matches x.")
	if s.press("enter"); project != "All" {
		t.Errorf("chose %s", project)
	}
	s.press("esc").shows("› Project", "All ▼")
	s.press("enter", "s", "i", "enter").shows("site ▼", "› Analyzed by")

	// In a small window the list scrolls, and its keys stay.
	size(60, 12)
	s.press("up", "enter", "down", "down", "down").shows("› c/kiosk", "Analyzed by", "enter choose")
	s.press("esc", "down", "down")
	// What starting means has to be on the screen as a whole.
	if s.press("enter").shows("Make the window larger", "enter start"); started() {
		t.Error("it started although the text was cut off")
	}
	size(80, 24)
	if s.press("enter"); !started() || project != "site" || who != "Two" {
		t.Errorf("started %v with %s and %s", started(), project, who)
	}
}
