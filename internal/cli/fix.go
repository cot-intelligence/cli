package cli

import (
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

func (a *app) openScreen(out io.Writer, r *analysis.Report, m *memory.Memory, note string) error {
	return a.browse(a.stdin, out, browse.Content{
		About: scopeName(r), Extent: extent(r), Findings: r.Findings,
		Note:  strings.TrimSpace(strings.Join([]string{note, failures(r), unreadable(r), a.aboutApp(m)}, " ")),
		Place: a.place, Open: a.openURL,
		Fix:  func(f finding.Finding) (finding.Finding, error) { return a.fix(m, f) },
		Undo: func(f finding.Finding) (finding.Finding, error) { return a.undo(m, f) },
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

func (a *app) setup() change.Setup { return change.Setup{ConfigDir: a.machine.ClaudeDir} }

// place names the file that a fix changes, as short as it is clear.
func (a *app) place(fix finding.Fix) string {
	path := a.setup().Path(fix)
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
	receipt, err := a.setup().Apply(f.ID, *f.Fix)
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
