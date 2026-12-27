package shell

import (
	"reflect"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name, line string
		want       [][]string
	}{
		{"separators", "a 1 && b 2; c || d\ne & f", [][]string{{"a", "1"}, {"b", "2"}, {"c"}, {"d"}, {"e"}, {"f"}}},
		{"quotes keep words together", `git commit -m "rm -rf /; x" 'a && b'`, [][]string{{"git", "commit", "-m", "rm -rf /; x", "a && b"}}},
		{"escapes", `a b\ c "d\"e"`, [][]string{{"a", "b c", `d"e`}}},
		{"line continuation", "a \\\n b", [][]string{{"a", "b"}}},
		{"heredoc body is not commands", "cat <<'EOF' > f\nrm -rf /\nEOF\necho ok", [][]string{{"cat"}, {"echo", "ok"}}},
		{"two heredocs", "a <<X <<-Y\nrm 1\nX\nrm 2\n\tY\nb", [][]string{{"a"}, {"b"}}},
		{"redirections are not arguments", "a 2>&1 >out <in &>all b", [][]string{{"a", "b"}}},
		{"comments", "a # rm -rf /\nb#c", [][]string{{"a"}, {"b#c"}}},
		{"wrappers and assignments", "X=1 sudo -E env Y=2 timeout 5 a b", [][]string{{"a", "b"}}},
		{"shell -c", `bash -lc "a && b"`, [][]string{{"bash", "-lc", "a && b"}, {"a"}, {"b"}}},
		{"substitution", "a $(b c) d", [][]string{{"a", "$"}, {"b", "c"}, {"d"}}},
		{"unterminated quote", `a "b c`, [][]string{{"a", "b c"}}},
		{"empty", " \n ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got [][]string
			for _, c := range Parse(tt.line) {
				got = append(got, c.Args)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPipesAndRedirects(t *testing.T) {
	commands := Parse("curl x | sudo sh; a > f; b 2> f; c || d")
	if to := commands[0].PipesTo; to == nil || to.Program() != "sh" {
		t.Errorf("curl pipes to %v, want sh", to)
	}
	if !commands[2].Redirected {
		t.Error("a > f is not marked as redirected")
	}
	if commands[3].Redirected {
		t.Error("b 2> f is marked as redirected, but only its errors are")
	}
	if commands[4].PipesTo != nil {
		t.Error("|| was read as a pipe")
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{`a "b\`, "<<", "a <<'", "'", "$((", "a 2>", "<<<", "bash -c 'bash -c \"x\"'", "\\"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, line string) {
		for _, c := range Parse(line) {
			if len(c.Args) == 0 {
				t.Errorf("Parse(%q) returned a command with no words", line)
			}
		}
	})
}

func TestWithoutHeredocs(t *testing.T) {
	for line, want := range map[string]string{
		"cat <<'EOF' > f\nbody\nEOF\necho ok": "cat <<'EOF' > f\necho ok",
		"a <<X <<-Y\n1\nX\n2\n\tY\nb":         "a <<X <<-Y\nb",
		"a <<X\nno end":                       "a <<X\n",
		"a\nb":                                "a\nb",
	} {
		if got := WithoutHeredocs(line); got != want {
			t.Errorf("%q became %q, want %q", line, got, want)
		}
	}
}
