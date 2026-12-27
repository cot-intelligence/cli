package behavior

import (
	"fmt"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// longOutputChars is roughly 2,500 tokens, far beyond what most commands print.
const longOutputChars = 10_000

var longOutput = detector{
	id:      "long-output",
	subject: finding.Agent,
	weight:  1,
	title:   "The agent reads very long command output.",
	fix: &finding.Fix{
		Kind:  finding.Instruction,
		About: "The agent keeps long output out of the conversation.",
		Text:  "Keep command output short. Use quiet flags, or filter with grep, head or tail, and read only the part of a file you need. If all of a long output matters, write it to a file and search that.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		chars := 0
		causes := tally{}
		eachCall(in, func(s *session.Session, e session.Event) {
			if e.Call.Op != session.OpRun || e.Call.OutputChars < longOutputChars {
				return
			}
			chars += e.Call.OutputChars
			causes[callName(e.Call)] += e.Call.OutputChars / charsPerToken
			found = append(found, evidence(s, e.Time,
				fmt.Sprintf("about %s tokens: %s", text.Thousands(e.Call.OutputChars/charsPerToken), e.Call.Target)))
		})
		r := result{
			evidence: found,
			impact: fmt.Sprintf("About %s tokens from %s. It stays in the conversation and is processed again with each step.",
				text.Thousands(chars/charsPerToken), text.Count(len(found), "command")),
			causes: causes.breakdown("token"),
		}
		if len(r.causes.Shares) > 1 {
			top := r.causes.Shares[0]
			r.impact += fmt.Sprintf(" %s makes up %d%% of it.", top.Label, 100*top.Value/max(1, chars/charsPerToken))
		}
		return r
	},
}
