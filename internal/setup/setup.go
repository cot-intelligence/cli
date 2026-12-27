// Package setup reads what a person has installed for their agents.
package setup

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Skill is an installed skill.
type Skill struct {
	Name string
	Path string
	// Description is shown to the agent in every session.
	Description string
}

// ClaudeSkills lists the personal skills in a Claude Code config directory.
// Skills that come with a project or a plugin are not included.
func ClaudeSkills(configDir string) ([]Skill, error) {
	return skillsIn(filepath.Join(configDir, "skills"))
}

func skillsIn(root string) ([]Skill, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var skills []Skill
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name(), "SKILL.md")
		name, description, err := frontMatter(path)
		if err != nil {
			// Not a skill, or one the agent could not read either.
			continue
		}
		if name == "" {
			name = entry.Name()
		}
		skills = append(skills, Skill{Name: name, Path: path, Description: description})
	}
	return skills, nil
}

// frontMatter reads the name and description from a skill's YAML header. It
// understands plain, quoted and indented block values, which is what skills use.
func frontMatter(path string) (name, description string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = file.Close() }()

	fields := map[string]string{}
	key := ""
	scanner := bufio.NewScanner(file)
	for first := true; scanner.Scan(); first = false {
		line := scanner.Text()
		if first {
			if strings.TrimSpace(line) != "---" {
				return "", "", nil
			}
			continue
		}
		if strings.TrimSpace(line) == "---" {
			break
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			fields[key] = strings.TrimSpace(fields[key] + " " + strings.TrimSpace(line))
			continue
		}
		var value string
		key, value, _ = strings.Cut(line, ":")
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
			value = ""
		}
		fields[key] = strings.Trim(value, `"'`)
	}
	return fields["name"], fields["description"], scanner.Err()
}
