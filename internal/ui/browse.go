package ui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// State is how far a row of a list is.
type State int

// The states of a row.
const (
	Open State = iota
	Urgent
	Done
)

// Choice is a row of a list to choose from.
type Choice struct {
	Label string
	// Tag is an optional word on the right.
	Tag      string
	State    State
	Selected bool
}

// Choice adds a row. Its state and whether it is selected also show in signs,
// for those who see no color.
func (s *Screen) Choice(c Choice) {
	sign, signStyle, label, tag := "○", s.faint, s.text, s.faint
	switch c.State {
	case Urgent:
		sign, signStyle, tag = "●", s.alert, s.alert.Bold(false)
	case Done:
		sign, signStyle, label = "✓", s.accent, s.dim
	}
	marker := "  "
	if c.Selected {
		marker = "› "
		onFill := func(style lipgloss.Style) lipgloss.Style { return style.Background(s.selection.GetBackground()) }
		signStyle, label, tag = onFill(signStyle), s.selection, onFill(s.text)
	}
	if c.Tag != "" {
		c.Tag = "  " + c.Tag
	}
	width := s.width - 5 - lipgloss.Width(c.Tag)
	s.line(0, label.Render(marker)+signStyle.Render(sign)+label.Render(" "+pad(Cut(c.Label, width), width))+tag.Render(c.Tag+" "))
}

// Panel returns an empty Screen for a part of this one that is width wide.
func (s *Screen) Panel(width int) *Screen {
	panel := *s
	panel.body = strings.Builder{}
	panel.width, panel.margin = max(10, width), 0
	return &panel
}

// Lines returns what was added so far, without empty lines at the end.
func (s *Screen) Lines() []string {
	return strings.Split(strings.TrimRight(s.body.String(), "\n"), "\n")
}

// CardFrame is what a card takes off the width and the height of its content.
const (
	CardFrameWidth  = 4
	CardFrameHeight = 2
)

// Card adds lines in a frame that is at least height lines high in all.
func (s *Screen) Card(lines []string, height int) {
	side := s.hairline.Render("│")
	inner := s.width - CardFrameWidth
	edge := strings.Repeat("─", s.width-2)
	s.line(0, s.hairline.Render("╭"+edge+"╮"))
	for i := range max(len(lines), height-CardFrameHeight) {
		text := ""
		if i < len(lines) {
			text = lines[i]
		}
		s.line(0, side+" "+pad(text, inner)+" "+side)
	}
	s.line(0, s.hairline.Render("╰"+edge+"╯"))
}

// Beside adds two blocks of lines next to each other. The left one takes
// leftWidth, including the space between them.
func (s *Screen) Beside(left, right []string, leftWidth int) {
	for i := range max(len(left), len(right)) {
		var l, r string
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		s.line(0, pad(l, leftWidth)+r)
	}
}

// Key says what a key does.
type Key struct {
	Name, Does string
	// Main marks the key that most people want next.
	Main bool
}

// Keys adds a line that explains the keys, or more lines if they do not fit.
func (s *Screen) Keys(keys []Key) {
	const between = 3
	row, used := "", 0
	for _, k := range keys {
		key := s.title.Render(k.Name) + " " + s.dim.Render(k.Does)
		if k.Main {
			key = s.chips[Calm].Render(k.Name + " " + k.Does)
		}
		width := lipgloss.Width(key)
		switch {
		case used == 0:
			row, used = key, width
		case used+between+width > s.width:
			s.line(0, row)
			row, used = key, width
		default:
			row += strings.Repeat(" ", between) + key
			used += between + width
		}
	}
	s.line(0, row)
}

// Message says how something went.
func (s *Screen) Message(text string, failed bool) {
	sign := s.accent.Render("✓ ")
	if failed {
		sign = s.alert.Render("! ")
	}
	s.wrapped(0, sign, s.title, text)
}

// Tabs adds the names of the parts of a screen. The one that is open is
// underlined, so that it also shows without color.
func (s *Screen) Tabs(names []string, open int) {
	var row []string
	for i, name := range names {
		style := s.dim
		if i == open {
			style = s.accent.Underline(true)
		}
		row = append(row, style.Render(name))
	}
	s.line(0, strings.Join(row, "   "))
}

// Option adds a row with the name of a setting and what it is set to.
func (s *Screen) Option(name, value string, selected bool) {
	marker, label, choice := "  ", s.text, s.command
	if selected {
		marker, label = "› ", s.selection
		choice = s.selection
		value = "‹ " + value + " ›"
	} else {
		value += "  " // in line with the selected one
	}
	room := s.width - 3 - lipgloss.Width(value)
	s.line(0, label.Render(marker+pad(Cut(name, room), room))+choice.Render(value+" "))
}

// Dropdown adds a row with a name and what is chosen, which opens a list.
func (s *Screen) Dropdown(name, value string, selected bool) {
	marker, label, choice := "  ", s.text, s.command
	if selected {
		marker, label, choice = "› ", s.selection, s.selection
	}
	const nameWidth = 16
	s.line(0, label.Render(marker+pad(Cut(name, nameWidth), nameWidth))+choice.Render(Cut(value, max(1, s.width-nameWidth-6))+" ▼ "))
}

// Pick adds one entry of an open list, with a remark at the end of the line.
func (s *Screen) Pick(value, remark string, selected bool) {
	marker, label, about := "    ", s.text, s.dim
	if selected {
		marker, label, about = "  › ", s.selection, s.selection
	}
	remark = Cut(remark, max(0, s.width/2))
	room := max(1, s.width-lipgloss.Width(marker)-lipgloss.Width(remark)-3)
	s.line(0, label.Render(marker+pad(Cut(value, room), room))+about.Render("  "+remark+" "))
}

// Button adds something that enter does.
func (s *Screen) Button(does string, selected bool) {
	if selected {
		s.line(0, s.selection.Render("› ")+s.chips[Calm].Render(does))
		return
	}
	s.line(0, "  "+s.text.Render(does))
}
