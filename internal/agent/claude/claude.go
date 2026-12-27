// Package claude reads Claude Code sessions from its JSONL transcripts.
package claude

import (
	"bufio"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/cot-intelligence/cli/internal/agent"
	"github.com/cot-intelligence/cli/internal/session"
)

// Source reads the transcripts under one Claude Code config directory.
type Source struct {
	root string
}

// New returns a Source for a Claude Code config directory, usually ~/.claude.
func New(configDir string) *Source {
	return &Source{root: filepath.Join(configDir, "projects")}
}

// Name implements agent.Source.
func (*Source) Name() string { return session.ClaudeCode }

// Root implements agent.Source.
func (s *Source) Root() string { return s.root }

// Discover implements agent.Source.
func (s *Source) Discover(ctx context.Context) ([]agent.Ref, error) {
	// The folder may be a link, which a walk does not follow.
	root := s.root
	if target, err := filepath.EvalSymlinks(root); err == nil {
		root = target
	}
	var refs []agent.Ref
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, fs.ErrNotExist) {
			// Not installed, or a session deleted while we were looking.
			return nil
		}
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() || filepath.Ext(path) != ".jsonl" {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		refs = append(refs, agent.Ref{Path: path, ModTime: info.ModTime()})
		return nil
	})
	return refs, err
}

// Read implements agent.Source.
func (s *Source) Read(ctx context.Context, ref agent.Ref, since time.Time) (*session.Session, error) {
	file, err := os.Open(ref.Path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	// Claude Code also rewrites old sessions for its own bookkeeping, so many
	// recently written files hold nothing recent.
	end, err := lastActivity(ctx, file)
	if err != nil {
		return nil, err
	}
	if !end.IsZero() && end.Before(since) {
		return nil, nil
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return parse(ctx, file, ref.Path)
}

// tailSize is enough to reach the last message in nearly every session.
const tailSize = 256 << 10

// lastActivity returns the time of the last event, looking only at the end of
// the file. The time is zero if the end holds no event.
func lastActivity(ctx context.Context, file *os.File) (time.Time, error) {
	info, err := file.Stat()
	if err != nil {
		return time.Time{}, err
	}
	offset := max(0, info.Size()-tailSize)
	tail := bufio.NewReader(io.NewSectionReader(file, offset, tailSize))
	if offset > 0 {
		// The first line is almost certainly cut.
		if _, err := tail.ReadBytes('\n'); errors.Is(err, io.EOF) {
			return time.Time{}, nil
		} else if err != nil {
			return time.Time{}, err
		}
	}
	s, err := parse(ctx, tail, file.Name())
	if err != nil {
		return time.Time{}, err
	}
	return s.End, nil
}
