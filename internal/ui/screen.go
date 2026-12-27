// Package ui is cot's look in the terminal: its colors, and the few building
// blocks that every screen is made of. Colors come from cot's dashboard.
//
// Meaning never depends on color alone, so output reads the same in a pipe, in
// a log, and with NO_COLOR set.
package ui

import (
	"image/color"
	"io"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
)

const (
	margin       = 2
	maxWidth     = 88
	defaultWidth = 80
	minWidth     = 30
	// gutter is the space for the chip to the left of a section's text.
	gutter = 12
	// narrow is where a gutter would leave too little room for text.
	narrow = 64
)

// Tone picks the color of a chip.
type Tone int

// The tones of a chip.
const (
	Calm Tone = iota
	Alert
)

// Screen collects one page of output and writes it in a single step.
type Screen struct {
	out   io.Writer
	width int
	// terminal is set if a person sees this, and not a file or a program.
	terminal bool
	// margin is the space to the left of everything.
	margin int
	body   strings.Builder

	title, text, dim, faint, accent, command, alert lipgloss.Style
	// selection fills the selected row, added the lines that a fix adds, and
	// hairline draws frames.
	selection, added, hairline lipgloss.Style
	// The tile is the ground of the logo, and tileDot its full stop.
	tile, tileDot, tileEdge lipgloss.Style
	chips                   map[Tone]lipgloss.Style
}

// NewScreen returns a Screen that suits out: its width, its colors, and
// whether its background is dark.
func NewScreen(out io.Writer) *Screen {
	width, profile := defaultWidth, colorprofile.Detect(out, os.Environ())
	colors := Colors{Few: profile < colorprofile.TrueColor}
	file, ok := out.(term.File)
	terminal := ok && term.IsTerminal(file.Fd())
	if terminal {
		if w, _, err := term.GetSize(file.Fd()); err == nil && w > 0 {
			width = w
		}
		if profile > colorprofile.ASCII {
			colors.Light = !lipgloss.HasDarkBackground(os.Stdin, file)
		}
	}
	s := newScreen(colorprofile.NewWriter(out, os.Environ()), width, colors)
	s.terminal = terminal
	return s
}

func newScreen(out io.Writer, width int, colors Colors) *Screen {
	p := newPalette(!colors.Light)
	ground := brandGround
	if colors.Few {
		ground = brandGroundOfFew
	}
	style := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	chip := lipgloss.NewStyle().Bold(true).Padding(0, 1)
	return &Screen{
		out:     out,
		width:   max(minWidth, min(width, maxWidth)-2*margin),
		margin:  margin,
		title:   style(p.text).Bold(true),
		text:    style(p.text),
		dim:     style(p.dim),
		faint:   style(p.faint),
		accent:  style(p.accent).Bold(true),
		command: style(p.accent),
		alert:   style(p.alert).Bold(true),

		selection: style(p.text).Bold(true).Background(p.selection),
		added:     style(p.text).Background(p.surface),
		hairline:  style(p.hairline),

		tile:     style(brandInk).Background(ground),
		tileDot:  style(brandDot).Background(ground),
		tileEdge: style(ground),
		chips: map[Tone]lipgloss.Style{
			Calm:  chip.Foreground(p.onAccent).Background(p.accent),
			Alert: chip.Foreground(p.onAlert).Background(p.alert),
		},
	}
}

// NewPage returns a Screen for a program that draws the terminal itself. It
// uses all of width. Use String or Lines to get the result.
func NewPage(width int, colors Colors) *Screen {
	s := newScreen(io.Discard, width, colors)
	s.width = max(minWidth, width-2*margin)
	s.terminal = true
	return s
}

// String returns what was added so far.
func (s *Screen) String() string { return s.body.String() }

// Flush writes the page.
func (s *Screen) Flush() error {
	_, err := io.WriteString(s.out, "\n"+strings.TrimRight(s.body.String(), "\n")+"\n\n")
	return err
}

// Header starts a page with the logo, what the page is about, and its extent, if any.
func (s *Screen) Header(about, extent string) {
	s.Masthead(Masthead{Title: about, About: extent}, s.terminal)
	s.Space()
}

// Space adds an empty line.
func (s *Screen) Space() { s.body.WriteByte('\n') }

// Section is a block of text with a chip to its left, or above it when the
// terminal is narrow.
type Section struct {
	s      *Screen
	indent int
}

// Section starts a block with a chip and a title.
func (s *Screen) Section(label string, tone Tone, title string) Section {
	chip := s.chips[tone].Render(label)
	if s.width < narrow {
		s.line(0, chip)
		s.wrapped(0, "", s.title, title)
		return Section{s, 0}
	}
	first, rest, _ := strings.Cut(lipgloss.Wrap(title, s.width-gutter, ""), "\n")
	s.line(0, chip+strings.Repeat(" ", max(1, gutter-lipgloss.Width(chip)))+s.title.Render(first))
	if rest != "" {
		s.wrapped(gutter, "", s.title, strings.ReplaceAll(rest, "\n", " "))
	}
	return Section{s, gutter}
}

// Plain returns a section without a chip, using the full width.
func (s *Screen) Plain() Section { return Section{s, 0} }

// Title adds a line that stands out.
func (c Section) Title(text string) { c.s.wrapped(c.indent, "", c.s.title, text) }

// Urgent adds a remark that must not be missed.
func (c Section) Urgent(text string) { c.s.wrapped(c.indent, "", c.s.alert.Bold(false), text) }

// Heading adds the title of a part.
func (c Section) Heading(text string) { c.s.wrapped(c.indent, "", c.s.accent, text) }

// Code adds a line that a fix puts into a file, on a ground of its own. It may
// wrap, and only its first line gets the sign.
func (c Section) Code(text string) {
	width := c.s.width - c.indent
	sign := "+ "
	for _, line := range wrap(text, width-4) {
		c.s.line(c.indent, c.s.added.Foreground(c.s.command.GetForeground()).Render(" "+sign)+c.s.added.Render(pad(line, width-3)))
		sign = "  "
	}
}

// Text adds a paragraph.
func (c Section) Text(text string) { c.s.wrapped(c.indent, "", c.s.text, text) }

// Dim adds a paragraph of lesser importance.
func (c Section) Dim(text string) { c.s.wrapped(c.indent, "", c.s.dim, text) }

// Space adds an empty line.
func (c Section) Space() { c.s.Space() }

// Labeled adds a paragraph with a short label before it.
func (c Section) Labeled(label, text string) {
	c.s.wrapped(c.indent, c.s.faint.Render(pad(label, 5)), c.s.text, text)
}

// Command adds a command to run, after a label if there is one. It is never wrapped, so that it can
// be copied.
func (c Section) Command(label, command string) {
	if label != "" {
		label = c.s.faint.Render(pad(label, 5) + " ")
	}
	c.s.line(c.indent, label+c.s.command.Render(command))
}

// Block adds text exactly as it is, so that it can be copied.
func (c Section) Block(text string) {
	for line := range strings.SplitSeq(text, "\n") {
		c.s.line(c.indent, c.s.command.Render(strings.ReplaceAll(line, "\t", "    ")))
	}
}

// Bar is one row of a bar chart.
type Bar struct {
	Label string
	Value int
	// Text is how the value is written.
	Text string
	// Rest marks a row that sums up everything not shown. It gets no bar, since
	// it would dwarf the rows that matter.
	Rest bool
}

const (
	barWidth      = 20
	maxLabelWidth = 26
)

// Bars adds a bar chart. A single row gets no bar, as there is nothing to
// compare it with.
func (c Section) Bars(bars []Bar) {
	labels, values, top := 0, 0, 1
	for _, b := range bars {
		labels = max(labels, lipgloss.Width(b.Label))
		values = max(values, lipgloss.Width(b.Text))
		if !b.Rest {
			top = max(top, b.Value)
		}
	}
	room := c.s.width - c.indent - values - 4
	size := barWidth
	if len(bars) < 2 || room < barWidth+10 {
		size = 0
	}
	labels = max(8, min(labels, maxLabelWidth, room-size))

	for _, b := range bars {
		name := c.s.text
		if b.Rest {
			name = c.s.dim
		}
		row := name.Render(pad(Cut(b.Label, labels), labels)) + "  "
		switch {
		case size > 0 && b.Rest:
			row += strings.Repeat(" ", size+2)
		case size > 0:
			full := max(1, b.Value*size/top)
			// Two weights of line, so that the bar shows without color too.
			row += c.s.command.Render(strings.Repeat("━", full)) + c.s.faint.Render(strings.Repeat("─", size-full)) + "  "
		}
		c.s.line(c.indent, row+c.s.dim.Render(strings.Repeat(" ", values-lipgloss.Width(b.Text))+b.Text))
	}
}

// Rows adds pairs of a name and its description, aligned.
func (c Section) Rows(rows [][2]string) {
	names := 0
	for _, r := range rows {
		names = max(names, lipgloss.Width(r[0]))
	}
	for _, r := range rows {
		c.s.wrapped(c.indent, c.s.command.Render(pad(r[0], names+3)), c.s.dim, r[1])
	}
}

// Entry adds a list item: when and where, then what happened.
func (c Section) Entry(when, where, what, id string) {
	if id == "" {
		c.s.line(c.indent, c.s.dim.Render(when)+"  "+c.s.title.Render(where))
		c.s.wrapped(c.indent, "", c.s.text, what)
		c.s.Space()
		return
	}
	head := c.s.dim.Render(when) + "  " + c.s.title.Render(where)
	// The ID matters least, so it goes to the far side when there is room.
	gap := c.s.width - c.indent - lipgloss.Width(head) - lipgloss.Width(id)
	if gap >= 2 {
		head += strings.Repeat(" ", gap) + c.s.faint.Render(id)
	}
	c.s.line(c.indent, head)
	c.s.wrapped(c.indent, "", c.s.text, what)
	if gap < 2 {
		c.s.line(c.indent, c.s.faint.Render(id))
	}
	c.s.Space()
}

func (s *Screen) line(indent int, text string) {
	s.body.WriteString(strings.TrimRight(strings.Repeat(" ", s.margin+indent)+text, " ") + "\n")
}

// wrapped writes text over as many lines as it needs. Lines after the first
// align with the text, not with the prefix.
func (s *Screen) wrapped(indent int, prefix string, style lipgloss.Style, text string) {
	hang := lipgloss.Width(prefix)
	for i, line := range wrap(text, s.width-indent-hang) {
		if i == 0 {
			s.line(indent, prefix+style.Render(line))
		} else {
			s.line(indent+hang, style.Render(line))
		}
	}
}

func wrap(text string, width int) []string {
	// A command such as "git push --force" must not break at its dashes.
	text = strings.ReplaceAll(text, "-", unbreakable)
	lines := strings.Split(lipgloss.Wrap(text, max(10, width), ""), "\n")
	for i, line := range lines {
		lines[i] = strings.ReplaceAll(strings.TrimRight(line, " "), unbreakable, "-")
	}
	return lines
}

// unbreakable is a hyphen at which a line does not break.
const unbreakable = "\u2011"

func pad(text string, width int) string {
	return text + strings.Repeat(" ", max(0, width-lipgloss.Width(text)))
}

// Cut shortens text to a width, marking that something is missing.
func Cut(text string, width int) string {
	if lipgloss.Width(text) <= width {
		return text
	}
	var b strings.Builder
	used := 0
	for _, r := range text {
		w := lipgloss.Width(string(r))
		if used+w > width-1 {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return strings.TrimRight(b.String(), " ") + "…"
}
