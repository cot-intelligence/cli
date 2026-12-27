package opencode

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// OpenCode saves what a slash command stands for, not that it was one. Without
// comparing, each use would look as if the person typed all of it again.

// custom is a command that the person made.
type custom struct {
	name string
	text *regexp.Regexp
}

// maxCommand is far more than anyone writes in a command.
const maxCommand = 64 << 10

// commandsIn reads the commands in a config directory, of which only a few have any.
func commandsIn(configDir string) []custom {
	var list []custom
	for _, folder := range []string{"commands", "command"} {
		root := filepath.Join(configDir, folder)
		var paths []string
		_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && filepath.Ext(path) == ".md" {
				paths = append(paths, path)
			}
			return nil
		})
		for _, path := range paths {
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxCommand {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				continue
			}
			if text := template(string(data)); text != nil {
				list = append(list, custom{strings.TrimSuffix(filepath.ToSlash(rel), ".md"), text})
			}
		}
	}
	return list
}

var (
	header = regexp.MustCompile(`(?s)^\s*---\r?\n.*?\n---[^\S\n]*(?:\n|$)`)
	// filledIn is what OpenCode replaces: arguments, and the output of a command.
	filledIn = regexp.MustCompile("\\$ARGUMENTS|\\$[0-9]+|!`[^`]*`")
	word     = regexp.MustCompile(`[\pL\pN]+`)
)

// template returns what matches any use of a command, or nil if it has too few
// words of its own to be told from other messages.
func template(file string) *regexp.Regexp {
	const enough = 3
	text := strings.TrimSpace(header.ReplaceAllString(file, ""))
	fixed := filledIn.Split(text, -1)
	if len(word.FindAllString(strings.Join(fixed, " "), enough)) < enough {
		return nil
	}
	for i := range fixed {
		fixed[i] = regexp.QuoteMeta(fixed[i])
	}
	pattern := strings.Join(fixed, `.*`)
	if len(fixed) == 1 {
		pattern += `(?:\n\n.*)?` // arguments go to the end
	}
	return regexp.MustCompile(`(?s)^` + pattern + `$`)
}
