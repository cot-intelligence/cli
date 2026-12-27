package browse

import (
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/ui"
)

// Setting is something that the person can change for the next runs.
type Setting struct {
	ID, Name string
	// About says what it means. A person sees it before they can change it.
	About string
	// Value is empty as long as nothing was chosen, and Values are the choices.
	Value  string
	Values []string
	// Remarks say something about each of the values, if there is anything.
	Remarks []string
}

// tabs are the names of the parts of the screen.
var tabs = []string{"Findings", "Settings"}

func (m model) hasSettings() bool { return m.Settings != nil }

// switchTab goes to the other part, and keeps the place in both.
func (m model) switchTab() model {
	if m.hasSettings() {
		m.settings, m.more, m.scroll = !m.settings, false, 0
	}
	return m
}

func (m model) pressInSettings(key string) model {
	switch key {
	case "up", "k":
		m.setting = max(0, m.setting-1)
	case "down", "j":
		m.setting = min(len(m.Settings())-1, m.setting+1)
	case "enter", "right", "space", " ":
		return m.change(1)
	case "left":
		return m.change(-1)
	case "esc":
		return m.switchTab()
	}
	return m
}

// change takes the next or the previous value, around the ends.
func (m model) change(step int) model {
	s := m.Settings()[m.setting]
	if room := m.height - len(m.head()) - len(m.foot()); len(m.meaning(s)) >= room {
		m.message, m.failed = "Make the window larger first, to read what this does.", true
		return m
	}
	at := slices.Index(s.Values, s.Value)
	if at < 0 && step < 0 {
		at = 0 // before the first is the last
	}
	message, err := m.Set(s.ID, s.Values[(at+step+len(s.Values))%len(s.Values)])
	if m.message, m.failed = message, err != nil; err != nil {
		m.message = "Not saved: " + err.Error()
	}
	return m
}

func (m model) settingKeys() []ui.Key {
	return []ui.Key{
		{Name: "enter", Does: "change", Main: true},
		{Name: "↑↓", Does: "choose"},
		{Name: "tab", Does: "findings"},
		{Name: "q", Does: "quit"},
	}
}

// meaning is what a setting does, under an empty line.
func (m model) meaning(s Setting) []string {
	about := ui.NewPage(m.width, m.colors).Panel(min(m.width, readable) - 4)
	about.Space()
	about.Plain().Dim(s.About)
	return about.Lines()
}

// settingLines shows the settings that fit, and always all of what the selected
// one means: a yes can let an agent read private things.
func (m model) settingLines(room int) []string {
	all := m.Settings()
	page := ui.NewPage(min(m.width, readable), m.colors)
	means := m.meaning(all[m.setting])

	shown := max(1, min(len(all), room-len(means)))
	first := max(0, min(m.setting-shown/2, len(all)-shown))
	for i := first; i < first+shown; i++ {
		value := all[i].Value
		if value == "" {
			value = "not set"
		}
		page.Option(all[i].Name, value, i == m.setting)
	}
	lines := strings.Split(strings.TrimSuffix(page.String(), "\n"), "\n")
	for _, line := range means {
		lines = append(lines, strings.TrimRight("  "+line, " "))
	}
	return lines
}
