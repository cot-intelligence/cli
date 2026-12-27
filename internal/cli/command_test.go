package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/cot-intelligence/cli/internal/browse"
)

const (
	usageApp   = "#!/bin/sh\necho Usage: >&2\nexit 1\n"
	openingApp = "#!/bin/sh\necho cot 1.0.0\n"
)

// withApp sets up a person who has the full app, whose cot comes first.
func withApp(t *testing.T, app string) (m *machine, home string, shown func() browse.Content) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the app has no command there")
	}
	m = newMachine(t)
	m.addSession("a", m.project, now, "ls", 1)
	home = t.TempDir()
	m.app.appCommand = filepath.Join(home, ".cot", "bin", "cot")
	writeProgram(t, m.app.appCommand, app)
	writeProgram(t, filepath.Join(home, "bin", "cot-cli"), openingApp)
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("PATH", strings.Join([]string{filepath.Dir(m.app.appCommand), filepath.Join(home, "bin"), "/usr/bin", "/bin"}, ":"))
	var content browse.Content
	m.app.interactive = true
	m.app.browse = func(_ io.Reader, _ io.Writer, c browse.Content) error { content = c; return nil }
	return m, home, func() browse.Content {
		m.mustRun("--no-ai")
		return content
	}
}

func writeProgram(t *testing.T, path, script string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil { //nolint:gosec // it must be possible to run it
		t.Fatal(err)
	}
}

func offersCommand(c browse.Content) bool {
	return len(c.Findings) > 0 && c.Findings[0].ID == commandID && c.Findings[0].Fixed.IsZero()
}

func TestMakeCotOpenThis(t *testing.T) {
	_, home, shown := withApp(t, usageApp)
	rc := filepath.Join(home, ".zshrc")
	const own = "export EDITOR=vi\n"
	if err := os.WriteFile(rc, []byte(own), 0o600); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		data, err := os.ReadFile(rc)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	c := shown()
	if !offersCommand(c) {
		t.Fatalf("not offered: %+v", c.Findings)
	}
	if got := c.Place(*c.Findings[0].Fix); got != "~/.zshrc" {
		t.Errorf("place = %q", got)
	}
	if _, err := c.Fix(c.Findings[0]); err != nil {
		t.Fatal(err)
	}
	if got := read(); !strings.HasPrefix(got, own) || !strings.HasSuffix(got, "\nalias cot=cot-cli\n") {
		t.Errorf("file = %q", got)
	}

	c = shown()
	if offersCommand(c) || len(c.Findings) == 0 || c.Findings[0].ID != commandID {
		t.Fatalf("a later run must show it as fixed, once: %+v", c.Findings)
	}
	if _, err := c.Undo(c.Findings[0]); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != own {
		t.Errorf("after undo: %q", got)
	}
	c = shown()
	if !offersCommand(c) {
		t.Error("it must be offered again after an undo")
	}
	if err := c.Hide(commandID, true); err != nil {
		t.Fatal(err)
	}
	if offersCommand(shown()) {
		t.Error("offered after it was hidden")
	}
}

func TestTheRightShellFile(t *testing.T) {
	_, home, shown := withApp(t, usageApp)
	bash := "~/.bashrc"
	if runtime.GOOS == "darwin" {
		bash = "~/.bash_profile"
	}
	for shell, want := range map[string]string{
		"/bin/zsh": "~/.zshrc", "/opt/homebrew/bin/bash": bash, "/usr/bin/fish": "~/.config/fish/config.fish",
	} {
		t.Setenv("SHELL", shell)
		if c := shown(); !offersCommand(c) || c.Place(*c.Findings[0].Fix) != want {
			t.Errorf("%s: %+v", shell, c.Findings)
		}
	}
	t.Setenv("SHELL", "/bin/zsh")
	t.Setenv("ZDOTDIR", filepath.Join(home, "zsh"))
	if c := shown(); !offersCommand(c) || c.Place(*c.Findings[0].Fix) != "~/zsh/.zshrc" {
		t.Errorf("ZDOTDIR: %+v", c.Findings)
	}
}

func TestCotIsLeftAlone(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, m *machine, home string){
		"the app opens the CLI itself": func(t *testing.T, m *machine, _ string) { writeProgram(t, m.app.appCommand, openingApp) },
		"the CLI comes first": func(t *testing.T, _ *machine, home string) {
			writeProgram(t, filepath.Join(home, "first", "cot"), openingApp)
			t.Setenv("PATH", filepath.Join(home, "first")+":"+os.Getenv("PATH"))
		},
		"there is no app":  func(_ *testing.T, m *machine, home string) { m.app.appCommand = filepath.Join(home, "none") },
		"an unknown shell": func(t *testing.T, _ *machine, _ string) { t.Setenv("SHELL", "/bin/tcsh") },
		"an alias of their own": func(t *testing.T, _ *machine, home string) {
			if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("  alias cot='make me'\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"a function of their own": func(t *testing.T, _ *machine, home string) {
			if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("cot() { echo; }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, home, shown := withApp(t, usageApp)
			change(t, m, home)
			if offersCommand(shown()) {
				t.Error("offered")
			}
		})
	}
}
