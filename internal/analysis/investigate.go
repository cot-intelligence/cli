package analysis

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/memory"
)

// enoughNew is how many new messages from the person make it worth studying an
// area again. Fewer can hardly change the answer.
const enoughNew = 20

// atOnce is how many areas are investigated at the same time.
const atOnce = 4

// Due returns the areas that have not been investigated, or not since a fair
// amount of new material came in. With fresh set, it returns all of them.
func (s *Study) Due(known *memory.Scope, fresh bool) []area.Area {
	var due []area.Area
	for _, a := range area.All {
		last := known.Areas[a.ID]
		if fresh || !last.Usable() || s.messagesSince(last.At) >= enoughNew {
			due = append(due, a)
		}
	}
	return due
}

func (s *Study) messagesSince(at time.Time) int {
	n := 0
	for _, t := range s.prompts {
		if t.After(at) {
			n++
		}
	}
	return n
}

// Watch is told how an investigation goes. Its functions may be called at the
// same time.
type Watch struct {
	// Doing says in a few words what happens in an area.
	Doing func(area.Area, string)
	// Done is called after each area.
	Done func(area.Area, investigate.Result, error)
}

// Investigate has agents study the given areas and records what they find. One
// area that fails does not stop the others; the report says why it is missing.
func (s *Study) Investigate(ctx context.Context, runner investigate.Runner, m *memory.Memory, known *memory.Scope, areas []area.Area, watch Watch) error {
	local := s.Report.Findings
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		slots    = make(chan struct{}, atOnce)
		failures = map[string]string{}
	)
	// Read what is known before the first agent can change it.
	before := results(known)
	var fixed []finding.Finding
	for _, f := range m.FixedIn(s.Report.Project) {
		fixed = append(fixed, f.Finding)
	}
	for _, a := range areas {
		in := investigate.Input{Library: s.Library, Local: local, Known: before[a.ID].Findings, SetAside: before[a.ID].Rejected, Fixed: fixed, Projects: s.projects, Doing: func(what string) { watch.Doing(a, what) }}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			result, cost, err := investigate.Area(ctx, runner, a, in)

			mu.Lock()
			defer mu.Unlock()
			s.Report.CostUSD += cost
			if err != nil {
				failures[a.ID] = err.Error()
			} else {
				known.Replace(a.ID, s.now, result)
			}
			if ctx.Err() == nil {
				watch.Done(a, result, err)
			}
		})
	}
	wg.Wait()
	for _, a := range area.All {
		s.Report.Areas = append(s.Report.Areas, AreaStatus{ID: a.ID, Error: failures[a.ID]})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(failures) == len(areas) {
		return nil
	}

	findings, _ := investigate.Combine(local, results(known))
	if len(findings) < 2 {
		return nil
	}
	verdict, cost, err := investigate.Judge(ctx, runner, findings)
	s.Report.CostUSD += cost
	if err != nil {
		// Without a verdict the findings are still good, only less well ordered.
		return ctx.Err()
	}
	known.Verdict = verdict
	return nil
}

func results(known *memory.Scope) map[string]investigate.Result {
	r := map[string]investigate.Result{}
	for id, i := range known.Areas {
		if i.Usable() {
			r[id] = i.Result
		}
	}
	return r
}

// Complete adds what is known from investigations to the report.
func (s *Study) Complete(m *memory.Memory, known *memory.Scope) {
	r := s.Report
	findings, checked := investigate.Combine(r.Findings, results(known))
	ranked, weak := known.Verdict.Apply(findings)
	r.SetAside = append(checked, weak...)

	fixed := s.fixed(m, findings)
	r.Findings = []finding.Finding{}
	for _, f := range ranked {
		if _, dismissed := m.Dismissed[f.ID]; dismissed || s.outdated(f) || finding.Find(fixed, f.ID) != nil {
			continue
		}
		if f.Fix != nil && f.Fix.Kind == finding.Setting {
			// A saved rule may be from before cot knew that it does harm.
			fix := change.Usable(*f.Fix)
			if change.Check(fix) != nil {
				continue
			}
			f.Fix = &fix
		}
		if percent, ok := s.percent(f); ok {
			f.Trend = known.Track(f.ID, s.now, percent)
		}
		r.Findings = append(r.Findings, f)
	}
	// What is not certain comes last, however serious it would be.
	slices.SortStableFunc(r.Findings, func(a, b finding.Finding) int { return doubt(a) - doubt(b) })
	r.Findings = append(r.Findings, fixed...)
	for id, f := range known.Past {
		percent, ok := s.percent(f)
		if !ok {
			continue
		}
		// Half is a clear change; anything less may be chance.
		if f.Trend = known.Track(id, s.now, percent); f.Trend != nil && 2*f.Trend.Now <= f.Trend.Before {
			r.Faded = append(r.Faded, f)
		}
	}

	if r.Areas == nil {
		for _, a := range area.All {
			r.Areas = append(r.Areas, AreaStatus{ID: a.ID})
		}
	}
	for i := range r.Areas {
		r.Areas[i].At = known.Areas[r.Areas[i].ID].At
	}
}

// fixed returns what cot fixed, newest first, with how often each was still
// seen afterwards. What was fixed before the period being looked at only
// counts if it still shows.
func (s *Study) fixed(m *memory.Memory, now []finding.Finding) []finding.Finding {
	var fixed []finding.Finding
	for _, done := range slices.Backward(m.FixedIn(s.Report.Project)) {
		f := done.Finding
		if finding.Find(fixed, f.ID) != nil {
			continue
		}
		if f.Fix != nil && f.Fix.Kind == finding.Setting {
			// A saved rule may be from before cot knew that it does harm.
			fix := change.Usable(*f.Fix)
			if change.Check(fix) != nil {
				continue
			}
			f.Fix = &fix
		}
		current := finding.Find(now, f.ID)
		if current == nil && f.Fixed.Before(s.now.AddDate(0, 0, -s.Report.Days)) {
			continue
		}
		if current != nil {
			if f.Fix.Same(current.Fix) {
				// It may have been told in other words when it was fixed.
				f.Title, f.Impact = current.Title, current.Impact
			}
			for _, e := range current.Evidence {
				if e.Time.After(f.Fixed) {
					f.SeenSince++
				}
			}
		}
		fixed = append(fixed, f)
	}
	return fixed
}

// outdated reports whether everything that shows a finding is from before the
// period being looked at.
func (s *Study) outdated(f finding.Finding) bool {
	since := s.now.AddDate(0, 0, -s.Report.Days)
	for _, e := range f.Evidence {
		if e.Time.IsZero() || !e.Time.Before(since) {
			return false
		}
	}
	return len(f.Evidence) > 0
}

// percent returns the share of sessions a finding shows in, if that can be
// counted the same way every time.
func (s *Study) percent(f finding.Finding) (int, bool) {
	sessions := f.Sessions
	if f.Measure != nil {
		tally, err := s.Library.Count(library.Query{Pattern: f.Measure.Pattern, In: library.Where(f.Measure.In)})
		if err != nil {
			return 0, false
		}
		sessions = tally.Sessions
	} else if f.Investigated && area.OfCheck(f.ID) == "" {
		return 0, false
	}
	if s.Report.Sessions == 0 {
		return 0, false
	}
	return 100 * sessions / s.Report.Sessions, true
}

func doubt(f finding.Finding) int {
	if f.Challenge != nil && f.Challenge.Doubt {
		return 1
	}
	return 0
}
