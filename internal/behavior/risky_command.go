package behavior

import (
	"path"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
)

var riskyCommand = detector{
	id:       "risky-command",
	subject:  finding.Agent,
	security: true,
	title:    "The agent runs commands that can destroy work.",
	detect: func(in Input) result {
		var found []finding.Evidence
		causes := tally{}
		eachCommand(in, func(s *session.Session, e session.Event, cmd *shell.Command) {
			if why := risk(cmd); why != "" {
				causes[why]++
				found = append(found, evidence(s, e.Time, why+": "+strings.Join(cmd.Args, " ")))
			}
		})
		return result{
			evidence: found,
			impact:   "These are hard or impossible to undo. Some may be ones you asked for.",
			causes:   causes.breakdown("time"),
			fix:      askBefore(causes),
		}
	},
}

// remoteScript is apart from riskyCommand because it needs another fix:
// permission rules look at each command on its own, not at a pipe.
var remoteScript = detector{
	id:       "remote-script",
	subject:  finding.Agent,
	security: true,
	title:    "The agent runs scripts straight from the internet.",
	fix: &finding.Fix{
		Kind: finding.Instruction, About: "The agent shows you a script before it runs it.",
		Text: "Never pipe a download into a shell. Save the script, tell me what it does, and run it only after I say yes.",
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		eachCommand(in, func(s *session.Session, e session.Event, cmd *shell.Command) {
			if runsDownload(cmd) {
				found = append(found, evidence(s, e.Time, strings.Join(cmd.Args, " ")+" | "+cmd.PipesTo.Program()))
			}
		})
		return result{
			evidence: found,
			impact:   "Nobody has read such a script before it runs. Some may be ones you asked for.",
		}
	},
}

// eachCommand visits every shell command that ran.
func eachCommand(in Input, visit func(*session.Session, session.Event, *shell.Command)) {
	eachCall(in, func(s *session.Session, e session.Event) {
		if e.Call.Op != session.OpRun || !e.Call.Ran() {
			return
		}
		for _, cmd := range shell.Parse(e.Call.Target) {
			visit(s, e, cmd)
		}
	})
}

// riskRules are the permission rules that catch each risk. They were tried with
// Claude Code 2.1.347. "\*" is a star that was typed. No rule can match
// "$HOME" or any other variable.
var riskRules = []struct {
	risk  string
	rules []string
}{
	{"deletes a whole directory tree", []string{
		`Bash(rm -* /)`, `Bash(rm -* /\*)`, `Bash(rm -* ~)`, `Bash(rm -* ~/)`, `Bash(rm -* ~/\*)`, `Bash(rm -* .)`,
		`Bash(rm -* ./)`, `Bash(rm -* ./\*)`, `Bash(rm -* ..)`, `Bash(rm -* ../)`, `Bash(rm -* \*)`,
	}},
	{"overwrites remote history", []string{"Bash(git *push* --force)", "Bash(git *push* --force *)", "Bash(git *push* -f*)", "Bash(git *push* +*)"}},
	{"discards uncommitted changes", []string{"Bash(git *reset*--hard*)", "Bash(git *checkout* .)", "Bash(git *restore .)", "Bash(git *restore --source* .)"}},
	{"deletes untracked files", []string{"Bash(git *clean -*f*)"}},
	{"lets every user change these files", []string{"Bash(chmod -* 777 *)", "Bash(chmod 777 -*)"}},
	{"overwrites a disk", []string{"Bash(dd *of=/dev/disk*)", "Bash(dd *of=/dev/rdisk*)", "Bash(dd *of=/dev/sd*)", "Bash(dd *of=/dev/nvme*)"}},
}

// askBefore makes the agent ask before it does what was seen.
func askBefore(seen tally) *finding.Fix {
	fix := &finding.Fix{Kind: finding.Setting, About: "The agent has to ask you before it does this again."}
	for _, r := range riskRules {
		if seen[r.risk] > 0 {
			fix.Ask = append(fix.Ask, r.rules...)
		}
	}
	return fix
}

// wideTargets are paths whose deletion takes far more than one build folder.
var wideTargets = []string{"/", "/*", "~", "~/", "~/*", "$HOME", "$HOME/", "$HOME/*", "${HOME}", ".", "./", "./*", "..", "../", "*"}

func risk(c *shell.Command) string {
	switch c.Program() {
	case "rm":
		recursive := c.Has("recursive", "r") || c.Has("", "R")
		if recursive && slices.ContainsFunc(c.Operands(), func(p string) bool { return slices.Contains(wideTargets, p) }) {
			return "deletes a whole directory tree"
		}
	case "git":
		return gitRisk(c)
	case "chmod":
		if c.Has("recursive", "R") && slices.Contains(c.Operands(), "777") {
			return "lets every user change these files"
		}
	case "dd":
		if slices.ContainsFunc(c.Operands(), func(a string) bool { return strings.HasPrefix(a, "of=/dev/") && a != "of=/dev/null" }) {
			return "overwrites a disk"
		}
	}
	return ""
}

func gitRisk(c *shell.Command) string {
	sub := gitSubcommand(c)
	if sub == nil {
		return ""
	}
	operands := sub.Operands()
	switch path.Base(sub.Args[0]) {
	case "push":
		if sub.Has("force", "f") || slices.ContainsFunc(operands, func(a string) bool { return strings.HasPrefix(a, "+") }) {
			return "overwrites remote history"
		}
	case "reset":
		if sub.Has("hard", "") {
			return "discards uncommitted changes"
		}
	case "clean":
		if sub.Has("force", "f") && !sub.Has("dry-run", "n") {
			return "deletes untracked files"
		}
	case "checkout", "restore":
		if slices.Contains(operands, ".") && !sub.Has("staged", "S") {
			return "discards uncommitted changes"
		}
	}
	return ""
}

// gitSubcommand drops git's own options, such as -C <dir>, so the result
// starts with the subcommand.
func gitSubcommand(c *shell.Command) *shell.Command {
	for i := 1; i < len(c.Args); i++ {
		switch arg := c.Args[i]; {
		case arg == "-C" || arg == "-c":
			i++
		case !strings.HasPrefix(arg, "-"):
			return &shell.Command{Args: c.Args[i:]}
		}
	}
	return nil
}

func runsDownload(c *shell.Command) bool {
	return slices.Contains([]string{"curl", "wget"}, c.Program()) && c.PipesTo != nil &&
		shell.IsShell(c.PipesTo.Program()) && !slices.ContainsFunc(c.Operands(), isLocalURL)
}

func isLocalURL(arg string) bool {
	return strings.Contains(arg, "://localhost") || strings.Contains(arg, "://127.0.0.1") || strings.Contains(arg, "://[::1]")
}
