// Package behavior finds habits, of the person and of the agent, that can be
// counted from sessions without any AI.
package behavior

import (
	"cmp"
	"slices"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// minSessions is how many sessions a behavior must appear in to count as a
// habit. Security findings are reported from the first one.
const minSessions = 3

// Input is what detectors look at.
type Input struct {
	Sessions []*session.Session
	// Skills are the person's installed skills. Leave it empty when Sessions
	// covers only part of their work, since a skill may be used elsewhere.
	Skills []setup.Skill
}

// IDs lists what this package can find.
func IDs() []string {
	var ids []string
	for _, d := range detectors {
		ids = append(ids, d.id)
	}
	return ids
}

// Analyze returns the behaviors found, security first and then by how many
// sessions they appear in, weighted by how much each one matters.
func Analyze(in Input) []finding.Finding {
	findings := []finding.Finding{}
	rank := map[string]int{}
	conversation := map[string]string{}
	for _, s := range in.Sessions {
		conversation[s.ID] = s.Conversation()
	}
	for _, d := range detectors {
		r := d.detect(in)
		sessions := map[string]struct{}{}
		for _, e := range r.evidence {
			if e.SessionID != "" {
				sessions[conversation[e.SessionID]] = struct{}{}
			}
		}
		if len(r.evidence) == 0 || !d.security && !d.always && len(sessions) < minSessions {
			continue
		}
		rank[d.id] = d.weight * len(sessions)
		findings = append(findings, hideSecrets(finding.Finding{
			ID: d.id, Subject: d.subject, Security: d.security,
			Title: d.title, Impact: r.impact, Fix: cmp.Or(r.fix, d.fix).With(finding.Agents(r.evidence)),
			Sessions: len(sessions), Count: len(r.evidence), Counted: true, Causes: r.causes, Evidence: r.evidence,
		}))
	}
	slices.SortStableFunc(findings, func(a, b finding.Finding) int {
		if a.Security != b.Security {
			if a.Security {
				return -1
			}
			return 1
		}
		return cmp.Compare(rank[b.ID], rank[a.ID])
	})
	return findings
}

// maxQuote is enough to recognize what was quoted.
const maxQuote = 160

func hideSecrets(f finding.Finding) finding.Finding {
	for i := range f.Causes.Shares {
		f.Causes.Shares[i].Label = redact.Line(f.Causes.Shares[i].Label, maxQuote)
	}
	for i := range f.Evidence {
		f.Evidence[i].Detail = redact.Line(f.Evidence[i].Detail, maxQuote)
	}
	return f
}
