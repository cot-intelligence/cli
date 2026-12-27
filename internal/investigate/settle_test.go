package investigate_test

import (
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
)

// history plays runs one after the other. Each letter is one run: "h" has the
// finding hold, "r" refutes it. It returns what is shown after each: "+" for
// the finding, "?" for one with a doubt, "w" if it waits, "-" if it is left out.
// With again, whatever is open gets a second look instead of a whole new run.
func history(t *testing.T, areaID, runs string, again bool, local ...finding.Finding) string {
	t.Helper()
	l, one, two := material()
	fill := strings.NewReplacer("ONE", one, "TWO", two, "FIELDS", fields, "FIX", fix, "QUOTES", twoQuotes)
	id, answer := "x", oneFinding
	if len(local) > 0 {
		id, answer = local[0].ID, noFindings
	}
	var before investigate.Result
	var seen strings.Builder
	for i, run := range runs {
		ruling := `{"rulings":[{"id":"` + id + `","ruling":"holds","reason":"It is so."}]}`
		if run == 'r' {
			ruling = `{"rulings":[{"id":"` + id + `","ruling":"refuted","doubt":"habit","reason":"Only once."}]}`
		}
		if i > 0 {
			answer = noFindings // the agent looks elsewhere
		}
		runner := &answers{output: fill.Replace(fill.Replace(answer)), rulings: ruling}
		in := investigate.Input{Library: l, Local: local, Before: before}
		look := investigate.Area
		if again && len(before.Open()) > 0 {
			look = investigate.Again
		}
		r, _, err := look(t.Context(), runner, areaByID(t, areaID), in)
		if err != nil {
			t.Fatal(err)
		}
		before = r
		c := investigate.Combine(local, map[string]investigate.Result{areaID: r})
		switch f := finding.Find(c.Findings, id); {
		case f != nil && f.Challenge.Doubt:
			seen.WriteString("?")
		case f != nil:
			seen.WriteString("+")
		case len(c.Waiting) > 0:
			seen.WriteString("w")
		case len(c.SetAside) > 0:
			seen.WriteString("-")
		default:
			seen.WriteString("0")
		}
	}
	return seen.String()
}

// TestTwoOpinions: agents judge differently from run to run, so one opinion
// neither shows a finding nor takes it away.
func TestTwoOpinions(t *testing.T) {
	counted := finding.Finding{ID: "go-aheads", Area: "patterns", Title: "You say go on.", Sessions: 7, Counted: true, Fix: &finding.Fix{Kind: finding.Command, Name: "go"}}
	danger := finding.Finding{ID: "secret-read", Area: "security", Title: "It opens secrets.", Security: true, Sessions: 1, Counted: true}
	for _, tt := range []struct {
		name, area, runs, want string
		local                  []finding.Finding
	}{
		{"appears after two", "patterns", "hh", "w+", nil},
		{"never appears", "patterns", "hr", "w-", nil},
		{"one bad review", "patterns", "hhrh", "w+++", nil},
		{"two bad reviews", "patterns", "hhrr", "w++-", nil},
		{"a danger is told at once", "security", "hh", "?+", nil},
		{"a count is shown at once", "patterns", "hrh", "+++", []finding.Finding{counted}},
		{"a count goes after two", "patterns", "hrr", "++-", []finding.Finding{counted}},
		{"a count left out comes back after two", "patterns", "rhh", "--+", []finding.Finding{counted}},
		{"a count that is not steady", "patterns", "rhrh", "----", []finding.Finding{counted}},
		{"a counted danger never goes", "security", "hrr", "++?", []finding.Finding{danger}},
	} {
		// A whole new run and a second look have to come to the same.
		for _, again := range []bool{false, true} {
			if got := history(t, tt.area, tt.runs, again, tt.local...); got != tt.want {
				t.Errorf("%s (second look: %v): got %q, want %q", tt.name, again, got, tt.want)
			}
		}
	}
}

func TestOpen(t *testing.T) {
	held := func(id string, passed, failed int) finding.Finding {
		return finding.Finding{ID: id, Challenge: &finding.Challenge{Passed: passed, Failed: failed}}
	}
	r := investigate.Result{
		Findings: []finding.Finding{held("new", 1, 0), held("saved-before-counting", 0, 0), held("steady", 2, 0), held("contested", 2, 1), {ID: "doubt", Challenge: &finding.Challenge{Doubt: true}}},
		Rejected: []investigate.Rejection{{ID: "long-output"}, {ID: "gone"}},
		Leads:    map[string]finding.Challenge{"long-output": {Passed: 1}, "go-aheads": {Passed: 1}, "risky-command": {Passed: 1, Failed: 1}},
	}
	if got := strings.Join(r.Open(), " "); got != "new saved-before-counting contested long-output risky-command" {
		t.Errorf("got %q", got)
	}
}

// TestASecondLookIsCheap: only the challenger runs, and only on what is open.
func TestASecondLookIsCheap(t *testing.T) {
	l, _, _ := material()
	in := investigate.Input{Library: l, Done: []string{"fixed"}, Before: investigate.Result{Findings: []finding.Finding{
		{ID: "steady", Title: "Steady.", Challenge: &finding.Challenge{Passed: 2}},
		{ID: "open", Title: "Open.", Challenge: &finding.Challenge{Passed: 1}},
		{ID: "fixed", Title: "Fixed.", Challenge: &finding.Challenge{Passed: 1}},
	}}}
	runner := &answers{}
	r, _, err := investigate.Again(t.Context(), runner, areaByID(t, "patterns"), in)
	if err != nil {
		t.Fatal(err)
	}
	if runner.task.Prompt != "" || runner.challenges != 1 || strings.Contains(runner.challenge.Prompt, "Steady.") || strings.Contains(runner.challenge.Prompt, "Fixed.") {
		t.Errorf("asked too much: %q", runner.challenge.Prompt)
	}
	if got := idList(r.Findings); !strings.Contains(got, "steady") || !strings.Contains(got, "fixed") || finding.Find(r.Findings, "open").Challenge.Passed != 2 {
		t.Errorf("findings = %s", got)
	}
}
