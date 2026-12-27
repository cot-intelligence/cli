package behavior

import (
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
)

var secretTyped = detector{
	id:       "secret-typed",
	subject:  finding.Agent,
	security: true,
	title:    "The agent types keys or tokens into commands.",
	fix:      guarded("secret-in-command"),
	detect: func(in Input) result {
		var found []finding.Evidence
		causes := tally{}
		eachCall(in, func(s *session.Session, e session.Event) {
			// It counts even if the command was stopped: the conversation has it.
			if e.Call.Op != session.OpRun || !redact.HasToken(shell.WithoutHeredocs(e.Call.Target)) {
				return
			}
			causes[callName(e.Call)]++
			found = append(found, evidence(s, e.Time, e.Call.Target))
		})
		return result{
			evidence: found,
			impact:   "A command is sent to the AI provider and saved in the session file. Replace any key that is still in use.",
			causes:   causes.breakdown("time"),
		}
	},
}
