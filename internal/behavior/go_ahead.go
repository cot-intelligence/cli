package behavior

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// goAheadsInSession is how many go-aheads make a session worth mentioning. An
// agent should ask now and then.
const goAheadsInSession = 3

var goAhead = detector{
	id:      "go-aheads",
	subject: finding.You,
	weight:  2,
	title:   "You keep telling the agent to go on.",
	fix: &finding.Fix{
		Kind:  finding.Instruction,
		About: "The agent finishes routine steps without asking you to go on.",
		Text:  "When a task has several steps, do all of them without stopping to ask whether to continue. Stop only when a step cannot be undone, is visible to others, or needs a decision that is mine.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		causes := tally{}
		total := 0
		for _, s := range in.Sessions {
			var last session.Event
			count := 0
			for _, e := range s.Events {
				if e.Kind == session.Prompt && isGoAhead(requestWords(e.Text)) {
					count++
					last = e
				}
			}
			if count < goAheadsInSession {
				continue
			}
			total += count
			causes[path.Base(s.Dir)] += count
			found = append(found, evidence(s, last.Time, fmt.Sprintf("%s, the last one: %s", text.Count(count, "go-ahead"), last.Text)))
		}
		return result{
			evidence: found,
			impact:   fmt.Sprintf("%s that only said to carry on. Each one is a wait for you.", text.Count(total, "message")),
			causes:   causes.breakdown("message"),
		}
	},
}

var (
	goAheadWords = strings.Fields(`yes yep yeah y ok okay sure continue proceed next go`)
	// goAheadRest may follow without turning a go-ahead into a request.
	goAheadRest = strings.Fields(`yes ok okay sure please continue proceed go ahead on with it that this do the next step now keep going and all`)
)

// isGoAhead reports whether a message only says to carry on.
func isGoAhead(words []string) bool {
	if len(words) == 0 || len(words) > 6 {
		return false
	}
	switch strings.Join(words, " ") {
	case "do it", "keep going", "carry on", "please continue":
		return true
	}
	if !slices.Contains(goAheadWords, words[0]) {
		return false
	}
	for _, w := range words[1:] {
		if !slices.Contains(goAheadRest, w) {
			return false
		}
	}
	return true
}
