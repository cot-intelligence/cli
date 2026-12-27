package behavior

import (
	"testing"

	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
)

// TestBuiltInFixesCanBeMade looks inside, since only some fixes show at a time.
func TestBuiltInFixesCanBeMade(t *testing.T) {
	for _, d := range detectors {
		if d.fix != nil {
			if err := change.Check(*d.fix); err != nil {
				t.Errorf("%s: %v", d.id, err)
			}
		}
	}
	all := tally{}
	for _, r := range riskRules {
		all[r.risk] = 1
	}
	for _, fix := range []*finding.Fix{askBefore(all), askBefore(tally{"something else": 1}), asCommand("Run the tests, please!"), asCommand("überprüfe")} {
		if err := change.Check(*fix); err != nil {
			t.Errorf("%+v: %v", fix, err)
		}
	}
}
