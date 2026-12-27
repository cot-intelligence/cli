package ui

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Progress shows the steps of a long task. In a terminal it is a list whose
// steps are ticked off, and elsewhere a line for each step as it finishes.
//
// It is redrawn every second with the time that has passed, so that it never
// looks stuck. Its methods may be called at the same time.
type Progress struct {
	// Continued leaves out the logo, since what is above already has it.
	Continued bool

	mu    sync.Mutex
	s     *Screen
	steps []step
	last  string
	// drawn is how many lines of the list are on the screen.
	drawn   int
	started time.Time
	stop    chan struct{}
}

type step struct {
	name string
	// result is how it ended or, until then, what it is doing.
	result                string
	started, done, failed bool
}

const stepWidth = 24

// NewProgress returns a Progress that writes to out.
func NewProgress(out io.Writer) *Progress {
	return &Progress{s: NewScreen(out)}
}

// Start says what is about to happen, and in which steps. After them, last
// says what is left to do.
func (p *Progress) Start(title, about string, steps []string, last string) {
	p.last = last
	for _, name := range steps {
		p.steps = append(p.steps, step{name: name})
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.s.Space()
	if p.Continued {
		c := p.s.Plain()
		c.Title(title)
		c.Dim(about)
		p.s.Space()
	} else {
		p.s.Header(title, about)
	}
	p.write()
	p.started, p.stop = time.Now(), make(chan struct{})
	p.draw()
	if p.s.terminal {
		go p.tick(p.stop)
	}
}

func (p *Progress) tick(stop chan struct{}) {
	every := time.NewTicker(time.Second)
	defer every.Stop()
	for {
		select {
		case <-stop:
			return
		case <-every.C:
			p.mu.Lock()
			select {
			case <-stop: // stopped while waiting for the lock
			default:
				p.draw()
			}
			p.mu.Unlock()
		}
	}
}

// Stop leaves the list as it is.
func (p *Progress) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
	}
}

// Doing reports what a step is busy with.
func (p *Progress) Doing(name, what string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.steps {
		if one := &p.steps[i]; one.name == name && !one.done {
			one.started, one.result = true, what
		}
	}
	p.draw()
}

// Finish reports that a step is done, or has failed.
func (p *Progress) Finish(name, result string, failed bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for i := range p.steps {
		if p.steps[i].name == name {
			p.steps[i] = step{name, result, true, true, failed}
			if !p.s.terminal {
				p.row(p.steps[i])
				p.write()
			}
		}
	}
	p.draw()
}

func (p *Progress) draw() {
	if !p.s.terminal {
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
	status += "  " + clock(time.Since(p.started))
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
	case one.started:
		sign, name = p.s.accent.Render("●"), p.s.text
	default:
		one.result = "waiting"
	}
	// A wrapped line would upset the count of lines.
	result := strings.Join(strings.Fields(one.result), " ")
	p.s.line(0, sign+" "+name.Render(pad(Cut(one.name, stepWidth), stepWidth))+"  "+p.s.dim.Render(Cut(result, max(1, p.s.width-stepWidth-4))))
}

func clock(d time.Duration) string {
	return fmt.Sprintf("%d:%02d", int(d.Minutes()), int(d.Seconds())%60)
}

func (p *Progress) write() {
	// A lost progress line is not worth stopping for.
	_, _ = io.WriteString(p.s.out, p.s.body.String())
	p.s.body.Reset()
}
