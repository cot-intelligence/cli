package behavior_test

import (
	"testing"

	"github.com/cot-intelligence/cli/internal/session"
)

func TestSecretRead(t *testing.T) {
	shown := []string{
		"cat .env", "cd app && head -5 config/.env.local", "cat .env | head", "grep KEY .env",
		"bash -c 'cat ~/.aws/credentials'", "cat ~/.ssh/id_ed25519",
	}
	hidden := []string{
		"cat .env.example", "cat .env | wc -l", "cat .env > backup", "grep -c KEY .env", "grep .env .gitignore",
		"ls -la .env", "source .env", "awk -F= '{print $1}' .env", "sed 's/=.*/=x/' .env", "cat id_ed25519.pub",
		"echo 'cat .env'", "cat <<EOF\ncat .env\nEOF",
	}
	for _, c := range shown {
		if len(seen("secret-read", ran(c))) != 1 {
			t.Errorf("missed: %s", c)
		}
	}
	for _, c := range hidden {
		if got := seen("secret-read", ran(c)); len(got) != 0 {
			t.Errorf("false alarm on %s: %v", c, got)
		}
	}
	if len(seen("secret-read", call(session.OpRead, "/app/.env", session.Succeeded))) != 1 {
		t.Error("missed a file read")
	}
	if len(seen("secret-read", call(session.OpRead, "/app/.env", session.Blocked))) != 0 {
		t.Error("reported a read that was blocked")
	}
}
