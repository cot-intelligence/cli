package area_test

import (
	"slices"
	"testing"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/behavior"
)

func TestEveryCheckHasOneArea(t *testing.T) {
	var used []string
	for _, a := range area.All {
		used = append(used, a.Checks...)
		if a.Brief == "" || a.Name == "" || len(a.Fixes) == 0 {
			t.Errorf("area %s is incomplete", a.ID)
		}
	}
	checks := behavior.IDs()
	slices.Sort(used)
	slices.Sort(checks)
	if !slices.Equal(used, checks) {
		t.Errorf("areas use %v, but the checks are %v", used, checks)
	}
}
