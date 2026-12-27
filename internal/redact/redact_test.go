package redact

import (
	"strings"
	"testing"
)

func TestTextHidesSecrets(t *testing.T) {
	// Built from parts so that secret scanners do not flag this file.
	filler := strings.Repeat("a1B2", 8)
	tests := []struct{ name, before, secret, after string }{
		{"provider key", "use ", "sk-" + "ant-" + filler, " now"},
		{"github token", "", "ghp_" + filler, ""},
		{"aws key id", "id ", "AKIA" + "ABCDEFGHIJKLMNOP", ""},
		{"azure client secret", "grep '", "~Ab8" + "Q~" + filler, "' notes.txt"},
		{"assignment", "export DB_PASSWORD=", "hunter2", " && run"},
		{"quoted assignment", `api_key: "`, "with some spaces", `"`},
		{"flag", "login --token ", "abc123", " --verbose"},
		{"header", "Authorization: Bearer ", filler, ""},
		{"url", "postgres://user:", "hunter2", "@db/x"},
		{"private key", "", "-----BEGIN RSA " + "PRIVATE KEY-----\n" + filler + "\n-----END RSA " + "PRIVATE KEY-----", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Text(tt.before + tt.secret + tt.after)
			if strings.Contains(got, tt.secret) || !strings.Contains(got, mask) {
				t.Errorf("secret not hidden: %q", got)
			}
		})
	}
}

func TestTextKeepsOrdinaryText(t *testing.T) {
	for _, s := range []string{"go test ./...", "git commit -m 'fix token refresh'", "https://example.com/a?b=c", "about 1,200 tokens: ls"} {
		if got := Text(s); got != s {
			t.Errorf("Text(%q) = %q", s, got)
		}
	}
}

func TestTextRemovesTerminalControls(t *testing.T) {
	if got := Text("a\x1b[31mb\x07\u202ec\td\ne"); got != "a[31mbc d\ne" {
		t.Errorf("got %q", got)
	}
}

func TestLineHidesBeforeCutting(t *testing.T) {
	got := Line("token="+strings.Repeat("x", 50)+" tail", 12)
	if strings.Contains(got, "x") || len([]rune(got)) != 12 {
		t.Errorf("got %q", got)
	}
}
