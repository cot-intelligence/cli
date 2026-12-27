package change

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/guard"
)

// Settings is what a change added to a settings file.
type Settings struct {
	Deny []string `json:"deny,omitempty"`
	Ask  []string `json:"ask,omitempty"`
	// Hide are skills that only load when their name is typed.
	Hide []string `json:"hide,omitempty"`
	// Hook and OutputLimit are what a guard added.
	Hook        *Hook `json:"hook,omitempty"`
	OutputLimit int   `json:"output_limit,omitempty"`
	// OpenRules and OpenLimit were added to a config of OpenCode.
	OpenRules []json.RawMessage `json:"open_rules,omitempty"`
	OpenLimit int               `json:"open_limit,omitempty"`
}

const (
	denyRules  = "permissions.deny"
	askRules   = "permissions.ask"
	skillModes = "skillOverrides"
	onlyByName = "user-invocable-only"
)

// addSettings adds what is missing, and returns only that. Editing the text
// keeps the order of keys and everything cot does not know about.
func addSettings(text string, fix finding.Fix, program string) (Settings, string, error) {
	var added Settings
	if strings.TrimSpace(text) == "" {
		text = "{}\n"
	}
	if !json.Valid([]byte(text)) || !gjson.Parse(text).IsObject() {
		return added, "", errors.New("it is not valid JSON, so cot leaves it alone")
	}
	if g := guard.Find(fix.Name); fix.Kind == finding.Guard && g != nil {
		return addGuard(text, g, program)
	}
	e := editor{text: text}
	for _, l := range []struct {
		path  string
		rules []string
		added *[]string
	}{{denyRules, fix.Deny, &added.Deny}, {askRules, fix.Ask, &added.Ask}} {
		if list := gjson.Get(text, l.path); list.Exists() && !list.IsArray() {
			return added, "", errors.New("its permissions are not a list, so cot leaves it alone")
		}
		for _, rule := range l.rules {
			if !slices.Contains(stringsAt(e.text, l.path), rule) {
				e.set(l.path+".-1", rule)
				*l.added = append(*l.added, rule)
			}
		}
	}
	if modes := gjson.Get(text, skillModes); modes.Exists() && !modes.IsObject() {
		return added, "", errors.New("its skill settings are not an object, so cot leaves it alone")
	}
	if len(fix.Hide) > 0 {
		// One edit for all of them, as there can be hundreds.
		modes := map[string]json.RawMessage{}
		if raw := gjson.Get(text, skillModes).Raw; raw != "" {
			if err := json.Unmarshal([]byte(raw), &modes); err != nil {
				return added, "", err
			}
		}
		for _, skill := range fix.Hide {
			if _, set := modes[skill]; !set {
				modes[skill] = json.RawMessage(`"` + onlyByName + `"`)
				added.Hide = append(added.Hide, skill)
			}
		}
		e.set(skillModes, modes)
	}
	if e.err != nil {
		return added, "", e.err
	}
	if len(added.Deny)+len(added.Ask)+len(added.Hide) == 0 {
		return added, "", errSet
	}
	return added, tidy(text, e.text), nil
}

// removeSettings takes out what was added. What the person removed or changed
// themselves since stays that way.
func removeSettings(text string, added Settings) (string, error) {
	if !json.Valid([]byte(text)) {
		return "", ErrChanged
	}
	e := editor{text: text}
	for path, rules := range map[string][]string{denyRules: added.Deny, askRules: added.Ask} {
		if len(rules) == 0 {
			continue
		}
		left := slices.DeleteFunc(stringsAt(text, path), func(r string) bool { return slices.Contains(rules, r) })
		if len(left) == 0 {
			e.remove(path)
		} else {
			e.set(path, left)
		}
	}
	if p := gjson.Get(e.text, "permissions"); p.IsObject() && len(p.Map()) == 0 {
		e.remove("permissions")
	}
	if len(added.Hide) > 0 && gjson.Get(text, skillModes).IsObject() {
		modes := map[string]json.RawMessage{}
		if err := json.Unmarshal([]byte(gjson.Get(text, skillModes).Raw), &modes); err != nil {
			return "", err
		}
		for _, skill := range added.Hide {
			if string(modes[skill]) == `"`+onlyByName+`"` {
				delete(modes, skill)
			}
		}
		if len(modes) == 0 {
			e.remove(skillModes)
		} else {
			e.set(skillModes, modes)
		}
	}
	e.removeGuard(added)
	e.removeOpen(added)
	return tidy(text, e.text), e.err
}

func stringsAt(text, path string) []string {
	var list []string
	for _, v := range gjson.Get(text, path).Array() {
		list = append(list, v.String())
	}
	return list
}

type editor struct {
	text string
	err  error
}

func (e *editor) set(path string, value any) {
	if e.err != nil {
		return
	}
	var data []byte
	if data, e.err = encode(value); e.err == nil {
		e.text, e.err = sjson.SetRaw(e.text, path, string(data))
	}
}

// encode writes JSON without changing characters such as < and &.
func encode(value any) ([]byte, error) {
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return bytes.TrimSpace(data.Bytes()), err
}

func (e *editor) remove(path string) {
	if e.err == nil {
		e.text, e.err = sjson.Delete(e.text, path)
	}
}

// tidy lays out edited JSON the way it was before. A file with a layout of its
// own keeps it, apart from the new part.
func tidy(old, edited string) string {
	for _, indent := range []string{"  ", "    ", "\t"} {
		if strings.TrimSpace(indented(old, indent)) == strings.TrimSpace(old) {
			end := ""
			if strings.HasSuffix(old, "\n") {
				end = "\n"
			}
			return strings.TrimSpace(indented(edited, indent)) + end
		}
	}
	return edited
}

func indented(text, indent string) string {
	var b bytes.Buffer
	if err := json.Indent(&b, []byte(text), "", indent); err != nil {
		return text
	}
	return b.String()
}
