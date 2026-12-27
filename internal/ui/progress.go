package ui

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

// Progress shows the steps of a long task. In a terminal it is a list whose
// steps are ticked off, and elsewhere a line for each step as it finishes.
type Progress struct {
	s     *Screen
	live  bool
	steps []step
	last  string
	// drawn is how many lines of the list are on the screen.
	drawn int
}

type step struct {
	name, result string
	done, failed bool
}

const stepWidth = 24

// NewProgress returns a Progress that writes to out.
func NewProgress(out io.Writer) *Progress {
	file, ok := out.(term.File)
	return &Progress{s: NewScreen(out), live: ok && term.IsTerminal(file.Fd())}
}

// Start says what is about to happen, and in which steps. After them, last
// says what is left to do.
func (p *Progress) Start(title, about string, steps []string, last string) {
	p.last = last
	for _, name := range steps {
		p.steps = append(p.steps, step{name: name})
	}
	p.s.Space()
	p.s.Masthead(Masthead{Title: title, About: about}, p.live)
	p.s.Space()
	p.write()
	p.draw()
}

// Finish reports that a step is done, or has failed.
func (p *Progress) Finish(name, result string, failed bool) {
	for i := range p.steps {
		if p.steps[i].name == name {
			p.steps[i] = step{name, result, true, failed}
			if !p.live {
				p.row(p.steps[i])
				p.write()
			}
		}
	}
	p.draw()
}

func (p *Progress) draw() {
	if !p.live {
		return
	}
	if p.drawn > 0 {
		p.s.body.WriteString(ansi.CursorUp(p.drawn) + "\r" + ansi.EraseScreenBelow)
	}
	left := len(p.steps)
	for _, one := range p.steps {
		p.row(one)
		if one.done {
			left--
		}
	}
	p.s.Space()
	status := fmt.Sprintf("%d of %d done", len(p.steps)-left, len(p.steps))
	if left == 0 {
		status = p.last
	}
	p.s.line(0, p.s.meter(len(p.steps)-left, max(1, len(p.steps)), meterWidth)+"  "+p.s.dim.Render(Cut(status, p.s.width-meterWidth-2)))
	p.drawn = len(p.steps) + 2
	p.write()
}

func (p *Progress) row(one step) {
	sign, name := p.s.faint.Render("○"), p.s.dim
	switch {
	case one.failed:
		sign, name = p.s.alert.Render("!"), p.s.text
	case one.done:
		sign, name = p.s.accent.Render("✓"), p.s.text
	}
	// A wrapped line would upset the count of lines.
	result := strings.Join(strings.Fields(one.result), " ")
	p.s.line(0, sign+" "+name.Render(pad(Cut(one.name, stepWidth), stepWidth))+"  "+p.s.dim.Render(Cut(result, max(1, p.s.width-stepWidth-4))))
}

func (p *Progress) write() {
	// A lost progress line is not worth stopping for.
	_, _ = io.WriteString(p.s.out, p.s.body.String())
	p.s.body.Reset()
}
