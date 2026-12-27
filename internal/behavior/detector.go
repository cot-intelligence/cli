package behavior

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/guard"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
	"github.com/cot-intelligence/cli/internal/text"
)

type detector struct {
	id       string
	subject  finding.Subject
	security bool
	// always skips the minSessions rule, for facts that are not about sessions.
	always bool
	// weight is how much one affected session matters next to other behaviors:
	// 3 when work can be lost or wrong, 2 when time is wasted, 1 when it only
	// costs tokens or typing.
	weight int
	title  string
	// fix is what cot offers unless the result has something more specific.
	fix    *finding.Fix
	detect func(Input) result
}

// result is what a detector saw. The rest is worked out from the same data.
type result struct {
	evidence []finding.Evidence
	impact   string
	causes   finding.Breakdown
	fix      *finding.Fix
}

var detectors = []detector{
	secretRead, secretTyped, riskyCommand, remoteScript,
	repeatedFailure, uncheckedEdits, longOutput,
	goAhead, repeatedRequest, overlongSession, unusedSkills,
}

func evidence(s *session.Session, at time.Time, detail string) finding.Evidence {
	return finding.Evidence{SessionID: s.ID, Path: s.Path, Dir: s.Dir, Agent: s.Agent, Time: at, Detail: detail}
}

func eachCall(in Input, visit func(*session.Session, session.Event)) {
	for _, s := range in.Sessions {
		for _, e := range s.Events {
			if e.Kind == session.Tool {
				visit(s, e)
			}
		}
	}
}

func guarded(name string) *finding.Fix {
	return &finding.Fix{Kind: finding.Guard, Name: name, About: guard.Find(name).About}
}

// tally adds up what a finding is made of.
type tally map[string]int

func (t tally) breakdown(unit string) finding.Breakdown {
	b := finding.Breakdown{Unit: unit}
	for label, value := range t {
		b.Shares = append(b.Shares, finding.Share{Label: label, Value: value})
	}
	slices.SortFunc(b.Shares, func(x, y finding.Share) int {
		return cmp.Or(cmp.Compare(y.Value, x.Value), cmp.Compare(x.Label, y.Label))
	})
	return b
}

// callName names a call by what someone would recognize: the program that
// does the work in a shell command, or the tool.
func callName(c *session.Call) string {
	if c.Op != session.OpRun {
		return c.Tool
	}
	for _, cmd := range shell.Parse(c.Target) {
		if !slices.Contains([]string{"cd", "set", "export", "echo", "printf", "sleep", "source", ".", "for", "mkdir", "pwd", "true"}, cmd.Program()) {
			return cmd.Program()
		}
	}
	return "other commands"
}

// charsPerToken is a common rule of thumb. Every figure based on it is shown
// as approximate.
const charsPerToken = 4

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return text.Count(n, "time")
}

func listFiles(files []string) string {
	const shown = 3
	var names []string
	for _, f := range files[:min(shown, len(files))] {
		names = append(names, path.Base(f))
	}
	list := strings.Join(names, ", ")
	if more := len(files) - shown; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}
