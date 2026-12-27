// Package shell splits shell command lines into simple commands. It is a
// reader for spotting patterns, not a full shell grammar: when a command is
// too clever to follow, it should miss something rather than misreport it.
package shell

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Command is one simple command within a command line.
type Command struct {
	// Args are the words of the command with quotes removed. Wrappers such as
	// sudo and leading variable assignments are left out.
	Args []string
	// PipesTo is the command that reads this one's output, if any.
	PipesTo *Command
	// Redirected reports whether standard output goes to a file.
	Redirected bool
}

// Program returns the command's name without its directory.
func (c *Command) Program() string {
	if len(c.Args) == 0 {
		return ""
	}
	return path.Base(c.Args[0])
}

// Operands returns the arguments that are not flags.
func (c *Command) Operands() []string {
	var operands []string
	for i, arg := range c.Args {
		if i == 0 {
			continue
		}
		if arg == "--" {
			return append(operands, c.Args[i+1:]...)
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			operands = append(operands, arg)
		}
	}
	return operands
}

// Has reports whether a flag is present, either as the long name or as a
// letter in a group of short flags. Either may be empty.
func (c *Command) Has(long, short string) bool {
	for i, arg := range c.Args {
		switch {
		case i == 0:
		case arg == "--":
			return false
		case strings.HasPrefix(arg, "--"):
			if long != "" && arg == "--"+long {
				return true
			}
		case strings.HasPrefix(arg, "-"):
			if short != "" && strings.Contains(arg[1:], short) {
				return true
			}
		}
	}
	return false
}

// RunsDownload reports whether what a command fetches from another machine goes
// straight into a shell.
func (c *Command) RunsDownload() bool {
	return slices.Contains([]string{"curl", "wget"}, c.Program()) && c.PipesTo != nil &&
		IsShell(c.PipesTo.Program()) && !slices.ContainsFunc(c.Operands(), IsLocalURL)
}

// IsLocalURL reports whether an argument is a page on this machine.
func IsLocalURL(arg string) bool {
	return strings.Contains(arg, "://localhost") || strings.Contains(arg, "://127.0.0.1") || strings.Contains(arg, "://[::1]")
}

// WithoutHeredocs returns a command line without the text of its heredocs, which
// is mostly a file being written.
func WithoutHeredocs(line string) string {
	l := lexer{src: line}
	l.run()
	var b strings.Builder
	at := 0
	for _, span := range l.bodies {
		b.WriteString(line[at:span[0]])
		at = span[1]
	}
	return b.String() + line[at:]
}

// maxDepth limits how far nested `sh -c` strings are followed.
const maxDepth = 3

// Parse returns the simple commands in a command line, in order.
func Parse(line string) []*Command { return parse(line, 0) }

func parse(line string, depth int) []*Command {
	l := lexer{src: line}
	l.run()

	var commands []*Command
	for _, cmd := range l.commands {
		cmd.Args = unwrap(cmd.Args)
		if len(cmd.Args) == 0 {
			continue
		}
		commands = append(commands, cmd)
		if script, ok := inlineScript(cmd); ok && depth < maxDepth {
			commands = append(commands, parse(script, depth+1)...)
		}
	}
	return commands
}

func inlineScript(c *Command) (string, bool) {
	if !IsShell(c.Program()) || !c.Has("", "c") {
		return "", false
	}
	operands := c.Operands()
	if len(operands) == 0 {
		return "", false
	}
	return operands[0], true
}

// IsShell reports whether a program is a shell.
func IsShell(program string) bool {
	return slices.Contains([]string{"sh", "bash", "zsh", "dash"}, program)
}

var assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)

// wrappers run the command that follows them.
var wrappers = []string{"sudo", "env", "time", "nohup", "command", "exec", "nice", "rtk", "then", "do", "else", "if", "while", "!", "{"}

func unwrap(args []string) []string {
	for len(args) > 0 {
		switch {
		case assignment.MatchString(args[0]):
			args = args[1:]
		case slices.Contains(wrappers, args[0]):
			args = args[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "-") {
				args = args[1:]
			}
		case args[0] == "timeout" && len(args) > 2:
			args = args[2:]
		default:
			return args
		}
	}
	return nil
}

type lexer struct {
	src      string
	pos      int
	word     strings.Builder
	inWord   bool
	current  *Command
	commands []*Command
	heredocs []string
	// bodies are where the texts of heredocs start and end.
	bodies [][2]int
	// skipWord discards the next word, which is a redirection target.
	skipWord bool
}

func (l *lexer) run() {
	l.current = &Command{}
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\\' && l.pos+1 < len(l.src):
			if l.src[l.pos+1] != '\n' {
				l.add(l.src[l.pos+1 : l.pos+2])
			}
			l.pos += 2
		case c == '\'':
			end := strings.IndexByte(l.src[l.pos+1:], '\'')
			if end < 0 {
				end = len(l.src) - l.pos - 1
			}
			l.add(l.src[l.pos+1 : l.pos+1+end])
			l.pos += end + 2
		case c == '"':
			l.doubleQuoted()
		case c == '#' && !l.inWord:
			if end := strings.IndexByte(l.src[l.pos:], '\n'); end >= 0 {
				l.pos += end
			} else {
				l.pos = len(l.src)
			}
		case c == ' ' || c == '\t' || c == '\r':
			l.endWord()
			l.pos++
		case c == '<' || c == '>':
			l.redirect(c)
		case c == '\n':
			l.endCommand(false)
			l.pos++
			l.skipHeredocs()
		case c == '&' && strings.HasPrefix(l.src[l.pos:], "&>"):
			l.endWord()
			l.pos++
		case c == '|' && !strings.HasPrefix(l.src[l.pos:], "||"):
			l.endCommand(true)
			l.pos++
		case strings.IndexByte(";&|()`", c) >= 0:
			l.endCommand(false)
			l.pos++
		default:
			l.add(l.src[l.pos : l.pos+1])
			l.pos++
		}
	}
	l.endCommand(false)
}

func (l *lexer) add(s string) {
	l.word.WriteString(s)
	l.inWord = true
}

func (l *lexer) doubleQuoted() {
	l.pos++
	l.inWord = true
	for l.pos < len(l.src) && l.src[l.pos] != '"' {
		if l.src[l.pos] == '\\' && l.pos+1 < len(l.src) {
			l.pos++
		}
		l.word.WriteByte(l.src[l.pos])
		l.pos++
	}
	l.pos++
}

func (l *lexer) redirect(c byte) {
	// A number right before the operator is a file descriptor, not a word.
	fd := l.word.String()
	if l.inWord && strings.Trim(fd, "0123456789") == "" {
		l.word.Reset()
		l.inWord = false
	} else {
		fd = ""
	}
	l.endWord()

	rest := l.src[l.pos:]
	switch {
	case strings.HasPrefix(rest, "<<<"):
		l.pos += 3
		l.skipWord = true
	case strings.HasPrefix(rest, "<<"):
		l.pos += 2
		l.heredoc()
	default:
		for l.pos < len(l.src) && strings.IndexByte("<>&|", l.src[l.pos]) >= 0 {
			l.pos++
		}
		if c == '>' && fd != "2" {
			l.current.Redirected = true
		}
		l.skipWord = true
	}
}

func (l *lexer) heredoc() {
	rest := strings.TrimLeft(strings.TrimPrefix(l.src[l.pos:], "-"), " \t")
	l.pos = len(l.src) - len(rest)
	end := strings.IndexAny(rest, " \t\n;|&<>)")
	if end < 0 {
		end = len(rest)
	}
	l.heredocs = append(l.heredocs, strings.Trim(rest[:end], `'"\`))
	l.pos += end
}

func (l *lexer) skipHeredocs() {
	if len(l.heredocs) == 0 {
		return
	}
	start := l.pos
	for _, delimiter := range l.heredocs {
		for l.pos < len(l.src) {
			line, _, _ := strings.Cut(l.src[l.pos:], "\n")
			l.pos = min(l.pos+len(line)+1, len(l.src))
			if strings.TrimSpace(line) == delimiter {
				break
			}
		}
	}
	l.heredocs = nil
	l.bodies = append(l.bodies, [2]int{start, l.pos})
}

func (l *lexer) endWord() {
	if !l.inWord {
		return
	}
	if l.skipWord {
		l.skipWord = false
	} else {
		l.current.Args = append(l.current.Args, l.word.String())
	}
	l.word.Reset()
	l.inWord = false
}

func (l *lexer) endCommand(piped bool) {
	l.endWord()
	l.skipWord = false
	next := &Command{}
	if len(l.current.Args) > 0 {
		l.commands = append(l.commands, l.current)
		if piped {
			l.current.PipesTo = next
		}
	}
	l.current = next
}
