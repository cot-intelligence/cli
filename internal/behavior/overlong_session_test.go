package behavior_test

import (
	"testing"

	"github.com/cot-intelligence/cli/internal/session"
)

func TestOverlongSession(t *testing.T) {
	compaction := session.Event{Kind: session.Compaction, DroppedTokens: 120_000}
	if got := seen("overlong-session", prompt("p"), compaction, compaction); len(got) != 2 || got[0] != "about 120,000 tokens replaced by a summary" {
		t.Errorf("got %q", got)
	}
	in := many(3, compaction)
	for _, s := range in.Sessions {
		s.Subagent = true
	}
	if got := details("overlong-session", in); len(got) != 0 {
		t.Errorf("a subagent's session is not the person's choice: %q", got)
	}
}
