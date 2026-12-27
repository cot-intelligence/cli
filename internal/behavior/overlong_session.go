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
	fix:     guarded("long-session"),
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
