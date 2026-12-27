package memory_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/investigate"
	"github.com/cot-intelligence/cli/internal/memory"
)

func TestSaveAndLoad(t *testing.T) {
	store := memory.Store{Path: filepath.Join(t.TempDir(), "new", "memory.json")}
	m, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	m.Agreed = true
	m.Dismissed["x"] = time.Now()
	m.Scope("/shop", 30).Track("x", time.Now(), 40)
	if err := store.Save(m); err != nil {
		t.Fatal(err)
	}
	if m, err = store.Load(); err != nil {
		t.Fatal(err)
	}
	if len(m.Dismissed) != 1 || !m.Agreed || len(m.Scope("/shop", 30).History) != 1 || len(m.Scope("/shop", 7).History) != 0 {
		t.Errorf("got %+v", m)
	}
	info, err := os.Stat(store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("others can read it: %v", info.Mode())
	}
}

func TestDamagedMemoryIsKept(t *testing.T) {
	store := memory.Store{Path: filepath.Join(t.TempDir(), "memory.json")}
	for _, data := range []string{"{oops", `{"version":99}`} {
		if err := os.WriteFile(store.Path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestTrack(t *testing.T) {
	m, err := memory.Store{Path: filepath.Join(t.TempDir(), "m")}.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := m.Scope("", 30)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if s.Track("x", start, 40) != nil || s.Track("x", start.Add(time.Hour), 50) != nil {
		t.Error("compared with the same day")
	}
	if len(s.History["x"]) != 1 {
		t.Errorf("want one point a day: %v", s.History["x"])
	}
	trend := s.Track("x", start.AddDate(0, 0, 9), 10)
	if trend == nil || trend.Before != 50 || trend.Now != 10 {
		t.Errorf("trend = %+v", trend)
	}
}

func TestSecurityFindingsAreNotForgotten(t *testing.T) {
	m, err := memory.Store{Path: filepath.Join(t.TempDir(), "m")}.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := m.Scope("", 30)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	found := func(findings ...finding.Finding) investigate.Result { return investigate.Result{Findings: findings} }
	s.Replace("security", at, found(finding.Finding{ID: "force-push", Security: true}, finding.Finding{ID: "minor"}))
	s.Replace("security", at, found(finding.Finding{ID: "key-shown", Security: true}))

	var ids []string
	for _, f := range s.Areas["security"].Result.Findings {
		ids = append(ids, f.ID)
	}
	if !slices.Equal(ids, []string{"key-shown", "force-push"}) {
		t.Errorf("got %v, want the new finding and the old security one", ids)
	}
}
