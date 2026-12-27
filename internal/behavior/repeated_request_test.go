package behavior_test

import (
	"testing"

	"github.com/cot-intelligence/cli/internal/behavior"
	"github.com/cot-intelligence/cli/internal/session"
)

func TestRepeatedRequest(t *testing.T) {
	const request = "Update the changelog, please!"
	if got := details("repeated-request", many(3, prompt(request), prompt(request))); len(got) != 3 {
		t.Errorf("got %q, want one per session", got)
	}
	if got := details("repeated-request", many(2, prompt(request))); len(got) != 0 {
		t.Errorf("two sessions are not a habit yet: %q", got)
	}
	if got := details("repeated-request", many(5, prompt("yes, go ahead"))); len(got) != 0 {
		t.Errorf("a go-ahead is not a request: %q", got)
	}
	for _, nicety := range []string{"Hi", "hello there!", "Good morning", "Hey Claude, how are you?", "Thanks", "thank you so much"} {
		if got := details("repeated-request", many(5, prompt(nicety))); len(got) != 0 {
			t.Errorf("%q asks for nothing: %q", nicety, got)
		}
	}
	for _, request := range []string{"Hi, run the tests", "Thanks, now commit", "Good, deploy it"} {
		if got := details("repeated-request", many(3, prompt(request))); len(got) != 3 {
			t.Errorf("%q is a request, however friendly: %q", request, got)
		}
	}
	if got := details("repeated-request", many(3, prompt("Commit and push"))); len(got) != 3 {
		t.Errorf("a short request is still a request: %q", got)
	}
	varied := behavior.Input{Sessions: append(many(2, prompt(request)).Sessions,
		&session.Session{ID: "x", Events: []session.Event{prompt("update the CHANGELOG please <pasted_content id=1>notes</pasted_content id=1>")}})}
	if got := details("repeated-request", varied); len(got) != 3 {
		t.Errorf("case, punctuation or pasted text hid a repeat: %q", got)
	}
}
