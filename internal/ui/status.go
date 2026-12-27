package ui

import (
	"io"

	"github.com/charmbracelet/x/ansi"
)

// Status is one line that says what is happening right now. It is for a person
// who waits, so it shows nothing outside a terminal, and it leaves no trace.
type Status struct {
	s     *Screen
	shown string
}

// NewStatus returns a Status that writes to out.
func NewStatus(out io.Writer) *Status { return &Status{s: NewScreen(out)} }

// Say replaces the line. Done and total draw a meter, unless total is 0.
func (l *Status) Say(what string, done, total int) {
	if !l.s.terminal {
		return
	}
	line := l.s.dim.Render(Cut(what, l.s.width-meterWidth-2*margin))
	if total > 0 {
		line = l.s.meter(done, total, meterWidth) + "  " + line
	}
	if line != l.shown {
		l.shown = line
		l.write("\r" + ansi.EraseLineRight + ansi.CursorForward(margin) + line)
	}
}

// Clear takes the line away.
func (l *Status) Clear() {
	if l.shown != "" {
		l.shown = ""
		l.write("\r" + ansi.EraseLineRight)
	}
}

func (l *Status) write(s string) {
	// A lost line is not worth stopping for.
	_, _ = io.WriteString(l.s.out, s)
}
