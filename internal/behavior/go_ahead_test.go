package behavior_test

import (
	"testing"
)

func TestGoAheads(t *testing.T) {
	for text, want := range map[string]bool{
		"continue": true, "Continue.": true, "yes, go ahead": true, "ok do it": true, "yes": true, "proceed with the next step": true,
		"yes, but only the tests": false, "continue the login work in auth.go": false, "go test": false, "commit": false, "next.js": false,
	} {
		p := prompt(text)
		if got := len(seen("go-aheads", p, reply(), p, reply(), p)) == 1; got != want {
			t.Errorf("%q counted as a go-ahead: %v, want %v", text, got, want)
		}
	}
	if got := seen("go-aheads", prompt("continue"), reply(), prompt("yes")); len(got) != 0 {
		t.Errorf("two go-aheads in a session are normal: %q", got)
	}
}
