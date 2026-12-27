// Package browse is the screen in which a person goes through their findings.
// One look shows what happens and what would change, and one key changes it.
package browse

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/text"
	"github.com/cot-intelligence/cli/internal/ui"
)

// Content is what to show, and what the keys do.
type Content struct {
	// About and Extent say what was looked at.
	About, Extent string
	Findings      []finding.Finding
	// Note is an optional remark under the list.
	Note string
	// Place names the file that a fix changes.
	Place func(finding.Fix) string
	// Fix makes the fix of a finding, and returns the finding as fixed.
	Fix func(finding.Finding) (finding.Finding, error)
	// Undo takes a fix back, and returns the finding as open.
	Undo func(finding.Finding) (finding.Finding, error)
	// Open shows a web page.
	Open func(url string) error
	// Hide stops showing a finding from now on, or shows it again.
	Hide func(id string, hidden bool) error
	// Settings lists the settings as they are now, at least one. Without it
	// there is no such tab.
	Settings func() []Setting
	// Set changes a setting to one of its values, and says what that means.
	Set func(id, value string) (string, error)
}

// Run shows the screen until the person leaves it.
func Run(in io.Reader, out io.Writer, c Content) error {
	_, err := tea.NewProgram(newModel(c), tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}

type model struct {
	Content
	width, height int
	colors        ui.Colors
	// selected is the finding under the cursor.
	selected int
	// more is set while the selected finding has the whole screen, and scroll
	// is its first visible line.
	more   bool
	scroll int
	// settings is set while that tab is open, and setting is the one selected.
	settings bool
	setting  int
	// message tells how the last key went, and failed whether it went wrong.
	message string
	failed  bool
	// hidden is the finding hidden last, to undo it.
	hidden *hiddenFinding
}

type hiddenFinding struct {
	finding finding.Finding
	at      int
}

func newModel(c Content) model {
	c.Findings = slices.Clone(c.Findings)
	return model{Content: c, width: 80, height: 24}
}

// Init implements tea.Model.
func (model) Init() tea.Cmd { return tea.RequestBackgroundColor }

// Update implements tea.Model.
func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.scroll = min(m.scroll, m.lastScroll())
	case tea.BackgroundColorMsg:
		m.colors.Light = !msg.IsDark()
	case tea.ColorProfileMsg:
		m.colors.Few = msg.Profile < colorprofile.TrueColor
	case tea.KeyPressMsg:
		return m.press(msg.String())
	}
	return m, nil
}

func (m model) press(key string) (tea.Model, tea.Cmd) {
	m.message, m.failed = "", false
	switch key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "tab":
		return m.switchTab(), nil
	}
	if m.settings {
		return m.pressInSettings(key), nil
	}
	switch key {
	case "u":
		return m.undo(), nil
	}
	if len(m.Findings) == 0 {
		return m, nil
	}
	switch key {
	case "enter":
		return m.fix(), nil
	case "x":
		return m.hide(), nil
	case "w", "right":
		m.more, m.scroll = !m.more, 0
	case "esc", "left":
		m.more = false
	case "up", "k":
		if m.more {
			m.scroll = max(0, m.scroll-1)
		} else {
			m.selected = max(0, m.selected-1)
		}
	case "down", "j":
		if m.more {
			m.scroll = min(m.lastScroll(), m.scroll+1)
		} else {
			m.selected = min(len(m.Findings)-1, m.selected+1)
		}
	}
	return m, nil
}

func (m model) fix() model {
	f := m.Findings[m.selected]
	switch {
	case !f.Fixed.IsZero():
		m.message, m.failed = "This is fixed already. Press u to undo it.", true
	case f.Fix == nil || f.Fix.Kind == finding.Manual:
		m.message, m.failed = "cot cannot do this one for you.", true
	case f.Fix.Kind == finding.Tool:
		if err := m.Open(f.Fix.URL); err != nil {
			m.message, m.failed = "Could not open the page: "+err.Error(), true
		} else {
			m.message = "Opened in your browser."
		}
	default:
		done, err := m.Fix(f)
		if err != nil {
			m.message, m.failed = "Not fixed: "+err.Error(), true
			break
		}
		m.replace(done)
		m.message = fixedMessage(f.Fix.Kind)
	}
	return m
}

func fixedMessage(kind finding.FixKind) string {
	if kind == finding.Alias {
		return "Fixed. It works in every new terminal. Press u to undo."
	}
	return "Fixed. Your next session uses it. Press u to undo."
}

func (m *model) replace(f finding.Finding) {
	m.Findings = slices.Clone(m.Findings)
	m.Findings[m.selected] = f
	m.hidden = nil
}

func (m model) hide() model {
	f := m.Findings[m.selected]
	if !f.Fixed.IsZero() {
		m.message, m.failed = "This is fixed already. Press u to undo it.", true
		return m
	}
	if err := m.Hide(f.ID, true); err != nil {
		m.message, m.failed = "Could not hide it: "+err.Error(), true
		return m
	}
	m.hidden, m.more = &hiddenFinding{f, m.selected}, false
	m.Findings = slices.Delete(slices.Clone(m.Findings), m.selected, m.selected+1)
	m.selected = max(0, min(m.selected, len(m.Findings)-1))
	m.message = "You will not see it again. Press u to undo."
	return m
}

// undo takes back the last hiding, or else the fix of the selected finding.
func (m model) undo() model {
	if m.hidden != nil {
		if err := m.Hide(m.hidden.finding.ID, false); err != nil {
			m.message, m.failed = "Could not undo: "+err.Error(), true
			return m
		}
		m.Findings = slices.Insert(slices.Clone(m.Findings), m.hidden.at, m.hidden.finding)
		m.selected, m.hidden, m.more = m.hidden.at, nil, false
		return m
	}
	if len(m.Findings) == 0 || m.Findings[m.selected].Fixed.IsZero() {
		m.message, m.failed = "Nothing to undo here.", true
		return m
	}
	open, err := m.Undo(m.Findings[m.selected])
	if err != nil {
		m.message, m.failed = "Could not undo: "+err.Error(), true
		return m
	}
	m.replace(open)
	m.message = "Undone. Everything is as it was."
	return m
}

// View implements tea.Model.
func (m model) View() tea.View {
	head, foot := m.head(), m.foot()
	room := max(1, m.height-len(head)-len(foot))
	var body []string
	if m.settings {
		body = m.settingLines(room)
	} else if m.more {
		all := m.everything()
		body = all[min(m.scroll, len(all)-1):]
	} else {
		body = m.overview(room)
	}
	body = append(head, body[:min(len(body), room)]...)
	room += len(head)
	// The keys stay at the bottom, wherever the text ends.
	for len(body) < room {
		body = append(body, "")
	}
	view := tea.NewView(strings.Join(append(body, foot...), "\n"))
	view.AltScreen = true
	return view
}

// head is the same whatever is under it, and stays when that scrolls.
func (m model) head() []string {
	page := ui.NewPage(min(m.width, readable), m.colors)
	page.Space()
	page.Masthead(ui.Masthead{Title: m.summary(), Done: m.fixed(), Total: len(m.Findings), About: m.About + ", " + m.Extent}, m.height >= tall)
	if m.hasSettings() {
		open := 0
		if m.settings {
			open = 1
		}
		if m.height >= tall {
			page.Space()
		}
		page.Tabs(tabs, open)
	}
	if !m.hasSettings() || m.height >= roomy {
		page.Space()
	}
	return strings.Split(strings.TrimSuffix(page.String(), "\n"), "\n")
}

// foot keeps a line free for the message, so that nothing moves when there is one.
func (m model) foot() []string {
	page := ui.NewPage(m.width, m.colors)
	if m.message != "" {
		page.Message(m.message, m.failed)
	} else {
		page.Space()
	}
	page.Keys(m.keys())
	return strings.Split(strings.TrimSuffix(page.String(), "\n"), "\n")
}

func (m model) keys() []ui.Key {
	if m.settings {
		return m.settingKeys()
	}
	last := []ui.Key{{Name: "q", Does: "quit"}}
	if m.hasSettings() {
		last = []ui.Key{{Name: "tab", Does: "settings"}, last[0]}
	}
	if len(m.Findings) == 0 {
		return last
	}
	f := m.Findings[m.selected]
	notUseful := ui.Key{Name: "x", Does: "not useful"}
	var keys []ui.Key
	switch {
	case !f.Fixed.IsZero():
		keys = append(keys, ui.Key{Name: "u", Does: "undo"})
	case f.Fix != nil && f.Fix.Kind == finding.Tool:
		keys = append(keys, ui.Key{Name: "enter", Does: "open its page", Main: true}, notUseful)
	case f.Fix != nil && f.Fix.Kind != finding.Manual:
		keys = append(keys, ui.Key{Name: "enter", Does: "fix it", Main: true}, notUseful)
	default:
		keys = append(keys, notUseful)
	}
	if m.more {
		return append(keys, ui.Key{Name: "↑↓", Does: "scroll"}, ui.Key{Name: "esc", Does: "back"})
	}
	return append(append(keys, ui.Key{Name: "↑↓", Does: "choose"}, ui.Key{Name: "w", Does: "more"}), last...)
}

func (m model) lastScroll() int {
	if !m.more {
		return 0
	}
	return max(0, len(m.everything())-(m.height-len(m.head())-len(m.foot())))
}

const (
	minChoices = 3
	someSkills = 6
	// readable is the widest that text is easy to read.
	readable = 92
	// From wide on, the details go beside the list. Wider than widest is no
	// use to either.
	wide, widest = 120, 136
	// tall is where the large logo leaves enough room for the rest.
	tall = 28
	// From roomy on, there is an empty line under the tabs.
	roomy = 20
)

// overview shows the list, and the selected finding beside or under it.
func (m model) overview(room int) []string {
	width, beside := min(m.width, readable), false
	if m.width >= wide {
		width, beside = min(m.width, widest), true
	}
	page := ui.NewPage(width, m.colors)
	note := ui.NewPage(width, m.colors)
	if m.Note != "" {
		note.Space()
		note.Plain().Dim(m.Note)
	}
	room -= strings.Count(note.String(), "\n")
	switch {
	case len(m.Findings) == 0:
	case beside:
		m.beside(page, width-4, room)
	default:
		m.stacked(page, width-4, room)
	}
	return strings.Split(strings.TrimSuffix(page.String()+note.String(), "\n"), "\n")
}

func (m model) beside(page *ui.Screen, width, room int) {
	const gap = 2
	left := width * 11 / 20
	right := width - left
	list := page.Panel(left - gap)
	list.Space() // level with the first line in the card
	m.list(list, room-1, false)
	card := page.Panel(right)
	m.card(card, right, len(list.Lines())+1, room, true)
	page.Beside(list.Lines(), card.Lines(), left)
}

func (m model) stacked(page *ui.Screen, width, room int) {
	// The list gives way to the card, but only so far. It makes room for the
	// tallest card, so that it does not move from one finding to the next.
	most := min(m.tallest(page, width, false), max(room*2/3, room-len(m.Findings)), room-minChoices)
	m.list(page, room-most, true)
	if most > ui.CardFrameHeight {
		m.card(page, width, 0, most, false)
	}
}

// list shows as many findings as fit, always with the selected one.
func (m model) list(page *ui.Screen, room int, tags bool) {
	shown := max(1, min(len(m.Findings), room))
	cut := shown < len(m.Findings) && shown > minChoices
	if cut {
		shown--
	}
	first := max(0, min(m.selected-shown/2, len(m.Findings)-shown))
	for i := first; i < first+shown; i++ {
		f := m.Findings[i]
		row := ui.Choice{Label: strings.TrimSuffix(f.Title, "."), State: state(f), Selected: i == m.selected}
		if tags {
			row.Tag = tag(f)
		}
		page.Choice(row)
	}
	if cut {
		page.Plain().Dim(fmt.Sprintf("    %d of %d", m.selected+1, len(m.Findings)))
	}
}

// tallest is the height of the card that needs the most room.
func (m model) tallest(page *ui.Screen, width int, title bool) int {
	most := 0
	for _, f := range m.Findings {
		most = max(most, len(m.details(page, width, f, title)))
	}
	return most + ui.CardFrameHeight
}

// card shows the selected finding in at least and at most so many lines.
func (m model) card(page *ui.Screen, width, least, most int, title bool) {
	details := m.details(page, width, m.Findings[m.selected], title)
	if left := max(1, most-ui.CardFrameHeight); len(details) > left {
		more := page.Panel(width - ui.CardFrameWidth)
		more.Plain().Dim(fmt.Sprintf("%s more. Press w to see all.", text.Count(len(details)-left+1, "line")))
		details = append(details[:left-1:left-1], more.Lines()[0])
	}
	page.Card(details, min(least, most))
}

// details says what happens and what the fix changes.
func (m model) details(page *ui.Screen, width int, f finding.Finding, title bool) []string {
	inside := page.Panel(width - ui.CardFrameWidth)
	c := inside.Plain()
	if title {
		c.Title(strings.TrimSuffix(f.Title, "."))
		if f.Security {
			c.Urgent("Security")
		}
		inside.Space()
	}
	m.describe(c, f, false)
	return inside.Lines()
}

func (m model) fixed() int {
	fixed := 0
	for _, f := range m.Findings {
		if !f.Fixed.IsZero() {
			fixed++
		}
	}
	return fixed
}

func (m model) summary() string {
	fixed := m.fixed()
	open := len(m.Findings) - fixed
	switch {
	case open == 0 && fixed == 0:
		return "Nothing to fix right now."
	case open == 0:
		return "All fixed."
	case fixed == 0:
		return text.Count(open, "thing") + " to fix"
	}
	return fmt.Sprintf("%s to fix, %d fixed", text.Count(open, "thing"), fixed)
}

func tag(f finding.Finding) string {
	switch {
	case !f.Fixed.IsZero():
		return "fixed"
	case f.Security:
		return "security"
	}
	return string(f.Subject)
}

func state(f finding.Finding) ui.State {
	switch {
	case !f.Fixed.IsZero():
		return ui.Done
	case f.Security && (f.Challenge == nil || !f.Challenge.Doubt):
		return ui.Urgent
	}
	return ui.Open
}

// describe names only some of a long list of skills, unless all is set.
func (m model) describe(c ui.Section, f finding.Finding, all bool) {
	c.Text(strings.TrimSpace(f.Impact + " " + f.Seen()))
	if f.Challenge != nil && f.Challenge.Doubt {
		c.Text("Not certain: " + f.Challenge.Reason)
	}
	c.Space()
	switch {
	case !f.Fixed.IsZero():
		c.Heading("Fixed on " + f.Fixed.Local().Format("2 January"))
		if f.SeenSince > 0 {
			c.Text("It was still seen " + text.Count(f.SeenSince, "time") + " after that.")
		}
	case f.Fix == nil:
		return
	case f.Fix.Kind == finding.Manual:
		c.Heading("You need to do this yourself")
	default:
		c.Heading("The fix")
	}
	c.Text(f.Fix.About)
	if f.Fix.Kind == finding.Command {
		c.Text("Type /" + f.Fix.Name + " to use it.")
	}
	switch {
	case f.Fix.Kind == finding.Tool:
		c.Dim("cot does not install it, and has not reviewed its security: " + f.Fix.URL)
	case f.Fix.Kind != finding.Manual:
		c.Space()
		verb := "Adds to "
		if !f.Fixed.IsZero() {
			verb = "Added to "
		}
		c.Dim(verb + m.Place(*f.Fix))
		fix := *f.Fix
		if !all && len(fix.Hide) > someSkills {
			fix.Hide = append(slices.Clone(fix.Hide[:someSkills]), fmt.Sprintf("and %d more", len(fix.Hide)-someSkills))
		}
		for _, line := range fix.Lines() {
			c.Code(line)
		}
	}
}

// everything shows a finding with all of its fix and where it was seen.
func (m model) everything() []string {
	f := m.Findings[m.selected]
	page := ui.NewPage(min(m.width, readable), m.colors)
	c := page.Plain()
	c.Title(f.Title)
	page.Space()
	m.describe(c, f, true)
	page.Space()
	if f.Challenge != nil && !f.Challenge.Doubt {
		c.Heading("Why it held up")
		c.Text(f.Challenge.Reason)
		page.Space()
	}
	c.Heading("Where it was seen")
	page.Space()
	for _, e := range f.Evidence {
		if e.SessionID == "" {
			c.Text(e.Detail)
			continue
		}
		c.Entry(e.Time.Local().Format("2 January 15:04"), filepath.Base(e.Dir), e.Detail, "")
	}
	return page.Lines()
}
