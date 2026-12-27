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
	// Path is unique. A session inside a database has its ID after a "#".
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
// unreadable file is reported as a Problem and does not hide the others. Reading
// is told how many of the files are done, one call at a time. It may be nil.
func Load(ctx context.Context, sources []Source, since time.Time, reading func(done, total int)) (Loaded, error) {
	type job struct {
		source Source
		ref    Ref
	}
	var (
		jobs   []job
		broken []Problem
	)
	for _, source := range sources {
		refs, err := source.Discover(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return Loaded{}, ctx.Err()
			}
			// One agent that cannot be read must not hide the others.
			broken = append(broken, Problem{source.Root(), fmt.Errorf("find %s sessions: %w", source.Name(), err)})
			continue
		}
		for _, ref := range refs {
			// A file last written before the window cannot hold anything in it.
			if !ref.ModTime.Before(since) {
				jobs = append(jobs, job{source, ref})
			}
		}
	}

	var (
		loaded = Loaded{Problems: broken}
		mu     sync.Mutex
		wg     sync.WaitGroup
		queue  = make(chan job)
		done   int
	)
	if reading == nil {
		reading = func(int, int) {}
	}
	reading(0, len(jobs))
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
				done++
				reading(done, len(jobs))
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
// so nothing is counted twice, and notes where the fork came from.
func dropCopies(sessions []*session.Session) []*session.Session {
	seen := make(map[string]string) // the conversation that has an event
	origins := make(map[string]string)
	for _, s := range sessions {
		s.Events = slices.DeleteFunc(s.Events, func(e session.Event) bool {
			if e.ID == "" {
				return false
			}
			first, copied := seen[e.ID]
			if !copied {
				seen[e.ID] = s.ID
				return false
			}
			if first != s.ID && origins[s.ID] == "" {
				origins[s.ID] = cmp.Or(origins[first], first)
			}
			return true
		})
	}
	for _, s := range sessions {
		// Some agents say themselves where a fork came from.
		s.Origin = cmp.Or(origins[s.ID], s.Origin)
	}
	return slices.DeleteFunc(sessions, func(s *session.Session) bool { return len(s.Events) == 0 })
}
