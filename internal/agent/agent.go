// Package agent loads sessions from every supported coding agent.
package agent

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/cot-intelligence/cli/internal/session"
)

// Ref points at a stored session that has not been read yet.
type Ref struct {
	Path    string
	ModTime time.Time
}

// Source reads the sessions of one agent.
type Source interface {
	// Name is the agent's display name.
	Name() string
	// Root is where the agent keeps its sessions.
	Root() string
	// Discover lists stored sessions. An agent that is not installed has none.
	Discover(ctx context.Context) ([]Ref, error)
	// Read loads one session. It may return nil for a session that was not
	// active since the given time, to save reading all of it.
	Read(ctx context.Context, ref Ref, since time.Time) (*session.Session, error)
}

// Problem is a session file that could not be read.
type Problem struct {
	Path string
	Err  error
}

// Loaded is the result of Load.
type Loaded struct {
	Sessions []*session.Session
	Problems []Problem
}

// Load reads every session active since the given time, oldest first. One
// unreadable file is reported as a Problem and does not hide the others.
func Load(ctx context.Context, sources []Source, since time.Time) (Loaded, error) {
	type job struct {
		source Source
		ref    Ref
	}
	var jobs []job
	for _, source := range sources {
		refs, err := source.Discover(ctx)
		if err != nil {
			return Loaded{}, fmt.Errorf("find %s sessions: %w", source.Name(), err)
		}
		for _, ref := range refs {
			// A file last written before the window cannot hold anything in it.
			if !ref.ModTime.Before(since) {
				jobs = append(jobs, job{source, ref})
			}
		}
	}

	var (
		loaded Loaded
		mu     sync.Mutex
		wg     sync.WaitGroup
		queue  = make(chan job)
	)
	for range min(runtime.GOMAXPROCS(0), 8) {
		wg.Go(func() {
			for j := range queue {
				s, err := j.source.Read(ctx, j.ref, since)
				mu.Lock()
				switch {
				case err != nil:
					loaded.Problems = append(loaded.Problems, Problem{j.ref.Path, err})
				case s != nil && len(s.Events) > 0 && !s.End.Before(since):
					loaded.Sessions = append(loaded.Sessions, s)
				}
				mu.Unlock()
			}
		})
	}
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		queue <- j
	}
	close(queue)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Loaded{}, err
	}

	slices.SortFunc(loaded.Sessions, func(a, b *session.Session) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.Path, b.Path))
	})
	slices.SortFunc(loaded.Problems, func(a, b Problem) int { return cmp.Compare(a.Path, b.Path) })
	loaded.Sessions = dropCopies(loaded.Sessions)
	return loaded, nil
}

// dropCopies removes events that a forked session copied from an earlier one,
// so nothing is counted twice.
func dropCopies(sessions []*session.Session) []*session.Session {
	seen := make(map[string]struct{})
	for _, s := range sessions {
		s.Events = slices.DeleteFunc(s.Events, func(e session.Event) bool {
			if e.ID == "" {
				return false
			}
			if _, copied := seen[e.ID]; copied {
				return true
			}
			seen[e.ID] = struct{}{}
			return false
		})
	}
	return slices.DeleteFunc(sessions, func(s *session.Session) bool { return len(s.Events) == 0 })
}
