package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cot-intelligence/cli/internal/analysis"
	"github.com/cot-intelligence/cli/internal/browse"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/memory"
)

func (a *app) openScreen(ctx context.Context, out io.Writer, r *analysis.Report, m *memory.Memory, note string) error {
	findings := r.Findings
	if f := a.commandFinding(ctx, m); f != nil {
		findings = append([]finding.Finding{*f}, findings...)
	}
	return a.browse(a.stdin, out, browse.Content{
		About: scopeName(r), Extent: extent(r), Findings: findings,
		Note:  strings.TrimSpace(strings.Join([]string{stopped(r), note, failures(r), used(r), waiting(r), leftOut(r), unreadable(r), a.aboutApp(m)}, " ")),
		Place: a.place, Open: a.openURL,
		Fix:      func(f finding.Finding) (finding.Finding, error) { return a.fix(m, f) },
		Undo:     func(f finding.Finding) (finding.Finding, error) { return a.undo(m, f) },
		Settings: func() []browse.Setting { return a.settings(m) },
		Set:      func(id, value string) (string, error) { return a.set(m, id, value) },
		Hide: func(id string, hidden bool) error {
			if hidden {
				m.Dismissed[id] = time.Now()
			} else {
				delete(m.Dismissed, id)
			}
			return a.memory.Save(m)
		},
	})
}

func (a *app) setup() change.Setup {
	return a.machine.Setup(installedAt())
}

// place names the files that a fix changes, as short as it is clear.
func (a *app) place(fix finding.Fix) string {
	if fix.Kind == finding.Alias {
		return short(shellFile())
	}
	paths := a.setup().Paths(fix)
	for i := range paths {
		paths[i] = short(paths[i])
	}
	return strings.Join(paths, " and ")
}

func short(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, path); err == nil && filepath.IsLocal(rel) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return path
}

// fix makes a change and remembers how to undo it. A change that cannot be
// remembered is taken back, so that there is never one without an undo.
func (a *app) fix(m *memory.Memory, f finding.Finding) (finding.Finding, error) {
	receipt, err := a.apply(f)
	if err != nil {
		return f, err
	}
	done := f
	done.Fixed = time.Now()
	m.Fixed = append(m.Fixed, memory.Fixed{Finding: done, Receipt: receipt})
	if err := a.memory.Save(m); err != nil {
		m.Fixed = m.Fixed[:len(m.Fixed)-1]
		return f, errors.Join(err, change.Undo(receipt))
	}
	return done, nil
}

func (a *app) apply(f finding.Finding) (change.Receipt, error) {
	if f.Fix.Kind == finding.Alias {
		return addAlias(f)
	}
	return a.setup().Apply(f.ID, *f.Fix)
}

func (a *app) undo(m *memory.Memory, f finding.Finding) (finding.Finding, error) {
	i := slices.IndexFunc(m.Fixed, func(x memory.Fixed) bool { return x.Finding.ID == f.ID && x.Finding.Fixed.Equal(f.Fixed) })
	if i < 0 {
		return f, errors.New("cot does not remember this change")
	}
	if err := change.Undo(m.Fixed[i].Receipt); err != nil {
		return f, err
	}
	m.Fixed = slices.Delete(m.Fixed, i, i+1)
	f.Fixed, f.SeenSince = time.Time{}, 0
	return f, a.memory.Save(m)
}
