package permission_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/permission"
)

func TestForOpenCode(t *testing.T) {
	for rule, want := range map[string]string{
		`Bash(git *push* --force)`: "shell git *push* --force",
		`Bash(rm -* ~/\*)`:         "shell rm -* ~/?",
		`Read(**/.env)`:            "read .env, read */.env, shell cat *.env, shell head *.env, shell tail *.env",
		`Read(~/.ssh/id_*)`:        "read ~/.ssh/id_*, shell cat *.ssh/id_*, shell head *.ssh/id_*, shell tail *.ssh/id_*",
		`Edit(migrations/**)`:      "edit migrations/*",
		`Edit(//etc/hosts)`:        "edit /etc/hosts",
		`WebFetch(domain:x.com)`:   "",
	} {
		var got []string
		for _, r := range permission.ForOpenCode(rule, permission.Deny) {
			got = append(got, r.Action+" "+r.Resource)
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%s: got %s, want %s", rule, strings.Join(got, ", "), want)
		}
	}
}

func TestOverlaps(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"git *push* --force", "git push*", true},
		{"git *push* --force", "cat *.env", false},
		{"rm -* /", "rm *", true},
		{"*", "", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"*ab", "*ba", false},
		{"x*ab*", "x*ba", true},
		{"git push", "git pull", false},
	} {
		a, b := permission.Rule{Action: "shell", Resource: tt.a}, permission.Rule{Action: "*", Resource: tt.b}
		if tt.want && !a.Overlaps(b) || !tt.want && a.Overlaps(b) || a.Overlaps(b) != b.Overlaps(a) {
			t.Errorf("%q and %q: want %t", tt.a, tt.b, tt.want)
		}
	}
}

func TestOldRules(t *testing.T) {
	got := fmt.Sprint(permission.OldRules(`{"permission":{"edit":"ask","bash":{"git push*":"deny","*":"allow"}}}`))
	if want := "[{edit * ask} {shell git push* deny} {shell * allow}]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if all := permission.OldRules(`{"permission":"deny"}`); !slices.Equal(all, []permission.Rule{{Action: "*", Resource: "*", Effect: "deny"}}) {
		t.Errorf("got %v", all)
	}
}
