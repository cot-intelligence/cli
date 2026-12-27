package behavior

import (
	"fmt"
	"path"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

var overlongSession = detector{
	id:      "overlong-session",
	subject: finding.You,
	weight:  3,
	title:   "You keep going in one session until it no longer fits.",
	fix: &finding.Fix{
		Kind:  finding.Instruction,
		About: "The agent tells you when it is time for a new session.",
		Text:  "When I start a task that has nothing to do with the current one in a long conversation, say in one line that a new session would work better. Offer a short handover note that I can paste there.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		dropped := 0
		causes := tally{}
		for _, s := range in.Sessions {
			if s.Subagent {
				continue
			}
			for _, e := range s.Events {
				if e.Kind == session.Compaction {
					dropped += e.DroppedTokens
					causes[path.Base(s.Dir)]++
					found = append(found, evidence(s, e.Time,
						fmt.Sprintf("about %s tokens replaced by a summary", text.Thousands(e.DroppedTokens))))
				}
			}
		}
		return result{
			evidence: found,
			impact: fmt.Sprintf("The conversation was cut down to a summary %s, about %s tokens in all. Details can get lost.",
				times(len(found)), text.Thousands(dropped)),
			causes: causes.breakdown("time"),
		}
	},
}
