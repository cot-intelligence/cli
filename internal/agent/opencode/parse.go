package opencode

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/cot-intelligence/cli/internal/session"
)

// millis is a time in milliseconds, as OpenCode writes it.
type millis float64

func (m millis) time() time.Time {
	if m <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(int64(m))
}

type tokens struct {
	Input     int `json:"input"`
	Output    int `json:"output"`
	Reasoning int `json:"reasoning"`
	Cache     struct {
		Read  int `json:"read"`
		Write int `json:"write"`
	} `json:"cache"`
}

func (t tokens) in() int  { return t.Input + t.Cache.Read + t.Cache.Write }
func (t tokens) out() int { return t.Output + t.Reasoning }

type failure struct {
	Type    string `json:"type"` // version 2
	Name    string `json:"name"` // version 1
	Message string `json:"message"`
}

// message is the part of a message of either version that cot uses.
type message struct {
	Role  string `json:"role"` // version 1
	Agent string `json:"agent"`
	Text  string `json:"text"`
	Time  struct {
		Created millis `json:"created"`
	} `json:"time"`
	Content []json.RawMessage `json:"content"`
	Finish  string            `json:"finish"`
	Tokens  tokens            `json:"tokens"`
	Model   struct {
		ID string `json:"id"`
	} `json:"model"`
	ModelID string   `json:"modelID"`
	Error   *failure `json:"error"`
	Outcome string   `json:"outcome"`
	Reason  string   `json:"reason"`
	Status  string   `json:"status"`
}

type part struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	Synthetic bool   `json:"synthetic"`
	Auto      bool   `json:"auto"`
	// Tool is what version 1 calls Name, and CallID what it calls ID.
	Name   string `json:"name"`
	Tool   string `json:"tool"`
	ID     string `json:"id"`
	CallID string `json:"callID"`
	State  struct {
		Status  string          `json:"status"`
		Input   json.RawMessage `json:"input"`
		Output  string          `json:"output"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Metadata json.RawMessage `json:"metadata"`
		Error    json.RawMessage `json:"error"`
		Time     struct {
			Start millis `json:"start"`
		} `json:"time"`
	} `json:"state"`
	Time struct {
		Created millis `json:"created"`
		Start   millis `json:"start"`
	} `json:"time"`
}

type parser struct {
	session *session.Session
	// after leaves out what a fork copied, which is from before that time.
	after time.Time
	// commands are those that the person made.
	commands []custom
	// working is set while the agent still has something to do.
	working bool
}

// addCommands adds the commands of the project that the session is in.
func (p *parser) addCommands() {
	p.commands = slices.Concat(commandsIn(filepath.Join(p.session.Dir, ".opencode")), p.commands)
}

func (p *parser) append(e session.Event) {
	if !e.Time.IsZero() {
		if p.session.Start.IsZero() || e.Time.Before(p.session.Start) {
			p.session.Start = e.Time
		}
		if e.Time.After(p.session.End) {
			p.session.End = e.Time
		}
	}
	p.session.Events = append(p.session.Events, e)
}

func (p *parser) decode(data string, v any) bool {
	if json.Unmarshal([]byte(data), v) != nil {
		p.session.Unreadable++
		return false
	}
	return true
}

// addCurrent adds a message of OpenCode 2.
func (p *parser) addCurrent(id, kind, data string, parts []string) {
	switch kind {
	case "user", "assistant", "idle", "compaction":
	default:
		return // what OpenCode tells the agent, or notes for itself
	}
	var m message
	if !p.decode(data, &m) || m.Time.Created.time().Before(p.after) {
		return
	}
	at := m.Time.Created.time()
	switch kind {
	case "user":
		p.addPrompt(id, m.Text, at)
	case "assistant":
		for _, raw := range m.Content {
			parts = append(parts, string(raw))
		}
		p.addReply(id, m, parts)
	case "idle":
		if m.Outcome == "interrupted" {
			p.interrupt(id, at)
		}
		p.working = false
	case "compaction":
		if m.Reason == "auto" && m.Status == "completed" {
			p.append(session.Event{ID: id, Time: at, Kind: session.Compaction, DroppedTokens: max(0, m.Tokens.in()-m.Tokens.out())})
		}
	}
}

// addOld adds a message of OpenCode 1.
func (p *parser) addOld(id, data string, parts []string) {
	var m message
	if !p.decode(data, &m) {
		return
	}
	if m.Role == "assistant" {
		if m.Agent == "compaction" {
			return // the summary, which is not a reply to anyone
		}
		p.addReply(id, m, parts)
		return
	}
	var typed []string
	for _, raw := range parts {
		var b part
		if !p.decode(raw, &b) {
			continue
		}
		switch {
		case b.Type == "text" && !b.Synthetic:
			typed = append(typed, b.Text)
		case b.Type == "compaction" && b.Auto:
			p.append(session.Event{ID: id, Time: m.Time.Created.time(), Kind: session.Compaction})
		}
	}
	p.addPrompt(id, strings.Join(typed, "\n"), m.Time.Created.time())
}

// command matches a slash command, but not a path.
var command = regexp.MustCompile(`^/([A-Za-z0-9][\w-]*)(?:\s|$)`)

func (p *parser) addPrompt(id, text string, at time.Time) {
	text = strings.TrimSpace(text)
	if text == "" || p.session.Subagent {
		return // a subagent is told what to do by the agent
	}
	e := session.Event{ID: id, Time: at, Kind: session.Prompt, Text: text, MidTurn: p.working}
	if m := command.FindStringSubmatch(text); m != nil {
		e.Kind, e.Text = session.Command, m[1]
	} else if i := slices.IndexFunc(p.commands, func(c custom) bool { return c.text.MatchString(text) }); i >= 0 {
		e.Kind, e.Text = session.Command, p.commands[i].name
	}
	p.append(e)
}

// interrupt is noted once, although both the answer and the end of the turn
// can say so.
func (p *parser) interrupt(id string, at time.Time) {
	if n := len(p.session.Events); n > 0 && p.session.Events[n-1].Kind == session.Interrupt {
		return
	}
	p.append(session.Event{ID: id + "/stop", Time: at, Kind: session.Interrupt})
}

func (p *parser) addReply(id string, m message, parts []string) {
	before := len(p.session.Events)
	at := m.Time.Created.time()
	for i, raw := range parts {
		var b part
		if !p.decode(raw, &b) {
			continue
		}
		when := cmp.Or(b.Time.Created, b.Time.Start, b.State.Time.Start).time()
		if when.IsZero() {
			when = at
		}
		e := session.Event{ID: fmt.Sprintf("%s/%d", id, i), Time: when}
		switch b.Type {
		case "text":
			if e.Kind, e.Text = session.Reply, strings.TrimSpace(b.Text); e.Text != "" {
				p.append(e)
			}
		case "tool":
			e.Kind, e.Call = session.Tool, newCall(b, p.session.Dir)
			p.append(e)
		}
	}
	model := cmp.Or(m.Model.ID, m.ModelID)
	if len(p.session.Events) > before && model != "" {
		p.session.Events[before].Usage = &session.Usage{Model: model, Input: m.Tokens.in(), Output: m.Tokens.out()}
	}
	p.working = m.Finish == "tool-calls" && m.Error == nil
	if m.Error != nil && (m.Error.Type == "aborted" || m.Error.Name == "MessageAbortedError") {
		p.interrupt(id, at)
	}
}

func newCall(b part, dir string) *session.Call {
	var input struct {
		Command  string `json:"command"`
		Path     string `json:"path"`
		FilePath string `json:"filePath"`
		ID       string `json:"id"`
		Name     string `json:"name"`
	}
	// Tools of a plugin reuse these names with other types.
	_ = json.Unmarshal(b.State.Input, &input)
	file := cmp.Or(input.Path, input.FilePath)
	if file != "" && !filepath.IsAbs(file) && !strings.HasPrefix(file, "~") {
		file = filepath.Join(dir, file)
	}

	call := &session.Call{Tool: cmp.Or(b.Name, b.Tool)}
	same := []byte(b.State.Input)
	switch call.Tool {
	case "shell", "bash":
		call.Op, call.Target = session.OpRun, input.Command
		// The rest is a time limit or a description, which change between retries.
		same = []byte(input.Command)
	case "read":
		call.Op, call.Target = session.OpRead, file
	case "edit", "write", "patch", "apply_patch":
		call.Op, call.Target = session.OpEdit, file
	case "skill":
		call.Op, call.Target = session.OpSkill, cmp.Or(input.ID, input.Name)
	}
	call.Fingerprint = session.Fingerprint(call.Tool, same)
	finish(call, b)
	return call
}

func finish(call *session.Call, b part) {
	var meta struct {
		Exit  int  `json:"exit"`
		Error bool `json:"error"`
		Files []struct {
			File     string `json:"file"`
			FilePath string `json:"filePath"`
		} `json:"files"`
	}
	_ = json.Unmarshal(b.State.Metadata, &meta)

	switch b.State.Status {
	case "completed":
		output := b.State.Output
		for _, c := range b.State.Content {
			output += c.Text
		}
		call.SetOutput(output)
		call.Outcome = session.Succeeded
		if meta.Exit != 0 || meta.Error {
			call.Outcome = session.Failed
		}
	case "error":
		text, kind := reason(b.State.Error)
		call.SetOutput(text)
		call.Outcome = outcome(text, kind)
	}
	if call.Op != session.OpEdit || call.Outcome != session.Succeeded {
		return
	}
	for _, f := range meta.Files {
		if name := cmp.Or(f.File, f.FilePath); name != "" {
			call.Edited = append(call.Edited, name)
		}
	}
	if len(call.Edited) == 0 && call.Target != "" {
		call.Edited = []string{call.Target}
	}
	if call.Target == "" {
		call.Target = strings.Join(call.Edited, ", ")
	}
}

// reason reads an error, which is a text in version 1.
func reason(raw json.RawMessage) (text, kind string) {
	if json.Unmarshal(raw, &text) == nil {
		return text, ""
	}
	var f failure
	_ = json.Unmarshal(raw, &f)
	return f.Message, f.Type
}

// refusals start the errors of version 1 for a call that was not allowed.
var refusals = []string{
	"The user rejected permission", "The user has specified a rule", "The user dismissed",
}

// outcome tells a call that went wrong from one that never got to run. Those
// say nothing about what the agent did.
func outcome(text, kind string) session.Outcome {
	switch {
	case strings.HasPrefix(kind, "permission."),
		slices.ContainsFunc(refusals, func(r string) bool { return strings.HasPrefix(text, r) }):
		return session.Blocked
	case kind == "aborted", strings.HasPrefix(kind, "provider."), strings.HasPrefix(text, "Tool execution aborted"):
		return session.Unfinished
	}
	return session.Failed
}
