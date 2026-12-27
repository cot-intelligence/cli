package investigate

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/redact"
)

// Verdict is how the lead agent puts the findings of all areas together.
type Verdict struct {
	Ranked []Ranked `json:"ranked"`
	// Dropped are findings that turned out weak next to the others.
	Dropped []Rejection `json:"dropped"`
}

// Ranked is a finding, most useful first, with others that say the same.
type Ranked struct {
	ID     string   `json:"id"`
	SameAs []string `json:"same_as"`
}

// Judge has an agent compare the findings of all areas. It can only order,
// join and drop them, so it cannot add anything that was not checked.
func Judge(ctx context.Context, runner Runner, findings []finding.Finding) (Verdict, float64, error) {
	var b strings.Builder
	b.WriteString("Several agents each studied one area. Put their findings together for the person, who will act on only one or two.\n\n")
	for _, f := range findings {
		fmt.Fprintf(&b, "- id: %s\n  area: %s, about: %s, sessions: %d\n  %s %s\n", f.ID, area.Name(f.Area), f.Subject, f.Sessions, f.Title, f.Impact)
		if f.Fix != nil {
			fmt.Fprintf(&b, "  fix (%s): %s %s\n", f.Fix.Kind, f.Fix.About, redact.Line(strings.Join(f.Fix.Lines(), " "), 300))
		}
	}
	b.WriteString(`
- ranked: every finding worth telling, most useful first. Useful means that it happens often, costs the person something real, and has a fix that ends it. If several findings describe the same behavior, or their fixes overlap or contradict each other, rank the best one and list the others in its same_as. Never drop a finding because another one covers it: that is what same_as is for.
- dropped: findings that are trivial, contradict the material or would not help, with the reason. Check a doubtful one with the tools first.
Use only the IDs above, each once.`)

	ids := object{"type": "string", "enum": idsOf(findings)}
	reply, err := runner.Run(ctx, Task{System: system, Prompt: b.String(), Schema: mustJSON(object{
		"type": "object", "required": []string{"ranked", "dropped"}, "additionalProperties": false,
		"properties": object{
			"ranked": object{"type": "array", "items": object{
				"type": "object", "required": []string{"id", "same_as"}, "additionalProperties": false,
				"properties": object{"id": ids, "same_as": object{"type": "array", "items": ids}},
			}},
			"dropped": object{"type": "array", "items": object{
				"type": "object", "required": []string{"id", "reason"}, "additionalProperties": false,
				"properties": object{"id": ids, "reason": object{"type": "string"}},
			}},
		},
	})})
	if err != nil {
		return Verdict{}, reply.CostUSD, err
	}
	var v Verdict
	if err := json.Unmarshal(reply.Output, &v); err != nil {
		return Verdict{}, reply.CostUSD, fmt.Errorf("the agent's answer could not be read: %w", err)
	}
	for i := range v.Dropped {
		v.Dropped[i].Reason = redact.Line(v.Dropped[i].Reason, maxSentence)
	}
	return v, reply.CostUSD, nil
}

func idsOf(findings []finding.Finding) []string {
	ids := make([]string, 0, len(findings))
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	return ids
}

// Combine joins local findings with those of the areas, whose results are
// keyed by area ID. An investigated finding replaces the lead it came from.
func Combine(local []finding.Finding, results map[string]Result) (findings []finding.Finding, setAside []Rejection) {
	rejected := map[string]bool{}
	doubts := map[string]finding.Challenge{}
	for _, a := range area.All {
		r := results[a.ID]
		for _, f := range r.Findings {
			if hasID(findings, f.ID) {
				f.ID += "-" + a.ID
			}
			f.Impact = withoutNumbers(f.Impact)
			// A saved quote may be from before cot knew this kind of secret.
			f.Evidence = slices.Clone(f.Evidence)
			for i := range f.Evidence {
				f.Evidence[i].Detail = redact.Text(f.Evidence[i].Detail)
			}
			if lead := finding.Find(local, f.ID); lead != nil {
				// The numbers may be newer than the investigation.
				f = asLead(f, *lead)
			}
			findings = append(findings, f)
		}
		for _, x := range r.Rejected {
			if finding.Find(local, x.ID) == nil && !hasID(r.Findings, x.ID) {
				if area.OfCheck(x.ID) == "" {
					setAside = append(setAside, x)
				}
				continue
			}
			// A lead without sessions is a plain fact about the setup, so there is
			// nothing in the sessions that could speak against it.
			if lead := finding.Find(local, x.ID); lead != nil && !lead.Security && lead.Sessions > 0 {
				rejected[x.ID] = true
				setAside = append(setAside, x)
			} else {
				doubts[x.ID] = finding.Challenge{Reason: x.Reason, Doubt: true}
			}
		}
	}
	for _, f := range local {
		if !hasID(findings, f.ID) && !rejected[f.ID] {
			if r, investigated := results[f.Area]; investigated {
				// Nothing is shown as if it had passed when it was not ruled on.
				c := finding.Challenge{Reason: unconfirmed, Doubt: true}
				if said, ok := r.Leads[f.ID]; ok {
					c = said
				} else if said, ok := doubts[f.ID]; ok {
					c = said
				}
				f.Challenge = &c
			}
			findings = append(findings, f)
		}
	}
	return findings, setAside
}

// Apply orders findings by a verdict. Security findings come first, and stay
// unless the fix of another security finding covers theirs.
// What a local check counted is only left out when another finding says the same.
// Findings the verdict does not mention follow at the end, so none is lost
// without a reason.
func (v Verdict) Apply(findings []finding.Finding) (ranked []finding.Finding, setAside []Rejection) {
	place := map[string]int{}
	gone := map[string]bool{}
	security := func(id string) bool {
		f := finding.Find(findings, id)
		return f != nil && f.Security
	}
	// A danger may only go if what stays also takes care of it.
	covered := func(id, by string) bool {
		f, kept := finding.Find(findings, id), finding.Find(findings, by)
		return f == nil || !f.Security || kept != nil && kept.Security && kept.Fix.Covers(f.Fix)
	}
	for i, r := range v.Ranked {
		if _, seen := place[r.ID]; !seen {
			place[r.ID] = i
		}
	}
	for _, r := range v.Ranked {
		for _, same := range r.SameAs {
			if _, own := place[same]; !own && covered(same, r.ID) && hasID(findings, r.ID) {
				gone[same] = true
			}
		}
	}
	for _, d := range v.Dropped {
		if _, own := place[d.ID]; !own && !security(d.ID) && area.OfCheck(d.ID) == "" && !gone[d.ID] && hasID(findings, d.ID) {
			gone[d.ID] = true
			d.Title = finding.Find(findings, d.ID).Title
			setAside = append(setAside, d)
		}
	}
	for _, f := range findings {
		if !gone[f.ID] {
			ranked = append(ranked, f)
		}
	}
	order := func(f finding.Finding) int {
		at, ok := place[f.ID]
		switch {
		case f.Security:
			return -1
		case ok:
			return at
		}
		return len(v.Ranked)
	}
	slices.SortStableFunc(ranked, func(a, b finding.Finding) int { return order(a) - order(b) })
	return ranked, setAside
}
