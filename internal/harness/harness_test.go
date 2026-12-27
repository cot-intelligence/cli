package harness

import (
	"slices"
	"testing"
)

func TestEveryHarnessIsComplete(t *testing.T) {
	ids := map[string]bool{}
	for _, h := range All(t.TempDir()) {
		if h.ID == "" || ids[h.ID] || h.Name != h.Source.Name() || h.Name != h.Target("").Name() {
			t.Errorf("%s: its names do not fit together", h.Name)
		}
		if h.Program == "" || h.AtOnce < 1 || h.Docs == nil || h.Models == nil || h.Provider == nil || h.Runner == nil {
			t.Errorf("%s: something is missing", h.Name)
		}
		ids[h.ID] = true
	}
}

func TestLastingFirst(t *testing.T) {
	for _, tt := range []struct{ used, want []string }{
		{nil, nil},
		{[]string{"acme/big", "opencode-go/glm-5.3"}, []string{"acme/big", "opencode-go/glm-5.3"}},
		{[]string{"opencode-go/glm-5.4", "opencode-go/glm-5.3"}, []string{"opencode-go/glm-5.3", "opencode-go/glm-5.4"}},
		{[]string{"opencode-go/glm-5.4"}, []string{"opencode-go/glm-5.4"}},
	} {
		if got := lastingFirst(tt.used); !slices.Equal(got, tt.want) {
			t.Errorf("%q: got %q", tt.used, got)
		}
	}
}
