// Package library makes sessions and setup files searchable. An investigating
// agent uses it instead of reading everything, which would never fit.
//
// Everything it returns has secrets hidden and a limited size. Material is
// addressed by source and entry: a session's entries are its events, and a
// setup file's entries are its lines. Both count from 1.
package library

import (
	"fmt"
	"hash/fnv"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
	"github.com/cot-intelligence/cli/internal/text"
)

// maxAnswer keeps one answer to about 6,000 tokens.
const maxAnswer = 24_000

// Library holds the material of one analysis. It never changes.
type Library struct {
	sources []*source
	byName  map[string]*source
}

// source is a session or a setup file.
type source struct {
	name    string
	project string
	path    string
	// agent is empty for a setup file that several agents read.
	agent string
	// session is nil for a setup file.
	session *session.Session
	entries []*entry
}

// New builds a Library. Sessions should be ordered from oldest to newest.
func New(sessions []*session.Session, docs []setup.Doc) *Library {
	l := &Library{byName: map[string]*source{}}
	for _, d := range docs {
		project, _, _ := strings.Cut(d.Name, "/")
		src := &source{name: d.Name, project: project, path: d.Path, agent: d.Agent}
		for line := range strings.SplitSeq(d.Text, "\n") {
			src.entries = append(src.entries, &entry{where: InSetup, raw: line})
		}
		l.add(src)
	}
	for _, s := range sessions {
		src := &source{name: sessionName(s), project: filepath.Base(s.Dir), path: s.Path, agent: s.Agent, session: s}
		for i := range s.Events {
			src.entries = append(src.entries, newEntry(&s.Events[i]))
		}
		l.add(src)
	}
	return l
}

func (l *Library) add(s *source) {
	l.sources = append(l.sources, s)
	l.byName[s.name] = s
}

// sessionName is short to save tokens, and the same in every process. Session
// IDs would not do, because subagents share the ID of their parent.
func sessionName(s *session.Session) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s.Path))
	return fmt.Sprintf("s%08x", h.Sum32())
}

// Overview lists every source with the numbers that help to choose one.
// An empty project means all of them.
func (l *Library) Overview(project string, page int) string {
	var lines []string
	for _, src := range l.sources {
		if project != "" && src.project != project {
			continue
		}
		if src.session == nil {
			lines = append(lines, fmt.Sprintf("%s | setup | %s", src.name, text.Count(len(src.entries), "line")))
		} else {
			lines = append(lines, src.name+" | "+describe(src))
		}
	}
	return paged(lines, page)
}

func describe(src *source) string {
	s := src.session
	var prompts, calls, failed, compactions, output int
	models := map[string]bool{}
	for _, e := range s.Events {
		switch e.Kind {
		case session.Prompt, session.Command:
			prompts++
		case session.Tool:
			calls++
			if e.Call.Outcome == session.Failed {
				failed++
			}
		case session.Compaction:
			compactions++
		}
		if e.Usage != nil {
			output += e.Usage.Output
			models[e.Usage.Model] = true
		}
	}
	parts := []string{
		s.Start.Local().Format("2006-01-02 15:04"),
		src.project,
		s.Agent,
		s.End.Sub(s.Start).Round(time.Minute).String(),
		fmt.Sprintf("%d entries", len(s.Events)),
		text.Count(prompts, "message"),
		fmt.Sprintf("%s (%d failed)", text.Count(calls, "tool call"), failed),
	}
	if compactions > 0 {
		parts = append(parts, "cut down to a summary "+text.Count(compactions, "time"))
	}
	if output > 0 {
		names := make([]string, 0, len(models))
		for m := range models {
			names = append(names, m)
		}
		slices.Sort(names)
		parts = append(parts, fmt.Sprintf("%s written by %s", text.Count(output, "token"), strings.Join(names, ", ")))
	}
	if s.Subagent {
		parts = append(parts, "subagent")
	}
	return redact.Line(strings.Join(parts, " | "), 400)
}

// Read returns a source from an entry on, with long entries shortened.
func (l *Library) Read(name string, from int) string {
	src := l.byName[name]
	if src == nil {
		return unknownSource(name)
	}
	from = max(1, from)
	if from > len(src.entries) {
		return fmt.Sprintf("%s has %d entries.", name, len(src.entries))
	}
	var b strings.Builder
	for i := from; i <= len(src.entries); i++ {
		line := fmt.Sprintf("#%d %s\n", i, src.entries[i-1].outline())
		if b.Len()+len(line) > maxAnswer {
			fmt.Fprintf(&b, "Stopped before #%d of %d. Read on from there.\n", i, len(src.entries))
			break
		}
		b.WriteString(line)
	}
	return b.String()
}

// ReadEntry returns one entry as completely as it was kept.
func (l *Library) ReadEntry(name string, number int) string {
	src := l.byName[name]
	switch {
	case src == nil:
		return unknownSource(name)
	case number < 1 || number > len(src.entries):
		return fmt.Sprintf("%s has %d entries.", name, len(src.entries))
	}
	return cut(src.entries[number-1].full(), maxAnswer)
}

// Messages returns what the person wrote, across sessions and in order. An
// empty project means all of them.
func (l *Library) Messages(project string, page int) string {
	var lines []string
	for _, src := range l.sources {
		if src.session == nil || project != "" && src.project != project {
			continue
		}
		for i := range src.entries {
			if e := src.entries[i]; e.where == InMessages {
				lines = append(lines, fmt.Sprintf("%s#%d [%s] %s", src.name, i+1, src.project, e.outline()))
			}
		}
	}
	return paged(lines, page)
}

// Agents returns the agents whose sessions are in the library.
func (l *Library) Agents() []string {
	var agents []string
	for _, src := range l.sources {
		if src.session != nil && src.agent != "" && !slices.Contains(agents, src.agent) {
			agents = append(agents, src.agent)
		}
	}
	slices.Sort(agents)
	return agents
}

// Place is where a quote was found.
type Place struct {
	// Session is nil when the quote comes from a setup file.
	Session *session.Session
	// Name and Path say which source it is.
	Name, Path string
	// Agent is empty if several agents read it.
	Agent string
	Time  time.Time
}

// minQuote keeps a quote such as "a" from proving anything.
const minQuote = 2

// Locate checks a quote. It must be in the given entry or, since an agent can
// miscount, elsewhere in the same source.
func (l *Library) Locate(name string, number int, quote string) (Place, bool) {
	src := l.byName[name]
	quote = squash(quote)
	if src == nil || len(quote) < minQuote {
		return Place{}, false
	}
	found := number - 1
	if found < 0 || found >= len(src.entries) || !src.entries[found].holds(quote) {
		found = slices.IndexFunc(src.entries, func(e *entry) bool { return e.holds(quote) })
	}
	if found < 0 {
		return Place{}, false
	}
	p := Place{Session: src.session, Name: src.name, Path: src.path, Agent: src.agent}
	if src.session != nil {
		p.Time = src.session.Events[found].Time
	}
	return p, true
}

func unknownSource(name string) string {
	return fmt.Sprintf("There is no source %q. The overview lists them.", name)
}

// paged returns one page of lines, counting from 1, and says how to go on.
func paged(lines []string, page int) string {
	if len(lines) == 0 {
		return "Nothing found."
	}
	page = max(1, page)
	var pages []string
	var b strings.Builder
	for _, line := range lines {
		if b.Len() > 0 && b.Len()+len(line)+1 > maxAnswer {
			pages = append(pages, b.String())
			b.Reset()
		}
		b.WriteString(line + "\n")
	}
	pages = append(pages, b.String())
	if page > len(pages) {
		return fmt.Sprintf("There are only %d pages.", len(pages))
	}
	answer := pages[page-1]
	if len(pages) > 1 {
		answer += fmt.Sprintf("Page %d of %d.\n", page, len(pages))
	}
	return answer
}

func cut(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + fmt.Sprintf("… (%s more)", text.Count(len(runes)-limit, "character"))
}

func squash(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
