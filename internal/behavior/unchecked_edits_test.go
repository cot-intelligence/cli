package behavior_test

import (
	"slices"
	"testing"

	"github.com/cot-intelligence/cli/internal/session"
)

func TestUncheckedEdits(t *testing.T) {
	browser := call(session.OpOther, "", session.Succeeded)
	browser.Call.Tool = "mcp__Claude_Browser__computer"
	queued := prompt("and the docs")
	queued.MidTurn = true

	tests := []struct {
		name   string
		events []session.Event
		want   int
	}{
		{"nothing run", []session.Event{prompt("p"), edit("a.go"), reply()}, 1},
		{"only looked around", []session.Event{prompt("p"), edit("a.go"), ran("git status && ls"), reply()}, 1},
		{"tests before the edit", []session.Event{prompt("p"), ran("go test ./..."), edit("a.go"), reply()}, 1},
		{"tests after the edit", []session.Event{prompt("p"), edit("a.go"), ran("cd x && npm run test:unit"), reply()}, 0},
		{"failed tests still count", []session.Event{prompt("p"), edit("a.go"), failed("just check"), reply()}, 0},
		{"edit and test in one command", []session.Event{prompt("p"), call(session.OpRun, "sed -i x a.go; go vet", session.Succeeded, "a.go"), reply()}, 0},
		{"browser", []session.Event{prompt("p"), edit("a.tsx"), browser, reply()}, 0},
		{"screenshot", []session.Event{prompt("p"), edit("a.tsx"), call(session.OpRead, "shot.png", session.Succeeded), reply()}, 0},
		{"not code", []session.Event{prompt("p"), edit("README.md"), reply()}, 0},
		{"temporary file", []session.Event{prompt("p"), edit("/tmp/a.py"), reply()}, 0},
		{"interrupted", []session.Event{prompt("p"), edit("a.go"), {Kind: session.Interrupt}}, 0},
		{"a queued prompt does not end the turn", []session.Event{prompt("p"), edit("a.go"), reply(), queued, ran("go test"), reply()}, 0},
		{"each turn counts", []session.Event{prompt("p"), edit("a.go"), reply(), prompt("q"), edit("b.go"), reply()}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := seen("unchecked-edits", tt.events...); len(got) != tt.want {
				t.Errorf("got %q, want %d", got, tt.want)
			}
		})
	}
}

func TestUncheckedEditsMustBeCommon(t *testing.T) {
	unchecked := []session.Event{prompt("p"), edit("a.go"), reply()}
	checked := []session.Event{prompt("p"), edit("a.go"), ran("go test ./..."), reply()}

	// Three sessions, each with one unchecked turn among several checked ones.
	for checkedTurns, want := range map[int]int{4: 3, 5: 0} {
		events := slices.Clone(unchecked)
		for range checkedTurns {
			events = append(events, checked...)
		}
		if got := details("unchecked-edits", many(3, events...)); len(got) != want {
			t.Errorf("1 unchecked turn to %d checked: got %d reported, want %d", checkedTurns, len(got), want)
		}
	}
}
