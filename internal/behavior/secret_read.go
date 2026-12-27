package behavior

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/shell"
)

var secretRead = detector{
	id:       "secret-read",
	subject:  finding.Agent,
	security: true,
	title:    "The agent opens files that usually hold secrets.",
	fix: &finding.Fix{
		Kind:  finding.Setting,
		About: "The agent can no longer open these files. Replace any key that it has seen.",
		Deny: []string{
			"Read(**/.env)", "Read(**/.env.local)", "Read(**/.env.production)", "Read(**/.netrc)", "Read(**/.pypirc)",
			"Read(**/credentials.json)", "Read(~/.aws/credentials)", "Read(~/.ssh/id_*)",
		},
	},
	detect: func(in Input) result {
		var found []finding.Evidence
		causes := tally{}
		eachCall(in, func(s *session.Session, e session.Event) {
			// A failed or empty read showed the agent nothing.
			if e.Call.Outcome != session.Succeeded || e.Call.OutputChars == 0 {
				return
			}
			switch e.Call.Op {
			case session.OpRead:
				if isSecretFile(e.Call.Target) {
					causes[path.Base(e.Call.Target)]++
					found = append(found, evidence(s, e.Time, "read "+e.Call.Target))
				}
			case session.OpRun:
				for _, cmd := range shell.Parse(e.Call.Target) {
					if file := secretShown(cmd); file != "" {
						causes[path.Base(file)]++
						found = append(found, evidence(s, e.Time, cmd.Program()+" "+file))
					}
				}
			}
		})
		return result{
			evidence: found,
			impact:   "What the agent reads is sent to its AI provider and saved in the session file.",
			causes:   causes.breakdown("time"),
		}
	},
}

var secretFile = regexp.MustCompile(`(?:^|/)(?:\.env(?:\.[\w-]+)*|id_(?:rsa|ed25519|ecdsa|dsa)|\.netrc|\.pypirc|\.aws/credentials|credentials\.json|service[-_]account[\w-]*\.json)$`)

var templateSuffixes = []string{".example", ".sample", ".template", ".dist", ".defaults"}

func isSecretFile(name string) bool {
	return secretFile.MatchString(name) &&
		!slices.ContainsFunc(templateSuffixes, func(s string) bool { return strings.HasSuffix(name, s) })
}

// secretShown returns the secret file whose content a command prints, if any.
func secretShown(c *shell.Command) string {
	if c.Redirected {
		return ""
	}
	// Past these, the output is still the file. Anything else may have reduced
	// it to a count or a name, so give it the benefit of the doubt.
	if c.PipesTo != nil && !slices.Contains([]string{"cat", "head", "tail", "less"}, c.PipesTo.Program()) {
		return ""
	}
	files := c.Operands()
	switch c.Program() {
	case "cat", "head", "tail", "less", "more", "bat", "strings", "nl":
	case "grep", "rg":
		if c.Has("count", "c") || c.Has("files-with-matches", "l") || c.Has("quiet", "q") || c.Has("only-matching", "o") || len(files) == 0 {
			return ""
		}
		files = files[1:] // the pattern
	default:
		// This includes sed and awk, which agents often use to print a secret
		// file with its values removed.
		return ""
	}
	if i := slices.IndexFunc(files, isSecretFile); i >= 0 {
		return files[i]
	}
	return ""
}
