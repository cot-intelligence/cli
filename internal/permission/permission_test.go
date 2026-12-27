package permission_test

import (
	"testing"

	"github.com/cot-intelligence/cli/internal/permission"
	"github.com/cot-intelligence/cli/internal/session"
)

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		rule, target string
		op           session.Op
		want         bool
	}{
		{"Bash(git *push* --force)", "cd app && git push --force", session.OpRun, true},
		{"Bash(git *push* --force)", "git push --force-with-lease", session.OpRun, false},
		{`Bash(rm -* \*)`, "rm -rf *", session.OpRun, true},
		{`Bash(rm -* \*)`, "rm -rf dist", session.OpRun, false},
		{"Bash(git push*)", "echo 'git push'", session.OpRun, false},
		{"Read(**/.env)", "/w/app/.env", session.OpRead, true},
		{"Read(**/.env)", "/w/app/.env.example", session.OpRead, false},
		{"Read(~/.aws/credentials)", "grep key ~/.aws/credentials", session.OpRun, true},
		{"Read(~/.ssh/id_*)", "/Users/me/.ssh/id_ed25519", session.OpRead, true},
		{"Read(src/**)", "/w/src/a/b.go", session.OpRead, true},
		{"Read(**/.env)", "/w/app/.env", session.OpEdit, false},
		{"WebFetch(domain:x.dev)", "x.dev", session.OpOther, false},
	} {
		if got := permission.Matches(tt.rule, &session.Call{Op: tt.op, Target: tt.target}); got != tt.want {
			t.Errorf("%s on %s = %v", tt.rule, tt.target, got)
		}
	}
	if permission.Known("WebFetch(domain:x.dev)") || !permission.Known("Read(**/.env)") {
		t.Error("Known is wrong")
	}
}
