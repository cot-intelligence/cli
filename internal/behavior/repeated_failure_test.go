package behavior_test

import (
	"slices"
	"testing"

	"github.com/cot-intelligence/cli/internal/session"
)

func TestRepeatedFailure(t *testing.T) {
	tests := []struct {
		name   string
		events []session.Event
		want   []string
	}{
		{"one retry is fine", []session.Event{failed("a"), failed("a")}, nil},
		{"counts the whole loop once", []session.Event{failed("a"), failed("a"), failed("a"), failed("a")}, []string{"failed 4 times in a row: Tool a"}},
		{"other steps in between do not help", []session.Event{failed("a"), ran("b"), failed("a"), failed("a")}, []string{"failed 3 times in a row: Tool a"}},
		{"an edit starts over", []session.Event{failed("a"), failed("a"), edit("x.go"), failed("a")}, nil},
		{"a success starts over", []session.Event{failed("a"), failed("a"), ran("a"), failed("a")}, nil},
		{"a new prompt starts over", []session.Event{failed("a"), failed("a"), prompt("try again"), failed("a")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := seen("repeated-failure", tt.events...); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
