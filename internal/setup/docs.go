package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/jsonc"

	"github.com/cot-intelligence/cli/internal/permission"
	"github.com/cot-intelligence/cli/internal/session"
)

// Doc is one part of how a person has set up their agent, as text.
type Doc struct {
	// Name is unique, such as "global/CLAUDE.md" or "shop/AGENTS.md".
	Name string
	// Path is the file it came from, or the folder for a listing.
	Path string
	Text string
	// Agent is the one it is for, or empty if several read it.
	Agent string
}

// Claude is where Claude Code keeps a person's setup.
type Claude struct {
	// ConfigDir is usually ~/.claude.
	ConfigDir string
	// StateFile is usually ~/.claude.json. It lists MCP servers.
	StateFile string
}

// Docs reads the global setup and that of each project directory. A file that
// is missing or cannot be read is left out: most people have only a few.
func (c Claude) Docs(projects []string) []Doc {
	d := docs{names: map[string]bool{}}
	d.instructions("global", c.ConfigDir, "CLAUDE.md")
	d.settings("global/settings", filepath.Join(c.ConfigDir, "settings.json"))
	d.skills("global/skills", filepath.Join(c.ConfigDir, "skills"))
	d.markdown("global/commands", filepath.Join(c.ConfigDir, "commands"))
	d.markdown("global/agents", filepath.Join(c.ConfigDir, "agents"))
	d.plugins("global/plugins", filepath.Join(c.ConfigDir, "plugins", "installed_plugins.json"))
	d.servers("global/mcp-servers", c.StateFile)

	for _, dir := range projects {
		if within := filepath.Join(dir, ".claude"); within == filepath.Clean(c.ConfigDir) {
			continue
		}
		name := d.unique(filepath.Base(dir))
		d.instructions(name, dir, "CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", filepath.Join(".claude", "CLAUDE.md"))
		d.settings(name+"/settings", filepath.Join(dir, ".claude", "settings.json"))
		d.settings(name+"/settings.local", filepath.Join(dir, ".claude", "settings.local.json"))
		d.skills(name+"/skills", filepath.Join(dir, ".claude", "skills"))
		d.markdown(name+"/commands", filepath.Join(dir, ".claude", "commands"))
		d.servers(name+"/mcp-servers", filepath.Join(dir, ".mcp.json"))
	}
	for i, doc := range d.list {
		// OpenCode reads a project's instructions too.
		if filepath.Ext(doc.Path) != ".md" || strings.HasPrefix(doc.Name, "global/") {
			d.list[i].Agent = session.ClaudeCode
		}
	}
	return d.list
}

type docs struct {
	list  []Doc
	names map[string]bool
}

func (d *docs) unique(base string) string {
	name := base
	for n := 2; d.names[name] || name == "global"; n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	d.names[name] = true
	return name
}

func (d *docs) add(name, path, text string) {
	if text = strings.TrimSpace(text); text != "" {
		d.list = append(d.list, Doc{Name: name, Path: path, Text: text})
	}
}

// maxDoc is far beyond any instruction file that an agent could follow.
const maxDoc = 256 << 10

func readDoc(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxDoc {
		return "", false
	}
	data, err := os.ReadFile(path)
	return string(data), err == nil
}

// instructions adds instruction files, and the files they import with @path.
func (d *docs) instructions(owner, dir string, files ...string) {
	for _, file := range files {
		path := filepath.Join(dir, file)
		text, ok := readDoc(path)
		if !ok {
			continue
		}
		d.add(owner+"/"+filepath.ToSlash(file), path, text)
		for line := range strings.SplitSeq(text, "\n") {
			target, ok := strings.CutPrefix(strings.TrimSpace(line), "@")
			if !ok || strings.ContainsAny(target, " \t") || filepath.Ext(target) != ".md" || !filepath.IsLocal(target) {
				continue
			}
			imported := filepath.Join(filepath.Dir(path), target)
			if text, ok := readDoc(imported); ok {
				d.add(owner+"/"+target, imported, text)
			}
		}
	}
}

// settings describes a settings file. It names environment variables without
// their values, which are often secrets.
func (d *docs) settings(name, path string) {
	var s struct {
		Model       string `json:"model"`
		Permissions struct {
			DefaultMode string   `json:"defaultMode"`
			Allow       []string `json:"allow"`
			Ask         []string `json:"ask"`
			Deny        []string `json:"deny"`
		} `json:"permissions"`
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
		Env     map[string]any  `json:"env"`
		Plugins map[string]bool `json:"enabledPlugins"`
	}
	if !readJSON(path, &s) {
		return
	}
	var b strings.Builder
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s: %s\n", label, value)
		}
	}
	line("model", s.Model)
	line("permission mode", s.Permissions.DefaultMode)
	for _, rules := range []struct {
		label string
		list  []string
	}{{"allow", s.Permissions.Allow}, {"ask", s.Permissions.Ask}, {"deny", s.Permissions.Deny}} {
		for _, rule := range rules.list {
			line(rules.label, rule)
		}
	}
	for _, event := range slices.Sorted(maps.Keys(s.Hooks)) {
		for _, group := range s.Hooks[event] {
			for _, hook := range group.Hooks {
				line("hook "+strings.TrimSpace(event+" "+group.Matcher), hook.Command)
			}
		}
	}
	line("environment variables", strings.Join(slices.Sorted(maps.Keys(s.Env)), ", "))
	for _, plugin := range slices.Sorted(maps.Keys(s.Plugins)) {
		line("plugin", fmt.Sprintf("%s enabled=%t", plugin, s.Plugins[plugin]))
	}
	d.add(name, path, b.String())
}

func (d *docs) skills(name, dir string) {
	skills, _ := skillsIn(dir)
	var b strings.Builder
	for _, s := range skills {
		fmt.Fprintf(&b, "%s: %s\n", s.Name, s.Description)
	}
	d.add(name, dir, b.String())
}

// markdown lists the commands or agents in a folder.
func (d *docs) markdown(name, dir string) {
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		_, description, err := frontMatter(path)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err == nil {
			fmt.Fprintf(&b, "%s: %s\n", strings.TrimSuffix(filepath.ToSlash(rel), ".md"), description)
		}
		return nil
	})
	d.add(name, dir, b.String())
}

func (d *docs) plugins(name, path string) {
	var installed struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	if readJSON(path, &installed) {
		d.add(name, path, strings.Join(slices.Sorted(maps.Keys(installed.Plugins)), "\n"))
	}
}

// servers names the MCP servers in a file. Their arguments and environment can
// hold keys, so those stay out.
func (d *docs) servers(name, path string) {
	var config struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if readJSON(path, &config) {
		d.add(name, path, strings.Join(slices.Sorted(maps.Keys(config.Servers)), "\n"))
	}
}

func readJSON(path string, v any) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	err = json.Unmarshal(data, v)
	// A field of another type only loses that field.
	var wrongType *json.UnmarshalTypeError
	return err == nil || errors.As(err, &wrongType)
}

// OpenCodeDocs reads the global setup of OpenCode and that of each project
// directory. What OpenCode shares with Claude Code is not repeated.
func OpenCodeDocs(configDir string, projects []string) []Doc {
	d := docs{names: map[string]bool{}}
	d.instructions("global/opencode", configDir, "AGENTS.md")
	d.openCode("global/opencode", configDir, configDir)
	for _, dir := range projects {
		name := d.unique(filepath.Base(dir)) + "/opencode"
		d.openCode(name+"/project", dir, "")
		d.openCode(name, filepath.Join(dir, ".opencode"), filepath.Join(dir, ".opencode"))
	}
	for i := range d.list {
		d.list[i].Agent = session.OpenCode
	}
	return d.list
}

// openCode adds the config in one directory, and the folders in another, if any.
func (d *docs) openCode(name, configDir, folders string) {
	for _, file := range []string{"opencode.json", "opencode.jsonc"} {
		path := filepath.Join(configDir, file)
		text, ok := readDoc(path)
		if !ok {
			continue
		}
		config := string(jsonc.ToJSON([]byte(text)))
		var b strings.Builder
		if model := gjson.Get(config, "model"); model.Type == gjson.String {
			fmt.Fprintf(&b, "model: %s\n", model.String())
		}
		for _, r := range append(permission.OldRules(config), permission.Rules(config)...) {
			fmt.Fprintf(&b, "%s: %s %s\n", r.Effect, r.Action, r.Resource)
		}
		// Their settings can hold keys, so only the names.
		for _, server := range slices.Sorted(maps.Keys(gjson.Get(config, "mcp").Map())) {
			fmt.Fprintf(&b, "MCP server: %s\n", server)
		}
		d.add(name+"/"+file, path, b.String())
	}
	if folders != "" {
		d.skills(name+"/skills", filepath.Join(folders, "skills"))
		d.markdown(name+"/commands", filepath.Join(folders, "commands"))
		d.markdown(name+"/agents", filepath.Join(folders, "agents"))
	}
}
