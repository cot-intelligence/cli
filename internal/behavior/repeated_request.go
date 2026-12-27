package behavior

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

var repeatedRequest = detector{
	id:      "repeated-request",
	subject: finding.You,
	weight:  1,
	title:   "You type the same request again and again.",
	detect: func(in Input) result {
		type request struct {
			first    string
			sessions map[string]bool
			seen     []finding.Evidence
		}
		requests := map[string]*request{}
		for _, s := range in.Sessions {
			for _, e := range s.Events {
				if e.Kind != session.Prompt {
					continue
				}
				words := requestWords(e.Text)
				if len(words) == 0 || isGoAhead(words) || isNicety(words) {
					continue
				}
				key := strings.Join(words, " ")
				r := requests[key]
				if r == nil {
					r = &request{first: e.Text, sessions: map[string]bool{}}
					requests[key] = r
				}
				if !r.sessions[s.ID] {
					r.sessions[s.ID] = true
					r.seen = append(r.seen, evidence(s, e.Time, r.first))
				}
			}
		}

		var repeated []*request
		for _, r := range requests {
			if len(r.sessions) >= minSessions {
				repeated = append(repeated, r)
			}
		}
		slices.SortFunc(repeated, func(a, b *request) int {
			return cmp.Or(cmp.Compare(len(b.seen), len(a.seen)), cmp.Compare(a.first, b.first))
		})
		if len(repeated) == 0 {
			return result{}
		}
		var found []finding.Evidence
		causes := tally{}
		for _, r := range repeated {
			found = append(found, r.seen...)
			causes[r.first] = len(r.seen)
		}
		return result{
			evidence: found,
			impact:   fmt.Sprintf("%s, typed %d times in total.", text.Count(len(repeated), "request"), len(found)),
			causes:   causes.breakdown("session"),
			fix:      asCommand(repeated[0].first),
		}
	},
}

var (
	niceties = strings.Fields(`hi hello hey hiya greetings morning afternoon evening thanks thank thx ty cheers bye goodbye`)
	// nicetyRest may come along without turning a nicety into a request.
	nicetyRest = strings.Fields(`there good again how are you all a lot so very much many for that this the help claude opencode`)
)

// isNicety reports whether a message only greets or thanks.
func isNicety(words []string) bool {
	nice := false
	for _, w := range words {
		if slices.Contains(niceties, w) {
			nice = true
		} else if !slices.Contains(nicetyRest, w) {
			return false
		}
	}
	return nice
}

// asCommand turns a request into a slash command.
func asCommand(request string) *finding.Fix {
	words := requestWords(request)
	var ascii []string
	for _, w := range words {
		if len(ascii) < 3 && strings.IndexFunc(w, func(r rune) bool { return r > unicode.MaxASCII }) < 0 {
			ascii = append(ascii, w)
		}
	}
	name := cmp.Or(strings.Join(ascii, "-"), "again")
	return &finding.Fix{
		Kind: finding.Command, Name: name, Text: strings.TrimSpace(pasted.ReplaceAllString(request, "")),
		About: "You type /" + name + " instead.",
	}
}

var pasted = regexp.MustCompile(`(?s)<pasted_content[^>]*>.*?</pasted_content[^>]*>`)

// requestWords reduces a prompt to its words, so that punctuation, case and
// pasted material do not hide a repeat.
func requestWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(pasted.ReplaceAllString(text, "")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}
