package investigate

import (
	"context"
	"slices"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/finding"
)

// maxRejected is how many of the findings that did not hold up are remembered
// for an area, so that they are not found again.
const maxRejected = 12

// Again has the open findings of an area challenged once more. That is all it
// takes to settle them, so nothing new is looked for.
func Again(ctx context.Context, runner Runner, a area.Area, in Input) (Result, float64, error) {
	in.Before.Findings = in.known(a)
	var subjects []finding.Finding
	for _, id := range in.Before.Open() {
		if slices.Contains(in.Done, id) {
			continue
		}
		if f := finding.Find(in.Before.Findings, id); f != nil {
			subjects = append(subjects, *f)
		} else if lead := finding.Find(in.Local, id); lead != nil {
			subjects = append(subjects, *lead)
		}
	}
	now, cost, err := challenge(ctx, runner, a, in, Result{}, subjects, false)
	if err != nil {
		return Result{}, cost, err
	}
	return settle(in, now), cost, nil
}

// Open returns the IDs of findings on which opinions are needed: those that
// held up once, and those with a first opinion against them.
func (r Result) Open() []string {
	var ids []string
	for _, f := range r.Findings {
		if c := f.Challenge; c != nil && !c.Doubt && (!c.Established() || c.Failed > 0) {
			ids = append(ids, f.ID)
		}
	}
	for _, a := range area.All {
		for _, id := range a.Checks {
			// What was counted is certain, so it is shown after one opinion. Only
			// if that was against it does it take two more to bring it back.
			if c, ok := r.Leads[id]; ok && !c.Doubt && (c.Failed > 0 || r.rejected(id)) && !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

func (r Result) rejected(id string) bool {
	return slices.ContainsFunc(r.Rejected, func(x Rejection) bool { return x.ID == id })
}

// known returns the earlier findings that can still be so.
func (in Input) known(a area.Area) []finding.Finding {
	var known []finding.Finding
	for _, f := range in.Before.Findings {
		if lead := finding.Find(in.Local, f.ID); lead != nil {
			f = asLead(f, *lead)
		} else if area.OfCheck(f.ID) != "" {
			continue // it is not counted anymore
		}
		f.Area = a.ID
		known = append(known, f)
	}
	return known
}

// settle puts new opinions together with the earlier ones. Agents judge
// differently from run to run, so it takes two in a row to show a finding and
// two in a row to take it away. What got no opinion this time stays as it was.
func settle(in Input, now Result) Result {
	before := in.Before
	r := Result{Findings: []finding.Finding{}, Leads: map[string]finding.Challenge{}}
	settled := map[string]bool{}

	// keep has a finding survive its first opinion against it.
	keep := func(id string) bool {
		c, isLead := before.Leads[id]
		f := finding.Find(before.Findings, id)
		if !isLead {
			if f == nil || !f.Challenge.Established() {
				return false
			}
			c = *f.Challenge
		}
		if c.Doubt || c.Failed > 0 || before.rejected(id) {
			return false
		}
		c.Failed = 1
		if isLead {
			r.Leads[id] = c
		}
		if f != nil {
			told := *f
			told.Challenge = &c
			r.Findings = append(r.Findings, told)
		}
		return true
	}

	for id, c := range now.Leads {
		settled[id] = true
		was, known := before.Leads[id]
		hidden := before.rejected(id)
		switch {
		case !c.Doubt:
			c.Passed = 1
			if known && !was.Doubt {
				c.Passed = min(enough, was.Passes()+1)
			}
			r.Leads[id] = c
		case hidden && c.Reason == unconfirmed || keep(id):
		default:
			r.Leads[id] = c
		}
		if lead := finding.Find(in.Local, id); hidden && lead != nil && !lead.Security && (c.Doubt || c.Passed < enough) {
			i := slices.IndexFunc(before.Rejected, func(x Rejection) bool { return x.ID == id })
			r.Rejected = append(r.Rejected, before.Rejected[i])
		}
	}
	for _, f := range now.Findings {
		settled[f.ID] = true
		if c, isLead := r.Leads[f.ID]; isLead {
			f.Challenge = &c
		} else if was := finding.Find(before.Findings, f.ID); !f.Challenge.Doubt {
			c := *f.Challenge
			c.Passed = 1
			if was != nil && was.Challenge != nil && !was.Challenge.Doubt {
				c.Passed = min(enough, was.Challenge.Passes()+1)
			}
			f.Challenge = &c
		} else if keep(f.ID) {
			continue
		}
		r.Findings = append(r.Findings, f)
	}
	for _, x := range now.Rejected {
		settled[x.ID] = true
		if !keep(x.ID) {
			r.Rejected = append(r.Rejected, x)
		}
	}

	for _, f := range before.Findings {
		if !settled[f.ID] {
			r.Findings = append(r.Findings, f)
		}
	}
	for id, c := range before.Leads {
		if !settled[id] {
			r.Leads[id] = c
		}
	}
	for _, x := range before.Rejected {
		if !settled[x.ID] && len(r.Rejected) < maxRejected {
			r.Rejected = append(r.Rejected, x)
		}
	}
	return r
}

const enough = finding.EnoughOpinions
