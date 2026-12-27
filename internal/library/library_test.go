package library_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

const secret = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

func prompt(text string) session.Event { return session.Event{Kind: session.Prompt, Text: text} }

func testLibrary() (l *library.Library, first, second string) {
	call := &session.Call{Tool: "Bash", Op: session.OpRun, Target: "deploy --token " + secret, Outcome: session.Failed, OutputChars: 12, Output: "no such host"}
	l = library.New([]*session.Session{
		{ID: "a", Path: "/a.jsonl", Dir: "/w/shop", Events: []session.Event{prompt("Deploy the shop"), {Kind: session.Tool, Call: call}, prompt("continue")}},
		{ID: "b", Path: "/b.jsonl", Dir: "/w/blog", Events: []session.Event{prompt("Continue, please"), {Kind: session.Reply, Text: "I will continue."}}},
	}, []setup.Doc{{Name: "global/CLAUDE.md", Path: "/c.md", Text: "Be brief.\nNever push."}})

	for line := range strings.SplitSeq(l.Overview("", 1), "\n") {
		name, _, _ := strings.Cut(line, " | ")
		switch {
		case strings.Contains(line, "| shop |"):
			first = name
		case strings.Contains(line, "| blog |"):
			second = name
		}
	}
	return l, first, second
}

func wantContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestOverview(t *testing.T) {
	l, _, _ := testLibrary()
	wantContains(t, l.Overview("", 1), "global/CLAUDE.md | setup | 2 lines", "2 messages | 1 tool call (1 failed)")
	if got := l.Overview("blog", 1); strings.Contains(got, "shop") || !strings.Contains(got, "blog") {
		t.Errorf("project filter: %s", got)
	}
}

func TestRead(t *testing.T) {
	l, shop, _ := testLibrary()
	wantContains(t, l.Read(shop, 1), "#1 ME: Deploy the shop", "#2 TOOL Bash (FAILED, 12 characters): deploy --token [hidden] => no such host", "#3 ME: continue")
	wantContains(t, l.Read("global/CLAUDE.md", 2), "#2 Never push.")
	wantContains(t, l.ReadEntry(shop, 2), "RESULT: no such host")
	wantContains(t, l.Read("nope", 1), "no source")
	wantContains(t, l.ReadEntry(shop, 9), "3 entries")
}

func TestMessagesAreOnlyThePersons(t *testing.T) {
	l, shop, blog := testLibrary()
	want := shop + "#1 [shop] ME: Deploy the shop\n" + shop + "#3 [shop] ME: continue\n" + blog + "#1 [blog] ME: Continue, please\n"
	if got := l.Messages("", 1); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSearch(t *testing.T) {
	l, _, _ := testLibrary()
	got, err := l.Search(library.Query{Pattern: "^continue", In: library.InMessages}, 1)
	if err != nil {
		t.Fatal(err)
	}
	wantContains(t, got, "2 matching places in 2 sessions.")
	if tally, _ := l.Count(library.Query{Pattern: "continue"}); tally != (library.Tally{Matches: 3, Sessions: 2}) {
		t.Errorf("tally = %+v", tally)
	}
	if tally, _ := l.Count(library.Query{Pattern: "push", In: library.InSetup}); tally != (library.Tally{Matches: 1}) {
		t.Errorf("a setup file is not a session: %+v", tally)
	}
	if _, err := l.Search(library.Query{Pattern: "("}, 1); err == nil {
		t.Error("accepted a broken pattern")
	}
}

func TestSecretsCannotBeFound(t *testing.T) {
	l, shop, _ := testLibrary()
	if tally, _ := l.Count(library.Query{Pattern: "ghp_a"}); tally.Matches != 0 {
		t.Error("a search can guess at a secret")
	}
	all, _ := l.Search(library.Query{Pattern: "."}, 1)
	if strings.Contains(all+l.Read(shop, 1)+l.ReadEntry(shop, 2), secret) {
		t.Error("a secret was shown")
	}
}

func TestAnswersAreLimited(t *testing.T) {
	var events []session.Event
	for i := range 500 {
		events = append(events, prompt(fmt.Sprintf("message %d %s", i, strings.Repeat("word ", 1000))))
	}
	l := library.New([]*session.Session{{ID: "a", Path: "/a", Dir: "/w/shop", Events: events}}, nil)
	name, _, _ := strings.Cut(l.Overview("", 1), " |")
	search, _ := l.Search(library.Query{Pattern: "message"}, 1)
	for what, got := range map[string]string{"Read": l.Read(name, 1), "ReadEntry": l.ReadEntry(name, 1), "Messages": l.Messages("", 1), "Search": search} {
		if len(got) > 25_000 {
			t.Errorf("%s returned %d characters", what, len(got))
		}
	}
	wantContains(t, l.Read(name, 1), "of 500. Read on from there.")
	wantContains(t, l.Messages("", 2), "Page 2 of")
}

func TestLocate(t *testing.T) {
	l, shop, _ := testLibrary()
	for _, tt := range []struct {
		name   string
		number int
		quote  string
		want   bool
	}{
		{shop, 1, "deploy the  SHOP", true},
		{shop, 1, "ME: Deploy the shop", true},
		{shop, 1, "no such host", true}, // in entry 2
		{shop, 99, "continue", true},
		{shop, 1, "never said this", false},
		{shop, 1, "", false},
		{"nope", 1, "continue", false},
		{"global/CLAUDE.md", 2, "Never push.", true},
	} {
		if _, ok := l.Locate(tt.name, tt.number, tt.quote); ok != tt.want {
			t.Errorf("Locate(%s, %d, %q) = %v", tt.name, tt.number, tt.quote, ok)
		}
	}
}
