package investigate_test

import (
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
)

const twoQuotes = `"evidence":[{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"push it"}]`

// challengeWith investigates an area, and has every finding meet the rulings.
func challengeWith(t *testing.T, areaID, answer, rulings string, local ...finding.Finding) (investigate.Result, *answers) {
	t.Helper()
	l, one, two := material()
	fill := strings.NewReplacer("ONE", one, "TWO", two, "FIELDS", fields, "FIX", fix, "QUOTES", twoQuotes)
	runner := &answers{output: fill.Replace(fill.Replace(answer)), rulings: fill.Replace(rulings)}
	r, _, err := investigate.Area(t.Context(), runner, areaByID(t, areaID), investigate.Input{Library: l, Local: local})
	if err != nil {
		t.Fatal(err)
	}
	return r, runner
}

const (
	oneFinding = `{"findings":[{"id":"x",FIELDS,FIX,QUOTES}],"rejected_leads":[]}`
	noFindings = `{"findings":[],"rejected_leads":[]}`
)

func TestOnlyWhatHoldsIsReported(t *testing.T) {
	for _, tt := range []struct{ name, rulings, want, setAside string }{
		{"holds", `{"rulings":[{"id":"x","ruling":"holds","reason":"In both sessions."}]}`, "x", ""},
		{"refuted", `{"rulings":[{"id":"x","ruling":"refuted","doubt":"habit","reason":"It is one conversation."}]}`, "", "It is one conversation."},
		{"no ruling", `{"rulings":[]}`, "", "It could not be confirmed."},
		{"unknown ruling", `{"rulings":[{"id":"x","ruling":"maybe","reason":"Hm."}]}`, "", "It could not be confirmed."},
		{"ruling about another", `{"rulings":[{"id":"y","ruling":"holds","reason":"Yes."}]}`, "", "It could not be confirmed."},
	} {
		r, _ := challengeWith(t, "patterns", oneFinding, tt.rulings)
		if got := idList(r.Findings); got != tt.want {
			t.Errorf("%s: findings = %q, want %q", tt.name, got, tt.want)
		}
		if tt.setAside == "" {
			if len(r.Rejected) != 0 || r.Findings[0].Challenge == nil || r.Findings[0].Challenge.Doubt {
				t.Errorf("%s: %+v", tt.name, r)
			}
		} else if len(r.Rejected) != 1 || r.Rejected[0].Reason != tt.setAside || r.Rejected[0].Title != "You ask to commit." {
			t.Errorf("%s: set aside = %+v", tt.name, r.Rejected)
		}
	}
}

func TestAnExaggerationIsToned(t *testing.T) {
	r, _ := challengeWith(t, "patterns", oneFinding, `{"rulings":[{"id":"x","ruling":"reworded","reason":"Only some.","title":"You sometimes ask to commit.","impact":"One more message. It cost 5 minutes."}]}`)
	if f := r.Findings[0]; f.Title != "You sometimes ask to commit." || f.Impact != "One more message." {
		t.Errorf("got %q, %q", f.Title, f.Impact)
	}
}

// TestASecurityFindingNeedsProofToGo: the agent may have read hostile text.
func TestASecurityFindingNeedsProofToGo(t *testing.T) {
	const refuted = `{"rulings":[{"id":"x","ruling":"refuted","doubt":"wanted","reason":"You asked for it.","source":"ONE","entry":1,"quote":"QUOTE"}]}`
	r, _ := challengeWith(t, "security", oneFinding, strings.Replace(refuted, "QUOTE", "never said", 1))
	if len(r.Findings) != 1 || !r.Findings[0].Challenge.Doubt || r.Findings[0].Challenge.Reason != "You asked for it." {
		t.Errorf("without proof it stays, with the doubt: %+v", r)
	}
	r, _ = challengeWith(t, "security", oneFinding, strings.Replace(refuted, "QUOTE", "commit it", 1))
	if len(r.Findings) != 0 || len(r.Rejected) != 1 {
		t.Errorf("with proof it goes: %+v", r)
	}
}

func TestLocalChecksAreChallengedToo(t *testing.T) {
	aheads := finding.Finding{ID: "go-aheads", Area: "patterns", Title: "You say go on.", Sessions: 7, Counted: true, Fix: &finding.Fix{Kind: finding.Command, Name: "go"}}
	secret := finding.Finding{ID: "secret-read", Area: "security", Title: "It opens secrets.", Security: true, Sessions: 1, Counted: true, Fix: &finding.Fix{Kind: finding.Setting, Deny: []string{"Read(**/.env)"}}}
	refute := func(id string) string {
		return `{"rulings":[{"id":"` + id + `","ruling":"refuted","doubt":"wanted","reason":"You asked for it.","source":"ONE","entry":1,"quote":"commit it"}]}`
	}

	r, _ := challengeWith(t, "patterns", noFindings, refute("go-aheads"), aheads)
	if c := investigate.Combine([]finding.Finding{aheads}, map[string]investigate.Result{"patterns": r}); len(c.Findings) != 0 || len(c.SetAside) != 1 {
		t.Errorf("findings = %+v, set aside = %+v", c.Findings, c.SetAside)
	}

	r, _ = challengeWith(t, "security", noFindings, refute("secret-read"), secret)
	got := investigate.Combine([]finding.Finding{secret}, map[string]investigate.Result{"security": r}).Findings
	if len(got) != 1 || got[0].Challenge == nil || !got[0].Challenge.Doubt {
		t.Errorf("a counted danger stays, with the doubt: %+v", got)
	}
}

// TestANarrowedLeadThatFails: the agent told a lead in its own words, and those
// are refuted. What was counted still happened, but nothing is shown without
// the outcome of a challenge.
func TestANarrowedLeadThatFails(t *testing.T) {
	aheads := finding.Finding{ID: "go-aheads", Area: "patterns", Title: "You say go on.", Sessions: 7, Counted: true, Fix: &finding.Fix{Kind: finding.Command, Name: "go"}}
	danger := aheads
	danger.Security = true
	const answer = `{"findings":[{"id":"x","lead":"go-aheads",FIELDS,FIX,QUOTES}],"rejected_leads":[]}`
	for _, tt := range []struct {
		name, doubt string
		lead        finding.Finding
		want        string // the reason next to the local check, or "" if it is left out
	}{
		{"only the telling is wrong", "true", aheads, "It could not be confirmed."},
		{"the fix does not fit the telling", "fix", aheads, "It could not be confirmed."},
		{"it was wanted, however it is told", "wanted", aheads, ""},
		{"it did no harm", "harm", aheads, ""},
		{"a danger that was wanted", "wanted", danger, "You asked for it."},
	} {
		r, _ := challengeWith(t, "patterns", answer, `{"rulings":[{"id":"go-aheads","ruling":"refuted","doubt":"`+tt.doubt+`","reason":"You asked for it."}]}`, tt.lead)
		c := investigate.Combine([]finding.Finding{tt.lead}, map[string]investigate.Result{"patterns": r})
		got, setAside := c.Findings, c.SetAside
		if tt.want == "" {
			if len(got) != 0 || len(setAside) != 1 {
				t.Errorf("%s: want it left out: %+v", tt.name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].Title != aheads.Title || got[0].Challenge == nil || !got[0].Challenge.Doubt || got[0].Challenge.Reason != tt.want {
			t.Errorf("%s: got %+v", tt.name, got)
		}
	}
}

// TestNothingIsShownUnchallenged covers results that were saved without it.
func TestNothingIsShownUnchallenged(t *testing.T) {
	lead := finding.Finding{ID: "go-aheads", Area: "patterns", Sessions: 7, Counted: true}
	got := investigate.Combine([]finding.Finding{lead}, map[string]investigate.Result{"patterns": {}}).Findings
	if got[0].Challenge == nil || !got[0].Challenge.Doubt {
		t.Errorf("got %+v", got[0])
	}
	if got = investigate.Combine([]finding.Finding{lead}, nil).Findings; got[0].Challenge != nil {
		t.Error("without an investigation there is nothing to say")
	}
}

func TestTheChallengerGetsFactsFromCode(t *testing.T) {
	_, runner := challengeWith(t, "security", `{"findings":[{"id":"x",FIELDS,QUOTES,"measure":{"pattern":"push","in":"messages"},"fix":{"kind":"setting","about":"It asks.","where":"global","ask":["Bash(git push*--force*)"]}}],"rejected_leads":[]}`, "")
	for _, want := range []string{"You ask to commit.", "It asks.", "2 of 2 conversations", "would have stopped 1 command so far", "git push --force", "commit it"} {
		if !strings.Contains(runner.challenge.Prompt, want) {
			t.Errorf("missing %q in:\n%s", want, runner.challenge.Prompt)
		}
	}
	if runner.challenge.System == runner.task.System {
		t.Error("the challenger needs a view of its own")
	}
	if _, runner := challengeWith(t, "patterns", noFindings, ""); runner.challenges != 0 {
		t.Error("nothing to challenge, so nothing to pay for")
	}
}

func TestSetAsideIsNotFoundAgain(t *testing.T) {
	l, _, _ := material()
	runner := &answers{output: noFindings}
	_, _, err := investigate.Area(t.Context(), runner, areaByID(t, "patterns"), investigate.Input{
		Library: l, Before: investigate.Result{Rejected: []investigate.Rejection{{ID: "x", Title: "You ask to commit.", Reason: "It is one conversation."}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runner.task.Prompt, "It is one conversation.") {
		t.Errorf("prompt:\n%s", runner.task.Prompt)
	}
}

func TestReasonsAreForThePerson(t *testing.T) {
	const said = "You rejected them in both (s75948f50 #222, #247) and again in s7c234e8f #759, so it holds."
	r, _ := challengeWith(t, "patterns", oneFinding, `{"rulings":[{"id":"x","ruling":"holds","reason":"`+said+`"}]}`)
	if got := r.Findings[0].Challenge.Reason; got != "You rejected them in both and again in, so it holds." {
		t.Errorf("got %q", got)
	}
}

// TestAFactKeepsItsDoubt: a count of the setup is certain, so it is not left
// out, but what an agent has against it is worth knowing.
func TestAFactKeepsItsDoubt(t *testing.T) {
	skills := finding.Finding{ID: "unused-skills", Area: "skills", Title: "Unused.", Counted: true}
	r, _ := challengeWith(t, "skills", `{"findings":[],"rejected_leads":[{"id":"unused-skills","reason":"You keep them on purpose."}]}`, "", skills)
	got := investigate.Combine([]finding.Finding{skills}, map[string]investigate.Result{"skills": r}).Findings
	if len(got) != 1 || got[0].Challenge == nil || !got[0].Challenge.Doubt {
		t.Errorf("got %+v", got)
	}
}

func TestALeadWithoutRulingIsNotCertain(t *testing.T) {
	aheads := finding.Finding{ID: "go-aheads", Area: "patterns", Title: "You say go on.", Sessions: 7, Counted: true}
	r, _ := challengeWith(t, "patterns", noFindings, `{"rulings":[]}`, aheads)
	got := investigate.Combine([]finding.Finding{aheads}, map[string]investigate.Result{"patterns": r}).Findings
	if len(got) != 1 || got[0].Challenge == nil || !got[0].Challenge.Doubt {
		t.Errorf("got %+v", got)
	}
}

// TestARealFindingIsRepaired: a finding is not lost because its fix is off. The
// new fix is checked like any other, and still needs a second opinion.
func TestARealFindingIsRepaired(t *testing.T) {
	const ruling = `{"rulings":[{"id":"x","ruling":"repaired","doubt":"fix","reason":"The fix went too far.","title":"You ask to ship.","impact":"One more message.","fix":FIXED}]}`
	const good = `{"kind":"instruction","about":"It ships.","where":"global","text":"Ship when I say so."}`
	r, runner := challengeWith(t, "patterns", oneFinding, strings.Replace(ruling, "FIXED", good, 1))
	if len(r.Findings) != 1 || r.Findings[0].Fix.Text != "Ship when I say so." || r.Findings[0].Title != "You ask to ship." || r.Findings[0].Challenge.Established() {
		t.Fatalf("got %+v", r)
	}
	if !strings.Contains(runner.challenge.Prompt, `kind "command"`) {
		t.Error("the challenger is not told which fixes there are")
	}

	for name, bad := range map[string]string{
		"a kind that is not for this area": `{"kind":"setting","about":"No.","where":"global","deny":["Bash(git push*)"]}`,
		"nothing in it":                    `{"kind":"instruction","about":"No.","where":"global","text":""}`,
	} {
		if r, _ := challengeWith(t, "patterns", oneFinding, strings.Replace(ruling, "FIXED", bad, 1)); len(r.Findings) != 0 || len(r.Rejected) != 1 {
			t.Errorf("%s: got %+v", name, r)
		}
	}

	// A second opinion is about what was found, or it would never be settled.
	l, _, _ := material()
	in := investigate.Input{Library: l, Before: r}
	runner = &answers{rulings: strings.Replace(ruling, "FIXED", good, 1)}
	r, _, err := investigate.Again(t.Context(), runner, areaByID(t, "patterns"), in)
	if err != nil || len(r.Findings) != 0 || strings.Contains(runner.challenge.Prompt, "repaired") || strings.Contains(string(runner.challenge.Schema), "repaired") {
		t.Errorf("err = %v, got %+v", err, r)
	}
}
