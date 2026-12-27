package browse

import (
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/cot-intelligence/cli/internal/ui"
)

// Start is what a person chooses before anything happens.
type Start struct {
	Title, About string
	// Rows are the choices as they are now, and Set changes one of them.
	Rows func() []Setting
	Set  func(id, value string)
	// Means says what happens on enter. It is always on the screen as a whole,
	// since enter can let an agent read private sessions.
	Means func() string
	// Missing returns the row that still needs a choice and why, if any.
	Missing func() (id, why string)
	// Reload, if set, reports whether the last choice needs the page to be made
	// anew. Ask returns then, and After is the row to go on from.
	Reload func() bool
	After  string
}

// Ask shows the choices, and reports whether the person wants to go on.
func Ask(in io.Reader, out io.Writer, s Start) (bool, error) {
	last, err := tea.NewProgram(newStarting(s), tea.WithInput(in), tea.WithOutput(out)).Run()
	if err != nil {
		return false, err
	}
	m, ok := last.(starting)
	return ok && m.agreed, nil
}

type starting struct {
	Start
	width, height int
	colors        ui.Colors
	// row is the one under the cursor. After the last comes the button.
	row     int
	list    *list
	message string
	agreed  bool
}

// list is an open dropdown. Typing narrows it down.
type list struct {
	search string
	// at is the place in what matches the search.
	at int
}

// newStarting begins at the button, or where a choice is missing.
func newStarting(s Start) starting {
	m := starting{Start: s, width: 80, height: 24, row: len(s.Rows())}
	if s.After != "" {
		m.row = m.rowOf(s.After) + 1
	} else if id, why := s.Missing(); why != "" {
		m.row = m.rowOf(id)
	}
	return m
}

func (m starting) rowOf(id string) int {
	return max(0, slices.IndexFunc(m.Rows(), func(s Setting) bool { return s.ID == id }))
}

// Init implements tea.Model.
func (starting) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update implements tea.Model.
func (m starting) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.colors.Light = !msg.IsDark()
	case tea.ColorProfileMsg:
		m.colors.Few = msg.Profile < colorprofile.TrueColor
	case tea.KeyPressMsg:
		return m.press(msg.String())
	}
	return m, nil
}

func (m starting) press(key string) (tea.Model, tea.Cmd) {
	m.message = ""
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.list != nil {
		m = m.pressInList(key)
		if m.list == nil && m.Reload != nil && m.Reload() {
			return m, tea.Quit
		}
		return m, nil
	}
	rows := m.Rows()
	switch key {
	case "q", "esc":
		return m, tea.Quit
	case "up", "k":
		m.row = max(0, m.row-1)
	case "down", "j", "tab":
		m.row = min(len(rows), m.row+1)
	case "enter", "right", "space", " ":
		if m.row < len(rows) {
			m.list = &list{at: max(0, slices.Index(rows[m.row].Values, rows[m.row].Value))}
			return m, nil
		}
		if key == "enter" {
			return m.start()
		}
	}
	return m, nil
}

func (m starting) start() (tea.Model, tea.Cmd) {
	if len(m.lines()) > m.height {
		m.message = "Make the window larger first, to read what this does."
		return m, nil
	}
	if id, why := m.Missing(); why != "" {
		m.message, m.row = why, m.rowOf(id)
		return m, nil
	}
	m.agreed = true
	return m, tea.Quit
}

func (m starting) pressInList(key string) starting {
	l, found := *m.list, m.matches()
	switch key {
	case "esc", "left":
		m.list = nil
		return m
	case "enter", "right":
		if len(found) == 0 {
			return m
		}
		row := m.Rows()[m.row]
		m.Set(row.ID, row.Values[found[l.at]])
		m.list = nil
		m.row++ // on to the next, and in the end to the button
		return m
	case "up":
		l.at = max(0, l.at-1)
	case "down", "tab":
		l.at = max(0, min(len(found)-1, l.at+1))
	case "backspace":
		if typed := []rune(l.search); len(typed) > 0 {
			l.search, l.at = string(typed[:len(typed)-1]), 0
		}
	case "space":
		l.search, l.at = l.search+" ", 0
	default:
		if utf8.RuneCountInString(key) == 1 {
			l.search, l.at = l.search+key, 0
		}
	}
	m.list = &l
	return m
}

// matches returns the places of the values that the open list shows.
func (m starting) matches() []int {
	var found []int
	for i, value := range m.Rows()[m.row].Values {
		if strings.Contains(strings.ToLower(value), strings.ToLower(m.list.search)) {
			found = append(found, i)
		}
	}
	return found
}

func (m starting) lines() []string {
	rows := m.Rows()
	page := ui.NewPage(min(m.width, readable), m.colors)
	page.Space()
	page.Masthead(ui.Masthead{Title: m.Title, About: m.About}, m.height >= tall)
	page.Space()
	for i, row := range rows {
		value := row.Value
		if value == "" {
			value = "choose"
		}
		page.Dropdown(row.Name, value, i == m.row)
		if i == m.row && m.list != nil {
			// The rows under it, the message and the keys stay on the screen.
			m.open(page, row, m.height-len(page.Lines())-(len(rows)-i-1)-3)
		}
	}
	page.Space()
	keys := []ui.Key{{Name: "enter", Does: "choose", Main: true}, {Name: "↑↓", Does: "move"}, {Name: "esc", Does: "back"}}
	if m.list == nil {
		page.Plain().Dim(m.Means())
		page.Space()
		page.Button("Start", m.row == len(rows))
		page.Space()
		does := "change"
		if m.row == len(rows) {
			does = "start"
		}
		keys = []ui.Key{{Name: "enter", Does: does, Main: true}, {Name: "↑↓", Does: "move"}, {Name: "q", Does: "quit"}}
	}
	if m.message != "" {
		page.Message(m.message, true)
	} else {
		page.Space()
	}
	page.Keys(keys)
	return page.Lines()
}

// open shows as much of a list as there is room for, around the cursor.
func (m starting) open(page *ui.Screen, row Setting, room int) {
	found := m.matches()
	search := m.list.search
	if row.About != "" {
		before := len(page.Lines())
		page.Plain().Dim(row.About)
		room -= len(page.Lines()) - before
	}
	switch {
	case len(found) == 0:
		page.Plain().Dim("  Nothing matches " + search + ".")
		return
	case search != "":
		page.Plain().Dim("  Search: " + search)
		room--
	case len(found) > 5:
		page.Plain().Dim("  Type to search " + strconv.Itoa(len(found)) + " entries")
		room--
	}
	shown := max(1, min(len(found), room))
	first := max(0, min(m.list.at-shown/2, len(found)-shown))
	for i := first; i < first+shown; i++ {
		remark := ""
		if found[i] < len(row.Remarks) {
			remark = row.Remarks[found[i]]
		}
		page.Pick(row.Values[found[i]], remark, i == m.list.at)
	}
}

// View implements tea.Model.
func (m starting) View() tea.View {
	lines := m.lines()
	if len(lines) > m.height { // the message and the keys stay
		lines = append(lines[:max(0, m.height-2):max(0, m.height-2)], lines[len(lines)-min(2, m.height):]...)
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}
