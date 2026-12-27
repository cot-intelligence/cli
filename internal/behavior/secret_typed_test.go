package behavior_test

import (
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
)

func TestSecretTyped(t *testing.T) {
	// Built from parts so that secret scanners do not flag this file.
	token := "ghp_" + "q7Rz2LmX9v" + "Kd4TnB8sWj" + "H3cYp6GfQe1u"
	for _, c := range []string{"curl -H 'Authorization: Bearer " + token + "' https://x.dev", "grep -n " + token + " notes.txt"} {
		got := seen("secret-typed", ran(c))
		if len(got) != 1 || strings.Contains(got[0], token) {
			t.Errorf("%s: got %q, want it reported without the secret", c, got)
		}
	}
	for _, e := range []session.Event{
		ran(`curl -H "Authorization: Bearer $TOKEN" https://x.dev`),
		ran("grep -rn ghp_ ."),
		ran("cat > a_test.go <<EOF\n" + token + "\nEOF"),
		ran("echo ghp_" + "abcdefGHIJKLmnopqrSTUVWX123456"),
		ran("PASSWORD=test go test ./..."),
		call(session.OpRead, "/tmp/"+token, session.Succeeded),
	} {
		if got := seen("secret-typed", e); len(got) != 0 {
			t.Errorf("false alarm on %s: %q", e.Call.Target, got)
		}
	}
	if len(seen("secret-typed", call(session.OpRun, "echo "+token, session.Blocked))) != 1 {
		t.Error("a blocked command still put the secret into the conversation")
	}
	if f := find("secret-typed", many(1, ran("echo "+token))).Fix; f == nil || f.Kind != finding.Guard || f.Name != "secret-in-command" {
		t.Errorf("fix = %+v", f)
	}
}
