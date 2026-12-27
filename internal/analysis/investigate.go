package analysis

import (
	"context"
	"errors"
	"maps"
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

// Pace says how an investigation may use a plan.
type Pace struct {
	// AtOnce is how many areas are investigated at the same time. If a plan
	// runs out, what was going on is lost, so a small one needs a low number.
	AtOnce int
	// AgentUSD is what one agent may cost, and RunUSD all of them together.
	AgentUSD, RunUSD float64
}

// Look is an area to study in this run.
type Look struct {
	area.Area
	// Again is set if it only takes a second opinion on what was found before.
	Again bool
}

// Due returns the areas to study: those never studied or with much that is new,
// and those with findings that need another opinion.
func (s *Study) Due(m *memory.Memory, known *memory.Scope, fresh bool) []Look {
	var due []Look
	done := s.done(m)
	for _, a := range area.All {
		last := known.Areas[a.ID]
		if fresh || !last.Usable() || s.messagesSince(last.At) >= enoughNew {
			due = append(due, Look{Area: a})
		} else if slices.ContainsFunc(s.current(last.Result).Open(), func(id string) bool { return !slices.Contains(done, id) }) {
			due = append(due, Look{Area: a, Again: true})
		}
	}
	return due
}

// done returns the IDs of findings that the person has dealt with.
func (s *Study) done(m *memory.Memory) []string {
	done := slices.Collect(maps.Keys(m.Dismissed))
	for _, f := range m.FixedIn(s.Report.Project) {
		done = append(done, f.Finding.ID)
	}
	return done
}

// current leaves out what is only about sessions from before the period, and
// checks that do not count anything anymore.
func (s *Study) current(r investigate.Result) investigate.Result {
	r.Findings = slices.DeleteFunc(slices.Clone(r.Findings), s.outdated)
	leads := map[string]finding.Challenge{}
	for id, c := range r.Leads {
		if finding.Find(s.Report.Findings, id) != nil {
			leads[id] = c
		}
	}
	r.Leads = leads
	return r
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
// A limit does stop them. What was finished until then counts, and Due returns
// the rest the next time.
func (s *Study) Investigate(ctx context.Context, runner investigate.Runner, m *memory.Memory, known *memory.Scope, areas []Look, pace Pace, watch Watch) error {
	local := s.Report.Findings
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		slots    = make(chan struct{}, pace.AtOnce)
		failures = map[string]error{}
		meter    = &investigate.Meter{Runner: runner, LimitUSD: pace.RunUSD}
	)
	defer func() {
		used := meter.Used()
		s.Report.CostUSD, s.Report.Tokens = used.CostUSD, used.Tokens
	}()
	// Read what is known before the first agent can change it.
	before := results(known)
	var fixed []finding.Finding
	for _, f := range m.FixedIn(s.Report.Project) {
		fixed = append(fixed, f.Finding)
	}
	for _, a := range areas {
		in := investigate.Input{Library: s.Library, Local: local, Before: s.current(before[a.ID]), Done: s.done(m), Fixed: fixed, Projects: s.projects, Doing: func(what string) { watch.Doing(a.Area, what) }}
		slots <- struct{}{} // here, so that they start in order
		wg.Go(func() {
			defer func() { <-slots }()
			if err := meter.Reserve(pace.AgentUSD); err != nil {
				mu.Lock()
				defer mu.Unlock()
				failures[a.ID] = err
				watch.Done(a.Area, investigate.Result{}, err)
				return
			}
			mu.Lock()
			look, at := investigate.Area, s.now
			if a.Again {
				// What is new since then still has to be looked at.
				look, at = investigate.Again, known.Areas[a.ID].At
			}
			first := !known.Areas[a.ID].Usable()
			mu.Unlock()
			result, err := look(ctx, meter, a.Area, in)
			if err == nil && first && len(result.Open()) > 0 {
				// The person is new here, so do not make them come back for the
				// second opinion. If it fails, it can still wait.
				in.Before = result
				if settled, err := investigate.Again(ctx, meter, a.Area, in); err == nil {
					result = settled
				}
			}

			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures[a.ID] = err
			} else {
				known.Replace(a.ID, at, result)
			}
			if ctx.Err() == nil {
				watch.Done(a.Area, result, err)
			}
		})
	}
	wg.Wait()
	for _, a := range area.All {
		status := AreaStatus{ID: a.ID}
		if err := failures[a.ID]; Stopped(err) {
			status.Left = true
			s.Report.Stopped = err.Error()
		} else if err != nil {
			status.Error = err.Error()
		}
		s.Report.Areas = append(s.Report.Areas, status)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(failures) == len(areas) {
		return nil
	}

	findings := investigate.Combine(local, results(known)).Findings
	if len(findings) < 2 {
		return nil
	}
	verdict, err := investigate.Judge(ctx, meter, findings)
	if err != nil {
		// Without a verdict the findings are still good, only less well ordered.
		return ctx.Err()
	}
	known.Verdict = verdict
	return nil
}

// Stopped reports whether an area is only missing because of a limit.
func Stopped(err error) bool {
	return errors.Is(err, investigate.ErrPlanLimit) || errors.Is(err, investigate.ErrRunLimit)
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
	all := investigate.Combine(r.Findings, results(known))
	findings := all.Findings
	ranked := known.Verdict.Apply(findings)
	r.SetAside = all.SetAside
	done := s.done(m)
	r.Waiting = slices.DeleteFunc(all.Waiting, func(x investigate.Rejection) bool { return slices.Contains(done, x.ID) })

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
		if missing := s.unfixed(m, f); f.Fix != nil && len(missing) > 0 {
			f.Fix = f.Fix.For(missing)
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
		if of := s.Report.Agent; of != "" && f.Fix != nil && len(f.Fix.Agents) > 0 && !slices.Contains(f.Fix.Agents, of) {
			continue // fixed for an agent that is not looked at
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
		if current != nil && current.Fix != nil && len(s.unfixed(m, *current)) > 0 {
			continue // another agent does it too, and has no fix yet
		}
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

// unfixed returns the agents that a finding still needs a fix for, if cot fixed
// it for only some of them. It returns nothing if there is no fix at all.
func (s *Study) unfixed(m *memory.Memory, f finding.Finding) []string {
	if f.Fix == nil {
		return nil
	}
	missing, some := f.Fix.Agents, false
	for _, done := range m.FixedIn(s.Report.Project) {
		if done.Finding.ID == f.ID && done.Finding.Fix != nil {
			missing, some = done.Finding.Fix.Missing(missing), true
		}
	}
	if !some {
		return nil
	}
	return missing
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
