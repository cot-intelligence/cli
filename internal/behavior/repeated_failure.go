package behavior

import (
	"fmt"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// failuresInRow is how often the same call must fail before it is a loop. One
// retry is reasonable; a third identical attempt is not.
const failuresInRow = 3

var repeatedFailure = detector{
	id:      "repeated-failure",
	subject: finding.Agent,
	weight:  2,
	title:   "The agent repeats a step that keeps failing, without changing anything.",
	fix: &finding.Fix{
		Kind:  finding.Instruction,
		About: "The agent looks for the cause after two failures.",
		Text:  "When the same step fails twice, do not run it again unchanged. Find the cause first: read the whole error, check what you assumed, then change something. If you are still stuck, tell me what you know.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		wasted := 0
		causes := tally{}
		for _, s := range in.Sessions {
			failures := map[uint64]int{}
			index := map[uint64]int{} // where a loop's evidence is, to update its count
			for _, e := range s.Events {
				if e.Kind == session.Prompt {
					clear(failures)
				}
				if e.Kind != session.Tool {
					continue
				}
				if len(e.Call.Edited) > 0 {
					// Something changed, so trying again makes sense.
					clear(failures)
				}
				id := e.Call.Fingerprint
				switch e.Call.Outcome {
				case session.Succeeded:
					delete(failures, id)
				case session.Failed:
					failures[id]++
					n := failures[id]
					if n < failuresInRow {
						continue
					}
					wasted++
					causes[callName(e.Call)]++
					detail := fmt.Sprintf("failed %d times in a row: %s %s", n, e.Call.Tool, e.Call.Target)
					if n == failuresInRow {
						index[id] = len(found)
						found = append(found, evidence(s, e.Time, detail))
					} else {
						found[index[id]].Detail = detail
					}
				}
			}
		}
		return result{
			evidence: found,
			impact:   fmt.Sprintf("%s after the second failure, with nothing changed in between.", text.Count(wasted, "more attempt")),
			causes:   causes.breakdown("wasted attempt"),
		}
	},
}
