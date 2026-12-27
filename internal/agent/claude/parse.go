package claude

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cot-intelligence/cli/internal/session"
)

// record is the part of a transcript line that cot uses. Fields whose shape
// varies between lines stay raw and are decoded where they are needed.
type record struct {
	Type             string          `json:"type"`
	Subtype          string          `json:"subtype"`
	UUID             string          `json:"uuid"`
	SessionID        string          `json:"sessionId"`
	Cwd              string          `json:"cwd"`
	Timestamp        time.Time       `json:"timestamp"`
	IsMeta           bool            `json:"isMeta"`
	IsSidechain      bool            `json:"isSidechain"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	Origin           json.RawMessage `json:"origin"`
	ToolUseResult    json.RawMessage `json:"toolUseResult"`
	Message          struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   struct {
			Input      int `json:"input_tokens"`
			CacheRead  int `json:"cache_read_input_tokens"`
			CacheWrite int `json:"cache_creation_input_tokens"`
			Output     int `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
	Attachment struct {
		Type        string          `json:"type"`
		Prompt      json.RawMessage `json:"prompt"`
		CommandMode string          `json:"commandMode"`
		Origin      json.RawMessage `json:"origin"`
		IsMeta      bool            `json:"isMeta"`
	} `json:"attachment"`
	CompactMetadata struct {
		Trigger    string `json:"trigger"`
		PreTokens  int    `json:"preTokens"`
		PostTokens int    `json:"postTokens"`
	} `json:"compactMetadata"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

// markers are the quoted values that appear on every line worth decoding. Most
// of a transcript is bookkeeping, so checking for them first saves a lot of work.
var markers = [][]byte{
	[]byte(`"user"`), []byte(`"assistant"`), []byte(`"queued_command"`), []byte(`"compact_boundary"`),
}

// noise marks bulky lines that mention a marker but never hold an event.
var noise = [][]byte{
	[]byte(`"type":"api-request`), []byte(`"type":"hook_success"`), []byte(`"type":"file-history-snapshot"`),
}

func relevant(line []byte) bool {
	for _, n := range noise {
		if bytes.Contains(line, n) {
			return false
		}
	}
	for _, marker := range markers {
		if bytes.Contains(line, marker) {
			return true
		}
	}
	return false
}

type parser struct {
	session *session.Session
	calls   map[string]*session.Call
	dirs    map[string]int
	// usage is shared by every line of one model response, which repeat it.
	usage map[string]*session.Usage
}

func parse(ctx context.Context, r io.Reader, path string) (*session.Session, error) {
	p := parser{
		session: &session.Session{
			ID:       strings.TrimSuffix(filepath.Base(path), ".jsonl"),
			Agent:    "Claude Code",
			Path:     path,
			Subagent: filepath.Base(filepath.Dir(path)) == "subagents",
		},
		calls: make(map[string]*session.Call),
		dirs:  make(map[string]int),
		usage: make(map[string]*session.Usage),
	}
	if p.session.Subagent {
		p.session.ID = filepath.Base(filepath.Dir(filepath.Dir(path)))
	}

	reader := bufio.NewReaderSize(r, 256<<10)
	for ctx.Err() == nil {
		line, err := reader.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		last := err != nil
		if relevant(line) {
			var rec record
			if decodeErr := json.Unmarshal(line, &rec); decodeErr == nil {
				p.add(&rec)
			} else if !last {
				// An unterminated last line is a session still being written.
				p.session.Unreadable++
			}
		}
		if last {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	most := 0
	for dir, count := range p.dirs {
		if count > most || count == most && dir < p.session.Dir {
			p.session.Dir, most = dir, count
		}
	}
	return p.session, nil
}

func (p *parser) add(rec *record) {
	switch rec.Type {
	case "assistant":
		p.addAssistant(rec)
	case "user":
		p.addUser(rec)
	case "attachment":
		a := rec.Attachment
		if a.Type == "queued_command" && a.CommandMode == "prompt" && !a.IsMeta && fromHuman(a.Origin) {
			p.addPrompt(rec, contentText(a.Prompt), true)
		}
	case "system":
		if rec.Subtype == "compact_boundary" && rec.CompactMetadata.Trigger == "auto" {
			p.append(rec, session.Event{
				ID:            rec.UUID,
				Kind:          session.Compaction,
				DroppedTokens: max(0, rec.CompactMetadata.PreTokens-rec.CompactMetadata.PostTokens),
			})
		}
	}
}

func (p *parser) append(rec *record, e session.Event) {
	e.Time = rec.Timestamp
	if !e.Time.IsZero() {
		if p.session.Start.IsZero() || e.Time.Before(p.session.Start) {
			p.session.Start = e.Time
		}
		if e.Time.After(p.session.End) {
			p.session.End = e.Time
		}
	}
	if rec.Cwd != "" {
		p.dirs[rec.Cwd]++
	}
	p.session.Events = append(p.session.Events, e)
}

func (p *parser) addAssistant(rec *record) {
	before := len(p.session.Events)
	defer func() {
		if len(p.session.Events) > before {
			p.addUsage(rec, &p.session.Events[before])
		}
	}()
	for i, b := range contentBlocks(rec.Message.Content) {
		switch b.Type {
		case "text":
			if text := strings.TrimSpace(b.Text); text != "" {
				p.append(rec, session.Event{ID: fmt.Sprintf("%s/%d", rec.UUID, i), Kind: session.Reply, Text: text})
			}
		case "tool_use":
			call := newCall(b)
			p.calls[b.ID] = call
			p.append(rec, session.Event{ID: b.ID, Kind: session.Tool, Call: call})
		}
	}
}

// addUsage records what a response cost on its first event. Later lines of the
// same response can hold a higher, final count.
func (p *parser) addUsage(rec *record, first *session.Event) {
	m := rec.Message
	if m.ID == "" || m.Model == "" {
		return
	}
	u := p.usage[m.ID]
	if u == nil {
		u = &session.Usage{Model: m.Model}
		p.usage[m.ID] = u
		first.Usage = u
	}
	u.Input = max(u.Input, m.Usage.Input+m.Usage.CacheRead+m.Usage.CacheWrite)
	u.Output = max(u.Output, m.Usage.Output)
}

func (p *parser) addUser(rec *record) {
	hasResult := false
	for _, b := range contentBlocks(rec.Message.Content) {
		if b.Type == "tool_result" {
			hasResult = true
			p.finish(b, rec.ToolUseResult)
		}
	}
	if hasResult || rec.IsMeta || rec.IsSidechain || rec.IsCompactSummary || p.session.Subagent || !fromHuman(rec.Origin) {
		return
	}
	p.addPrompt(rec, contentText(rec.Message.Content), false)
}

var (
	commandName = regexp.MustCompile(`<command-name>\s*/?([^<\s]+)\s*</command-name>`)
	reminder    = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)
	// notTyped matches messages that Claude Code or its desktop app writes on
	// the person's behalf.
	notTyped = regexp.MustCompile(`^(?:<(?:task-notification|local-command-|bash-|[a-z-]+-event\b)|I hit my usage limit while you were working)`)
)

func (p *parser) addPrompt(rec *record, text string, midTurn bool) {
	text = strings.TrimSpace(reminder.ReplaceAllString(text, ""))
	e := session.Event{ID: rec.UUID, Kind: session.Prompt, Text: text, MidTurn: midTurn}
	switch match := commandName.FindStringSubmatch(text); {
	case strings.HasPrefix(text, "[Request interrupted by user"):
		e.Kind = session.Interrupt
	case match != nil:
		e.Kind, e.Text = session.Command, match[1]
	case text == "" || notTyped.MatchString(text):
		return
	}
	p.append(rec, e)
}

// blockedPrefixes start the results of calls that were stopped before running.
var blockedPrefixes = []string{
	"The user doesn't want to proceed",
	"Permission for this action was denied",
	"Permission to use",
	"The server-side auto mode classifier",
}

func (p *parser) finish(b block, extra json.RawMessage) {
	call := p.calls[b.ToolUseID]
	if call == nil {
		return
	}
	output := contentText(b.Content)
	call.OutputChars = utf8.RuneCountInString(output)
	call.Output = excerpt(output, call.OutputChars)
	call.Outcome = session.Succeeded
	if b.IsError {
		call.Outcome = session.Failed
		for _, prefix := range blockedPrefixes {
			if strings.HasPrefix(output, prefix) {
				call.Outcome = session.Blocked
			}
		}
	}

	switch {
	case call.Outcome != session.Succeeded && call.Op != session.OpRun:
	case call.Op == session.OpEdit:
		call.Edited = []string{call.Target}
	case call.Op == session.OpRun && bytes.Contains(extra, []byte(`"bashEditDiff"`)):
		var result struct {
			BashEditDiff struct {
				ChangedFiles []string `json:"changedFiles"`
			} `json:"bashEditDiff"`
		}
		if json.Unmarshal(extra, &result) == nil {
			call.Edited = result.BashEditDiff.ChangedFiles
		}
	}
}

// Long results are mostly noise. The start says what it is, and the end how it
// went.
const (
	excerptStart = 1200
	excerptEnd   = 800
)

func excerpt(output string, chars int) string {
	if chars <= excerptStart+excerptEnd {
		return output
	}
	runes := []rune(output)
	return string(runes[:excerptStart]) +
		fmt.Sprintf("\n[%d characters left out]\n", chars-excerptStart-excerptEnd) +
		string(runes[chars-excerptEnd:])
}

func newCall(b block) *session.Call {
	var input struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
		Skill        string `json:"skill"`
	}
	// Other tools reuse these names with other types. Their input is not needed.
	_ = json.Unmarshal(b.Input, &input)

	call := &session.Call{Tool: b.Name}
	same := []byte(b.Input)
	switch b.Name {
	case "Bash", "PowerShell":
		call.Op, call.Target = session.OpRun, input.Command
		// The rest of the input is a description that changes between retries.
		same = []byte(input.Command)
	case "Read":
		call.Op, call.Target = session.OpRead, input.FilePath
	case "Edit", "MultiEdit", "Write":
		call.Op, call.Target = session.OpEdit, input.FilePath
	case "NotebookEdit":
		call.Op, call.Target = session.OpEdit, input.NotebookPath
	case "Skill":
		call.Op, call.Target = session.OpSkill, input.Skill
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(b.Name))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(same)
	call.Fingerprint = h.Sum64()
	return call
}

// fromHuman reports whether a message's origin is the person. Older versions
// of Claude Code did not record one.
func fromHuman(raw json.RawMessage) bool {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return true
	}
	var origin struct {
		Kind string `json:"kind"`
	}
	return json.Unmarshal(raw, &origin) == nil && (origin.Kind == "" || origin.Kind == "human")
}

// contentBlocks decodes message content, which is either a string or a list.
func contentBlocks(raw json.RawMessage) []block {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return nil
		}
		return []block{{Type: "text", Text: text}}
	}
	var blocks []block
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	return blocks
}

func contentText(raw json.RawMessage) string {
	var texts []string
	for _, b := range contentBlocks(raw) {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}
