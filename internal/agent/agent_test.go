package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/session"
)

var noon = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeSource map[string]*session.Session

func (fakeSource) Name() string { return "fake" }
func (fakeSource) Root() string { return "" }

func (f fakeSource) Discover(context.Context) ([]Ref, error) {
	var refs []Ref
	for path := range f {
		refs = append(refs, Ref{Path: path, ModTime: noon})
	}
	return refs, nil
}

func (f fakeSource) Read(_ context.Context, ref Ref, _ time.Time) (*session.Session, error) {
	if f[ref.Path] == nil {
		return nil, errors.New("broken")
	}
	return f[ref.Path], nil
}

func fake(path string, start time.Time, ids ...string) *session.Session {
	s := &session.Session{ID: path, Path: path, Start: start, End: start.Add(time.Minute)}
	for _, id := range ids {
		s.Events = append(s.Events, session.Event{ID: id})
	}
	return s
}

func TestLoad(t *testing.T) {
	source := fakeSource{
		"fork":     fake("fork", noon.Add(time.Hour), "1", "2", "3"),
		"original": fake("original", noon, "1", "2"),
		"copy":     fake("copy", noon.Add(2*time.Hour), "3"),
		"old":      fake("old", noon.Add(-time.Hour), "4"),
		"broken":   nil,
	}
	var steps []string
	loaded, err := Load(t.Context(), []Source{source}, noon, func(done, total int) { steps = append(steps, fmt.Sprint(done, "/", total)) })
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(steps, " "); got != "0/5 1/5 2/5 3/5 4/5 5/5" {
		t.Errorf("reading was reported as %q", got)
	}
	if len(loaded.Problems) != 1 || loaded.Problems[0].Path != "broken" {
		t.Errorf("Problems = %v", loaded.Problems)
	}
	if len(loaded.Sessions) != 2 {
		t.Fatalf("got %d sessions, want original and fork", len(loaded.Sessions))
	}
	original, fork := loaded.Sessions[0], loaded.Sessions[1]
	if original.ID != "original" || len(original.Events) != 2 {
		t.Errorf("first = %s with %d events", original.ID, len(original.Events))
	}
	if fork.ID != "fork" || len(fork.Events) != 1 || fork.Events[0].ID != "3" {
		t.Errorf("second = %s with %v, want only its own event", fork.ID, fork.Events)
	}
	if original.Conversation() != "original" || fork.Conversation() != "original" {
		t.Error("a fork is the same conversation")
	}
}

func TestLoadStopsWhenCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Load(ctx, []Source{fakeSource{"a": fake("a", noon, "1")}}, noon, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
