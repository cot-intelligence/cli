package library

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/cot-intelligence/cli/internal/permission"
	"github.com/cot-intelligence/cli/internal/redact"
	"github.com/cot-intelligence/cli/internal/text"
)

// Query describes entries to find.
type Query struct {
	// Pattern is a regular expression. It ignores case.
	Pattern string `json:"pattern"`
	In      Where  `json:"in"`
	// Project limits the search. It is empty for all of them.
	Project string `json:"project,omitempty"`
}

// Tally says how common something is.
type Tally struct {
	Matches  int `json:"matches"`
	Sessions int `json:"sessions"`
}

const snippet = 160

// Search lists the entries that match, after a line with the totals.
func (l *Library) Search(q Query, page int) (string, error) {
	var lines []string
	tally, err := l.each(q, func(src *source, number int, shown string) {
		lines = append(lines, fmt.Sprintf("%s#%d [%s] %s", src.name, number, src.project, shown))
	})
	if err != nil {
		return "", err
	}
	if len(lines) == 0 {
		return "Nothing found.", nil
	}
	return fmt.Sprintf("%s in %s.\n", text.Count(tally.Matches, "matching place"), text.Count(tally.Sessions, "session")) + paged(lines, page), nil
}

// Count is Search without the list. Setup files are not counted as sessions.
func (l *Library) Count(q Query) (Tally, error) {
	return l.each(q, func(*source, int, string) {})
}

func (l *Library) each(q Query, visit func(src *source, number int, shown string)) (Tally, error) {
	re, err := regexp.Compile("(?i)" + q.Pattern)
	if err != nil {
		return Tally{}, fmt.Errorf("pattern: %w", err)
	}
	var tally Tally
	sessions := map[string]bool{}
	for _, src := range l.sources {
		if q.Project != "" && src.project != q.Project {
			continue
		}
		for i := range src.entries {
			e := src.entries[i]
			if q.In != Anywhere && e.where != q.In {
				continue
			}
			// Only redacted text is searched, or a pattern could guess at a secret.
			e.redact()
			body := e.clean
			at := re.FindStringIndex(body)
			if at == nil {
				body = e.cleanResult
				at = re.FindStringIndex(body)
			}
			if at == nil {
				continue
			}
			tally.Matches++
			if src.session != nil {
				sessions[src.session.Conversation()] = true
			}
			visit(src, i+1, e.label+around(body, at[0]))
		}
	}
	tally.Sessions = len(sessions)
	return tally, nil
}

// around returns the text near a match on one line.
func around(s string, at int) string {
	before := []rune(s[:at])
	start := max(0, len(before)-snippet/2)
	runes := []rune(s)
	end := min(len(runes), start+snippet)
	shown := oneLine(string(runes[start:end]))
	if start > 0 {
		shown = "…" + shown
	}
	if end < len(runes) {
		shown += "…"
	}
	return shown
}

// Conversations is how many there are, to compare a Tally with.
func (l *Library) Conversations() int {
	all := map[string]bool{}
	for _, src := range l.sources {
		if src.session != nil {
			all[src.session.Conversation()] = true
		}
	}
	return len(all)
}

// Caught returns what permission rules would have applied to, had they been
// there: how often, and the latest few cases. Known is false if that cannot be
// told for all of the rules.
func (l *Library) Caught(rules []string) (count int, latest []string, known bool) {
	const shown = 4
	if len(rules) == 0 || slices.ContainsFunc(rules, func(r string) bool { return !permission.Known(r) }) {
		return 0, nil, false
	}
	for _, src := range l.sources {
		if src.session == nil {
			continue
		}
		for i, e := range src.session.Events {
			if e.Call == nil || !slices.ContainsFunc(rules, func(r string) bool { return permission.Matches(r, e.Call) }) {
				continue
			}
			count++
			latest = append(latest, fmt.Sprintf("%s#%d %s", src.name, i+1, redact.Line(e.Call.Target, snippet)))
		}
	}
	return count, latest[max(0, len(latest)-shown):], true
}

// SourceOf returns the name of the source that is kept in a file.
func (l *Library) SourceOf(path string) string {
	for _, src := range l.sources {
		if src.path == path {
			return src.name
		}
	}
	return ""
}
