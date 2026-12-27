package behavior_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

func TestLongOutput(t *testing.T) {
	long, short := ran("git log"), ran("git log -1")
	long.Call.OutputChars, short.Call.OutputChars = 40_000, 9_999
	if got := seen("long-output", long, short); !slices.Equal(got, []string{"about 10,000 tokens: git log"}) {
		t.Errorf("got %q", got)
	}
}

func TestLongOutputNamesTheCause(t *testing.T) {
	var events []session.Event
	for command, chars := range map[string]int{"git log -p": 30_000, "git diff": 30_000, "cat big.txt": 20_000} {
		e := ran(command)
		e.Call.OutputChars = chars
		events = append(events, e)
	}
	f := find("long-output", many(3, events...))
	want := []finding.Share{{Label: "git", Value: 45_000}, {Label: "cat", Value: 15_000}}
	if !slices.Equal(f.Causes.Shares, want) {
		t.Errorf("causes = %v, want %v", f.Causes.Shares, want)
	}
	if !strings.HasSuffix(f.Impact, "git makes up 75% of it.") {
		t.Errorf("the main cause is missing: %s", f.Impact)
	}
}
