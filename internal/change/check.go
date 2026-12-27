package change

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/guard"
	"github.com/cot-intelligence/cli/internal/redact"
)

const (
	// maxInstruction keeps an instruction short enough to be read before it is
	// accepted, and to be followed by the agent.
	maxInstruction = 600
	maxDocument    = 3000
	// maxRules leaves room for every built-in rule at once.
	maxRules = 30
)

var (
	validName = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	validRule = regexp.MustCompile(`^(?:Bash|Read|Edit|Write|WebFetch)\(([^()\n]{1,200})\)$`)
	letters   = regexp.MustCompile(`[A-Za-z]`)
)

// Check returns why a fix cannot be made, or nil. Fixes are written by an agent
// that has read all kinds of text, so nothing in one is trusted.
func Check(fix finding.Fix) error {
	if fix.About == "" {
		return errors.New("it does not say what it changes")
	}
	switch fix.Kind {
	case finding.Instruction:
		return checkText(fix.Text, maxInstruction)
	case finding.Command, finding.Skill:
		if !validName.MatchString(fix.Name) || len(fix.Name) > 40 {
			return fmt.Errorf("%q is not a valid name", fix.Name)
		}
		// This would run a command as soon as the text is loaded.
		if strings.Contains(fix.Text, "!`") || strings.Contains(fix.Text, "```!") {
			return errors.New("it runs a command by itself")
		}
		return checkText(fix.Text, maxDocument)
	case finding.Setting:
		return checkRules(append(append([]string{}, fix.Deny...), fix.Ask...))
	case finding.Guard:
		if guard.Find(fix.Name) == nil {
			return fmt.Errorf("cot has no guard called %q", fix.Name)
		}
		return nil
	case finding.CleanUp:
		if len(fix.Hide) == 0 {
			return errors.New("it names no skills")
		}
		return nil
	}
	return fmt.Errorf("cot cannot make a change of kind %q", fix.Kind)
}

func checkText(text string, limit int) error {
	switch {
	case strings.TrimSpace(text) == "":
		return errors.New("it is empty")
	case len(text) > limit:
		return errors.New("it is too long")
	case strings.Contains(text, "[hidden]") || text != redact.Text(text):
		return errors.New("it holds something that looks like a secret")
	case strings.Contains(text, "<!--") || strings.Contains(text, "-->"):
		return errors.New("it holds a comment, which can hide text")
	}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "---" || strings.HasPrefix(line, "@") {
			return errors.New("it holds a header or an import")
		}
	}
	return nil
}

var (
	gitRule = regexp.MustCompile(`^Bash\(git ([a-z])`)
	// readRule is about programs that only show files. Claude Code applies the
	// rules for Read to them, while a rule such as "Bash(grep*.env*)" would also
	// stop a search for "process.env".
	readRule = regexp.MustCompile(`^Bash\((?:cat|head|tail|less|more|bat|grep|rg|awk|sed|find|ls|echo)\b`)
	// countRule is about "-n", which skips the hooks of a commit but is a count
	// nearly everywhere else, as in "git log commit-fix -n 5".
	countRule = regexp.MustCompile(`^Bash\(git .*[* ]-n\b`)
	// gluedFlag is a short flag that would also match the end of a word, as
	// "*-f*" does in "half-finished".
	gluedFlag = regexp.MustCompile(`^(Bash\(git .*)\*-([A-Za-z](?:[ *]|\)$))`)
	// flagThenMore needs something after the flag, so on its own it misses a
	// flag at the end, as in "git push -f".
	flagThenMore = regexp.MustCompile(`^(Bash\(git .* --?[A-Za-z][A-Za-z-]*) \*\)$`)
)

// usableRules leaves out rules that do harm, and widens those for git, which
// would otherwise miss "git -C dir push --force".
func usableRules(rules []string) []string {
	var usable []string
	for _, rule := range rules {
		if readRule.MatchString(rule) || countRule.MatchString(rule) {
			continue
		}
		rule = gluedFlag.ReplaceAllString(rule, "$1* -$2")
		rule = gitRule.ReplaceAllString(rule, "Bash(git *$1")
		both := []string{rule}
		if m := flagThenMore.FindStringSubmatch(rule); m != nil {
			both = []string{m[1] + ")", rule}
		}
		for _, r := range both {
			if !slices.Contains(usable, r) {
				usable = append(usable, r)
			}
		}
	}
	return usable
}

func checkRules(rules []string) error {
	if len(rules) == 0 || len(rules) > maxRules {
		return fmt.Errorf("it needs between 1 and %d rules", maxRules)
	}
	for _, rule := range rules {
		m := validRule.FindStringSubmatch(rule)
		if m == nil || strings.Contains(rule, "[hidden]") {
			return fmt.Errorf("%q is not a valid rule", rule)
		}
		// "Bash(git *)" and "Bash(rm -*)" would stop nearly everything, while
		// "Bash(rm -* ~)" has few letters but says enough.
		words := len(strings.Fields(strings.ReplaceAll(m[1], "*", " ")))
		short := len(letters.FindAllString(m[1], -1)) < 3
		isBash := strings.HasPrefix(rule, "Bash(")
		if isBash && (words < 2 || short && words < 3) || !isBash && short {
			return fmt.Errorf("%q would stop too much", rule)
		}
	}
	return nil
}
