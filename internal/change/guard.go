package change

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tidwall/gjson"

	"github.com/cot-intelligence/cli/internal/guard"
)

// Hook is a hook that was added.
type Hook struct {
	Event string `json:"event"`
	// Group is the hook as it is in the settings.
	Group json.RawMessage `json:"group"`
}

const (
	hooks       = "hooks"
	outputLimit = "bashOutputMaxChars"
	// oldLimit is an older way to set the same. The setting would overrule it.
	oldLimit = "env.BASH_MAX_OUTPUT_LENGTH"
	// hookSeconds is far more than a guard takes.
	hookSeconds = 10
)

var errSet = errors.New("it is set already")

// addGuard adds a guard to settings that are known to be a JSON object.
func addGuard(text string, g *guard.Guard, program string) (Settings, string, error) {
	var added Settings
	e := editor{text: text}
	if g.Event == "" {
		if gjson.Get(text, outputLimit).Exists() || gjson.Get(text, oldLimit).Exists() {
			return added, "", errSet
		}
		added.OutputLimit = g.OutputLimit
		e.set(outputLimit, g.OutputLimit)
		return added, tidy(text, e.text), e.err
	}

	command, err := guardCommand(g.Name, program)
	if err != nil {
		return added, "", err
	}
	path := hooks + "." + g.Event
	if all := gjson.Get(text, hooks); all.Exists() && !all.IsObject() {
		return added, "", errors.New("its hooks are not an object, so cot leaves it alone")
	}
	groups := gjson.Get(text, path)
	if groups.Exists() && !groups.IsArray() {
		return added, "", errors.New("its hooks are not a list, so cot leaves it alone")
	}
	for _, c := range groups.Get("#.hooks.#.command|@flatten").Array() {
		if strings.HasSuffix(c.String(), " guard "+g.Name) {
			return added, "", errSet
		}
	}
	group := struct {
		Matcher string `json:"matcher"`
		Hooks   []any  `json:"hooks"`
	}{g.Matcher, []any{struct {
		Type    string `json:"type"`
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}{"command", command, hookSeconds}}}
	e.set(path+".-1", group)
	if e.err != nil {
		return added, "", e.err
	}
	list := gjson.Get(e.text, path).Array()
	added.Hook = &Hook{Event: g.Event, Group: json.RawMessage(list[len(list)-1].Raw)}
	return added, tidy(text, e.text), nil
}

// guardCommand is what Claude Code runs. It does nothing once cot is gone, so
// that removing cot does not leave an error behind for every command.
func guardCommand(name, program string) (string, error) {
	if !filepath.IsAbs(program) || strings.ContainsAny(program, "'\r\n") {
		return "", errors.New("cot cannot tell where it is installed")
	}
	quoted := "'" + filepath.ToSlash(program) + "'"
	return "[ ! -x " + quoted + " ] || " + quoted + " guard " + name, nil
}

// removeGuard takes out what was added, unless the person changed it since.
func (e *editor) removeGuard(added Settings) {
	if n := added.OutputLimit; n != 0 && gjson.Get(e.text, outputLimit).Raw == strconv.Itoa(n) {
		e.remove(outputLimit)
	}
	if added.Hook == nil {
		return
	}
	path := hooks + "." + added.Hook.Event
	groups := gjson.Get(e.text, path).Array()
	i := slices.IndexFunc(groups, func(g gjson.Result) bool {
		return compact([]byte(g.Raw)) == compact(added.Hook.Group)
	})
	if i < 0 {
		return
	}
	if len(groups) > 1 {
		e.remove(path + "." + strconv.Itoa(i))
		return
	}
	e.remove(path)
	if len(gjson.Get(e.text, hooks).Map()) == 0 {
		e.remove(hooks)
	}
}

func compact(data []byte) string {
	var b bytes.Buffer
	if json.Compact(&b, data) != nil {
		return string(data)
	}
	return b.String()
}
