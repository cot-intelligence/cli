package investigate_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

// answers is a Runner that returns a fixed answer.
type answers struct {
	output string
	err    error
	task   investigate.Task
	// rulings is what the agent that challenges the findings answers. Without
	// it, all of them hold.
	rulings    string
	challenge  *investigate.Task
	challenges int
}

func (a *answers) Run(_ context.Context, task investigate.Task) (investigate.Reply, error) {
	if ids := challenged(task); ids != nil {
		a.challenges++
		a.challenge = &task
		if a.rulings == "" {
			return investigate.Reply{Output: allHold(ids)}, nil
		}
		return investigate.Reply{Output: json.RawMessage(a.rulings)}, nil
	}
	a.task = task
	return investigate.Reply{Output: json.RawMessage(a.output), CostUSD: 0.5}, a.err
}

// challenged returns the findings that a task asks to challenge, or nil.
func challenged(task investigate.Task) []string {
	var schema struct {
		Properties struct {
			Rulings struct {
				Items struct {
					Properties struct {
						ID struct {
							Enum []string `json:"enum"`
						} `json:"id"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"rulings"`
		} `json:"properties"`
	}
	if json.Unmarshal(task.Schema, &schema) != nil {
		return nil
	}
	return schema.Properties.Rulings.Items.Properties.ID.Enum
}

func allHold(ids []string) json.RawMessage {
	var rulings []map[string]string
	for _, id := range ids {
		rulings = append(rulings, map[string]string{"id": id, "ruling": "holds", "reason": "It is so."})
	}
	data, _ := json.Marshal(map[string]any{"rulings": rulings})
	return data
}

func areaByID(t *testing.T, id string) area.Area {
	t.Helper()
	for _, a := range area.All {
		if a.ID == id {
			return a
		}
	}
	t.Fatalf("no area %s", id)
	return area.Area{}
}

// material returns two sessions named one and two, and a setup file.
func material() (l *library.Library, one, two string) {
	prompt := func(text string) session.Event { return session.Event{Kind: session.Prompt, Text: text} }
	l = library.New([]*session.Session{
		{ID: "a", Path: "/a", Dir: "/w/shop", Events: []session.Event{prompt("commit it"), prompt("commit it again"), prompt("and push it")}},
		{ID: "b", Path: "/b", Dir: "/w/blog", Events: []session.Event{prompt("push it"), {Kind: session.Tool, Call: &session.Call{Tool: "Bash", Op: session.OpRun, Target: "git push --force", Outcome: session.Succeeded}}}},
	}, []setup.Doc{{Name: "global/CLAUDE.md", Text: "Be brief."}})
	for _, line := range strings.Split(l.Overview("", 1), "\n") {
		name, _, _ := strings.Cut(line, " | ")
		if strings.Contains(line, "| shop |") {
			one = name
		} else if strings.Contains(line, "| blog |") {
			two = name
		}
	}
	return l, one, two
}

const (
	fields = `"subject":"you","title":"You ask to commit.","impact":"Often."`
	fix    = `"fix":{"kind":"instruction","about":"It commits.","where":"global","text":"Commit when I say ship."}`
)

// investigateWith runs one area with an answer. ONE and TWO stand for the sessions.
func investigateWith(t *testing.T, areaID, answer string, local ...finding.Finding) investigate.Result {
	t.Helper()
	l, one, two := material()
	answer = strings.NewReplacer("ONE", one, "TWO", two, "FIELDS", fields, "FIX", fix).Replace(answer)
	r, cost, err := investigate.Area(t.Context(), &answers{output: answer}, areaByID(t, areaID), investigate.Input{Library: l, Local: local})
	if err != nil {
		t.Fatal(err)
	}
	if cost != 0.5 {
		t.Errorf("cost = %v", cost)
	}
	return r
}

func TestFindingNeedsRealEvidence(t *testing.T) {
	tests := []struct {
		name, area, evidence string
		want                 int
	}{
		{"two sessions", "patterns", `{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"push it"}`, 1},
		{"invented quote", "patterns", `{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"deploy it"}`, 0},
		{"only once", "patterns", `{"source":"ONE","entry":1,"quote":"commit it"}`, 0},
		{"three times in one session", "patterns", `{"source":"ONE","entry":1,"quote":"commit it"},{"source":"ONE","entry":2,"quote":"commit it again"},{"source":"ONE","entry":3,"quote":"push it"}`, 1},
		{"a setup file is enough", "instructions", `{"source":"global/CLAUDE.md","entry":1,"quote":"Be brief."}`, 1},
		{"once is enough for security", "security", `{"source":"ONE","entry":1,"quote":"commit it"}`, 1},
		{"none", "security", ``, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := investigateWith(t, tt.area, `{"findings":[{"id":"x",FIELDS,FIX,"evidence":[`+tt.evidence+`]}],"rejected_leads":[]}`)
			if len(r.Findings) != tt.want {
				t.Errorf("got %d findings, want %d: %+v", len(r.Findings), tt.want, r.Findings)
			}
		})
	}
}

func TestFixesAreChecked(t *testing.T) {
	const evidence = `"evidence":[{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"push it"}]`
	for _, tt := range []struct{ name, area, fix, want string }{
		{"kind the area allows", "patterns", `"kind":"command","name":"/send","text":"git push"`, "/send git push"},
		{"kind it does not", "patterns", `"kind":"tool","name":"rtk"`, "none"},
		{"name that is taken", "patterns", `"kind":"command","name":"ship","text":"git push"`, "/my-ship git push"},
		{"rules", "security", `"kind":"setting","ask":["Bash(git push*--force*)"]`, "/ ask first  Bash(git *push*--force*)"},
		{"rules for what never happened", "agent", `"kind":"setting","deny":["Bash(npm publish*)"]`, "none"},
		{"rules that stop everything", "agent", `"kind":"setting","deny":["Bash(*)"]`, "none"},
		{"guard", "security", `"kind":"guard","name":"remote-script"`, "/remote-script before each shell command  cot looks for a download that goes straight into a shell"},
		{"invented guard", "agent", `"kind":"guard","name":"rm -rf"`, "none"},
		{"reviewed tool", "skills", `"kind":"tool","name":"rtk"`, "/rtk "},
		{"invented tool", "skills", `"kind":"tool","name":"super-commit"`, "none"},
		{"secret", "patterns", `"kind":"instruction","text":"login --token ghp_abcdefghijklmnopqrstuvwxyz0123456789"`, "none"},
		{"danger without a fix cot can make", "security", `"kind":"tool","name":"x"`, "/ "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := investigateWith(t, tt.area, `{"findings":[{"id":"x",FIELDS,`+evidence+`,"fix":{"about":"Better.","where":"global",`+tt.fix+`}}],"rejected_leads":[]}`)
			got := "none"
			if len(r.Findings) > 0 {
				got = "/" + r.Findings[0].Fix.Name + " " + strings.Join(r.Findings[0].Fix.Lines(), " ")
			}
			if got != tt.want {
				t.Errorf("fix = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFixBelongsToAProject(t *testing.T) {
	l, one, _ := material()
	answer := `{"findings":[{"id":"x",` + fields + `,"evidence":[{"source":"` + one + `","entry":1,"quote":"commit it"},{"source":"` + one + `","entry":2,"quote":"commit it again"},{"source":"` + one + `","entry":3,"quote":"push it"}],"fix":{"kind":"instruction","about":"Better.","where":"WHERE","text":"Commit."}}],"rejected_leads":[]}`
	for where, want := range map[string]string{"shop": "/w/shop", "Global": "", "elsewhere": ""} {
		r, _, err := investigate.Area(t.Context(), &answers{output: strings.Replace(answer, "WHERE", where, 1)}, areaByID(t, "patterns"),
			investigate.Input{Library: l, Projects: []string{"/w/blog", "/w/shop", "/old/shop"}})
		if err != nil {
			t.Fatal(err)
		}
		if got := r.Findings[0].Fix.Dir; got != want {
			t.Errorf("%s: dir = %q, want %q", where, got, want)
		}
	}
}

func TestNumbersComeFromCode(t *testing.T) {
	const answer = `{"findings":[{"id":"x","subject":"you","title":"T",FIX,"impact":"It happened 5 times. Each one stops you, as in s3. (12) of them.","evidence":[{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"push it"}]}],"rejected_leads":[]}`
	f := investigateWith(t, "patterns", answer).Findings[0]
	if f.Impact != "Each one stops you, as in s3." || f.Sessions != 2 {
		t.Errorf("impact = %q, sessions = %d", f.Impact, f.Sessions)
	}
}

func TestLeads(t *testing.T) {
	aheads := finding.Finding{ID: "go-aheads", Area: "patterns", Sessions: 7, Count: 9}
	secret := finding.Finding{ID: "secret-read", Area: "security", Security: true, Sessions: 1}

	aheads.Fix = &finding.Fix{Kind: finding.Instruction, About: "It goes on."}
	confirmed := investigateWith(t, "patterns", `{"findings":[{"id":"x","lead":"go-aheads",FIELDS,"evidence":[]}],"rejected_leads":[]}`, aheads)
	if f := confirmed.Findings[0]; f.ID != "go-aheads" || f.Sessions != 7 || !f.Investigated || f.Fix != aheads.Fix {
		t.Errorf("a confirmed lead keeps its ID, count and fix: %+v", f)
	}
	// Told in another form, which must not lose it.
	renamed := investigateWith(t, "patterns", `{"findings":[{"id":"keep-going",FIELDS,FIX,"evidence":[{"source":"ONE","entry":1,"quote":"commit it"},{"source":"TWO","entry":1,"quote":"push it"}]}],"rejected_leads":[{"id":"go-aheads","reason":"Reported as keep-going."}]}`, aheads)
	if len(renamed.Rejected) != 0 || renamed.Findings[0].ID != "go-aheads" || renamed.Findings[0].Sessions != 7 {
		t.Errorf("renamed = %+v", renamed)
	}
	rejected := investigateWith(t, "patterns", `{"findings":[],"rejected_leads":[{"id":"go-aheads","reason":"fine"},{"id":"secret-read","reason":"other area"}]}`, aheads, secret)
	if len(rejected.Rejected) != 1 || rejected.Rejected[0].ID != "go-aheads" {
		t.Errorf("rejected = %+v", rejected.Rejected)
	}
	if r := investigateWith(t, "security", `{"findings":[],"rejected_leads":[{"id":"secret-read","reason":"nothing to see"}]}`, secret); len(r.Rejected) != 0 {
		t.Error("an agent talked its way out of a security finding")
	}
}

func TestPromptCarriesLeadsAndHistory(t *testing.T) {
	l, _, _ := material()
	runner := &answers{output: `{"findings":[],"rejected_leads":[]}`}
	_, _, err := investigate.Area(t.Context(), runner, areaByID(t, "patterns"), investigate.Input{
		Library: l,
		Local:   []finding.Finding{{ID: "go-aheads", Area: "patterns"}, {ID: "secret-read", Area: "security"}},
		Known:   []finding.Finding{{ID: "commit-and-push"}},
		Fixed:   []finding.Finding{{ID: "force-push", Fixed: time.Now()}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(runner.task.Prompt, "go-aheads") || !strings.Contains(runner.task.Prompt, "commit-and-push") || !strings.Contains(runner.task.Prompt, "force-push") || strings.Contains(runner.task.Prompt, "secret-read") {
		t.Errorf("prompt:\n%s", runner.task.Prompt)
	}
}

func TestFailuresAreReturned(t *testing.T) {
	l, _, _ := material()
	in := investigate.Input{Library: l}
	want := errors.New("no")
	if _, _, err := investigate.Area(t.Context(), &answers{err: want}, area.All[0], in); !errors.Is(err, want) {
		t.Errorf("err = %v", err)
	}
	if _, _, err := investigate.Area(t.Context(), &answers{output: "not json"}, area.All[0], in); err == nil {
		t.Error("accepted an unreadable answer")
	}
}

func TestCombine(t *testing.T) {
	local := []finding.Finding{
		{ID: "go-aheads", Area: "patterns", Sessions: 8}, {ID: "long-output", Area: "cost", Sessions: 3}, {ID: "unused-skills", Area: "skills"}, {ID: "secret-read", Area: "security", Security: true},
	}
	findings, setAside := investigate.Combine(local, map[string]investigate.Result{
		"patterns": {Findings: []finding.Finding{{ID: "go-aheads", Sessions: 5, Investigated: true}, {ID: "same"}}},
		"agent":    {Findings: []finding.Finding{{ID: "same"}}},
		"cost":     {Rejected: []investigate.Rejection{{ID: "long-output", Reason: "needed"}}},
		"skills":   {Rejected: []investigate.Rejection{{ID: "unused-skills", Reason: "deliberate"}}},
		"security": {Rejected: []investigate.Rejection{{ID: "secret-read", Reason: "trust me"}}},
	})
	if got := idList(findings); got != "go-aheads same same-agent unused-skills secret-read" {
		t.Errorf("findings = %s", got)
	}
	if !findings[0].Investigated || findings[0].Sessions != 8 {
		t.Errorf("want the agent's words with today's count: %+v", findings[0])
	}
	if len(setAside) != 1 || setAside[0].ID != "long-output" {
		t.Errorf("set aside = %+v", setAside)
	}
}

// TestADangerIsNotHiddenByAnotherFix: two dangers may sound alike, but fixing one
// must not hide that the other is still there.
func TestADangerIsNotHiddenByAnotherFix(t *testing.T) {
	rules := func(deny ...string) *finding.Fix { return &finding.Fix{Kind: finding.Setting, Deny: deny} }
	guard := func(name string) *finding.Fix { return &finding.Fix{Kind: finding.Guard, Name: name} }
	text := &finding.Fix{Kind: finding.Instruction, Text: "Never."}
	for _, tt := range []struct {
		name        string
		kept, other *finding.Fix
		want        string
	}{
		{"covers all of its rules", rules("a", "b"), rules("b"), "kept"},
		{"misses one of its rules", rules("a"), rules("a", "b"), "kept other"},
		{"same guard", guard("a"), guard("a"), "kept"},
		{"another guard", guard("a"), guard("b"), "kept other"},
		{"rules for a request", rules("a"), text, "kept other"},
		{"another project", rules("a"), &finding.Fix{Kind: finding.Setting, Deny: []string{"a"}, Dir: "/w/shop"}, "kept"},
		{"only one project", &finding.Fix{Kind: finding.Setting, Deny: []string{"a"}, Dir: "/w/shop"}, rules("a"), "kept other"},
		{"no fix to lose", rules("a"), nil, "kept other"},
	} {
		ranked, _ := investigate.Verdict{Ranked: []investigate.Ranked{{ID: "kept", SameAs: []string{"other"}}}}.Apply(
			[]finding.Finding{{ID: "kept", Security: true, Fix: tt.kept}, {ID: "other", Security: true, Fix: tt.other}})
		if got := idList(ranked); got != tt.want {
			t.Errorf("%s: got %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestAnInstructionNeverReplacesAGuard(t *testing.T) {
	strong := &finding.Fix{Kind: finding.Guard, Name: "short-output"}
	local := []finding.Finding{{ID: "long-output", Area: "cost", Sessions: 3, Fix: strong}}
	for kind, want := range map[finding.FixKind]finding.FixKind{finding.Instruction: finding.Guard, finding.Tool: finding.Tool} {
		got, _ := investigate.Combine(local, map[string]investigate.Result{
			"cost": {Findings: []finding.Finding{{ID: "long-output", Fix: &finding.Fix{Kind: kind}}}},
		})
		if got[0].Fix.Kind != want {
			t.Errorf("%s: got %s, want %s", kind, got[0].Fix.Kind, want)
		}
	}
}

// TestTheTitleFitsTheFix: an agent may narrow a lead down to something that the
// fix of the local check does not end.
func TestTheTitleFitsTheFix(t *testing.T) {
	const theirs, ours = "Agent bypasses rtk", "The agent reads very long command output."
	lead := finding.Finding{
		ID: "long-output", Area: "cost", Sessions: 3, Title: ours, Impact: "About 900 tokens.",
		Evidence: []finding.Evidence{{Detail: "git log"}}, Fix: &finding.Fix{Kind: finding.Guard, Name: "short-output"},
	}
	for _, tt := range []struct {
		name string
		fix  *finding.Fix
		want string
	}{
		{"its request gives way to the guard", &finding.Fix{Kind: finding.Instruction, Text: "Use rtk."}, ours},
		{"it leaves the fix to cot", nil, ours},
		{"the same guard, from an earlier run", &finding.Fix{Kind: finding.Guard, Name: "short-output"}, ours},
		{"a fix of its own", &finding.Fix{Kind: finding.Tool, Name: "rtk"}, theirs},
	} {
		got, _ := investigate.Combine([]finding.Finding{lead}, map[string]investigate.Result{
			"cost": {Findings: []finding.Finding{{ID: "long-output", Title: theirs, Impact: "Files stay.", Investigated: true, Fix: tt.fix}}},
		})
		f := got[0]
		if f.Title != tt.want || !f.Investigated {
			t.Errorf("%s: got %q", tt.name, f.Title)
		}
		if tt.want == ours && (f.Impact != lead.Impact || len(f.Evidence) != 1) {
			t.Errorf("%s: impact = %q, evidence = %v", tt.name, f.Impact, f.Evidence)
		}
	}
}

func TestSavedQuotesAreHiddenAgain(t *testing.T) {
	saved := []finding.Finding{{ID: "x", Evidence: []finding.Evidence{{Detail: "grep ghp_" + strings.Repeat("a1B2", 8)}}}}
	got, _ := investigate.Combine(nil, map[string]investigate.Result{"security": {Findings: saved}})
	if d := got[0].Evidence[0].Detail; d != "grep [hidden]" {
		t.Errorf("got %q", d)
	}
}

func TestVerdict(t *testing.T) {
	findings := []finding.Finding{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}, {ID: "s", Security: true}, {ID: "new"}}
	v := investigate.Verdict{
		Ranked:  []investigate.Ranked{{ID: "c", SameAs: []string{"b", "s"}}, {ID: "a"}, {ID: "invented", SameAs: []string{"a"}}},
		Dropped: []investigate.Rejection{{ID: "d", Reason: "weak"}, {ID: "s", Reason: "trust me"}, {ID: "invented"}},
	}
	ranked, setAside := v.Apply(findings)
	if got := idList(ranked); got != "s c a new" {
		t.Errorf("ranked = %s, want security first and unmentioned ones last", got)
	}
	if len(setAside) != 1 || setAside[0].ID != "d" {
		t.Errorf("set aside = %+v", setAside)
	}
	// A local check counted something real. Only another finding that says the
	// same may take its place.
	checked := []finding.Finding{{ID: "unused-skills"}, {ID: "go-aheads"}, {ID: "a"}}
	ranked, _ = investigate.Verdict{
		Ranked:  []investigate.Ranked{{ID: "a", SameAs: []string{"go-aheads"}}},
		Dropped: []investigate.Rejection{{ID: "unused-skills", Reason: "reported elsewhere"}},
	}.Apply(checked)
	if got := idList(ranked); got != "a unused-skills" {
		t.Errorf("ranked = %s", got)
	}
	if ranked, _ := (investigate.Verdict{}).Apply(findings); len(ranked) != len(findings) {
		t.Error("lost findings without a verdict")
	}
}

func idList(findings []finding.Finding) string {
	var ids []string
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, " ")
}
