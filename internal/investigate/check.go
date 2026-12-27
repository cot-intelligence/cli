package investigate

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cot-intelligence/cli/internal/area"
	"github.com/cot-intelligence/cli/internal/catalog"
	"github.com/cot-intelligence/cli/internal/change"
	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/guard"
	"github.com/cot-intelligence/cli/internal/library"
	"github.com/cot-intelligence/cli/internal/redact"
)

const (
	maxFindings = 4
	maxSentence = 400
	maxQuote    = 200
	// minRepeats is how often something must be seen when it is all in one session.
	minRepeats = 3
)

// check turns an agent's claims into findings, leaving out what does not hold.
func check(a area.Area, in Input, answer areaAnswer) Result {
	r := Result{Findings: []finding.Finding{}}
	for _, c := range answer.Findings {
		if len(r.Findings) == maxFindings {
			break
		}
		if f, ok := verify(a, in, c); ok && !hasID(r.Findings, f.ID) {
			r.Findings = append(r.Findings, f)
		}
	}
	for _, rejected := range answer.Rejected {
		lead := finding.Find(in.Local, rejected.ID)
		// A security finding is never dropped on the word of an agent that may
		// have read hostile text.
		if lead == nil || lead.Security || lead.Area != a.ID || hasID(r.Findings, lead.ID) {
			continue
		}
		// It may be rejected only because it is told in another form. Then that
		// finding stands for the lead, so that neither gets lost.
		if i := slices.IndexFunc(r.Findings, func(f finding.Finding) bool {
			return finding.Find(in.Local, f.ID) == nil && strings.Contains(rejected.Reason, f.ID)
		}); i >= 0 {
			r.Findings[i] = asLead(r.Findings[i], *lead)
			continue
		}
		r.Rejected = append(r.Rejected, Rejection{ID: lead.ID, Title: lead.Title, Reason: redact.Line(rejected.Reason, maxSentence)})
	}
	return r
}

func verify(a area.Area, in Input, c claim) (finding.Finding, bool) {
	f := finding.Finding{
		ID:           slug(c.ID),
		Area:         a.ID,
		Subject:      finding.Subject(c.Subject),
		Security:     a.ID == "security",
		Title:        redact.Line(c.Title, maxSentence),
		Impact:       withoutNumbers(redact.Line(c.Impact, maxSentence)),
		Investigated: true,
	}
	if f.ID == "" || f.Title == "" || f.Subject != finding.You && f.Subject != finding.Agent {
		return f, false
	}

	sessions := map[string]bool{}
	fromSetup := false
	for _, e := range c.Evidence {
		place, ok := in.Library.Locate(e.Source, e.Entry, e.Quote)
		if !ok {
			continue
		}
		evidence := finding.Evidence{Path: place.Path, Agent: place.Agent, Time: place.Time, Detail: redact.Line(e.Quote, maxQuote)}
		if place.Session != nil {
			evidence.SessionID, evidence.Dir = place.Session.ID, place.Session.Dir
			sessions[place.Session.Conversation()] = true
		} else {
			evidence.Detail = place.Name + ": " + evidence.Detail
			fromSetup = true
		}
		f.Evidence = append(f.Evidence, evidence)
	}
	f.Sessions, f.Count = len(sessions), len(f.Evidence)
	f.Measure = checkMeasure(in.Library, c.Measure)
	f.Fix = checkFix(a, in, c.Fix, f.Evidence)

	if lead := finding.Find(in.Local, c.Lead); lead != nil && lead.Area == a.ID {
		return asLead(f, *lead), true
	}
	if hasID(in.Local, f.ID) {
		f.ID += "-" + a.ID
	}
	if f.Fix == nil {
		// Without a fix there is nothing to do about it, unless it is a danger
		// that the person has to know of.
		if !f.Security || c.Fix == nil || c.Fix.About == "" {
			return f, false
		}
		f.Fix = &finding.Fix{Kind: finding.Manual, About: redact.Line(c.Fix.About, maxQuote)}
	}
	enough := len(sessions) > 1 || len(f.Evidence) >= minRepeats || len(f.Evidence) > 0 && (fromSetup || f.Security)
	return f, enough
}

// asLead lets a finding take the place of a lead. The local check counted every
// case, and the agent only a few.
//
// What it says and what the fix does have to belong together. So if the fix is
// that of the lead, the words and examples are too: an agent often narrows a
// lead down to something that this fix would not end.
func asLead(f, lead finding.Finding) finding.Finding {
	f.ID, f.Security = lead.ID, lead.Security
	f.Sessions, f.Count, f.Causes, f.Measure = lead.Sessions, lead.Count, lead.Causes, nil
	f.Counted = true
	if f.Fix != nil && lead.Fix != nil {
		// The agent gave only a few examples, perhaps all from one coding agent.
		f.Fix = f.Fix.With(lead.Fix.Agents)
	}
	f.Fix = finding.Stronger(f.Fix, lead.Fix)
	if f.Fix.Same(lead.Fix) {
		f.Fix, f.Title, f.Impact, f.Evidence = lead.Fix, lead.Title, lead.Impact, lead.Evidence
	}
	if len(f.Evidence) == 0 {
		f.Evidence = lead.Evidence
	}
	return f
}

// checkMeasure keeps a measure only if it finds something.
func checkMeasure(l *library.Library, m *finding.Measure) *finding.Measure {
	if m == nil || m.Pattern == "" {
		return nil
	}
	tally, err := l.Count(library.Query{Pattern: m.Pattern, In: library.Where(m.In)})
	if err != nil || tally.Matches == 0 {
		return nil
	}
	return m
}

// checkFix returns the fix if cot can make it as it is, or else nil.
func checkFix(a area.Area, in Input, p *proposal, evidence []finding.Evidence) *finding.Fix {
	if p == nil || !allows(a, p.Kind) {
		return nil
	}
	fix := finding.Fix{Kind: p.Kind, About: redact.Line(p.About, maxQuote), Agents: finding.Agents(evidence)}
	if len(fix.Agents) == 0 {
		fix.Agents = in.Library.Agents()
	}
	switch p.Kind {
	case finding.Tool:
		entry, ok := catalog.Find(p.Name)
		if !ok {
			return nil
		}
		fix.Name, fix.URL = entry.Name, entry.Source
		return &fix
	case finding.Guard:
		g := guard.Find(p.Name)
		if g == nil {
			return nil
		}
		// What it does is known, so an agent does not get to describe it.
		fix.Name, fix.About = g.Name, g.About
	case finding.Setting:
		fix.Deny, fix.Ask = p.Deny, p.Ask
	case finding.Command, finding.Skill:
		fix.Name = strings.TrimPrefix(p.Name, "/")
		fix.Text = strings.TrimSpace(p.Text)
	default:
		fix.Text = strings.TrimSpace(p.Text)
	}
	fix.Dir = projectDir(in.Projects, p.Where, evidence)
	fix = change.Usable(fix)
	if change.Check(fix) != nil {
		return nil
	}
	if fix.Kind == finding.Setting {
		// Rules that match nothing the agent ever did would not end anything.
		if n, _, known := in.Library.Caught(slices.Concat(fix.Deny, fix.Ask)); known && n == 0 {
			return nil
		}
	}
	return &fix
}

// projectDir finds the project that a fix is for. It returns "", for all
// projects, if the name says so or fits no single project.
func projectDir(projects []string, where string, evidence []finding.Evidence) string {
	if strings.EqualFold(where, "global") {
		return ""
	}
	var named []string
	for _, dir := range projects {
		if strings.EqualFold(filepath.Base(dir), where) {
			named = append(named, dir)
		}
	}
	for _, dir := range named {
		if len(named) == 1 || slices.ContainsFunc(evidence, func(e finding.Evidence) bool { return e.Dir == dir }) {
			return dir
		}
	}
	return ""
}

var (
	sentenceEnd = regexp.MustCompile(`[.!?]\s+`)
	number      = regexp.MustCompile(`(?:^|[\s(~])\d[\d,.]*(?:[\s)%.]|$)`)
)

// withoutNumbers drops sentences with a count. Agents miscount, so the only
// numbers shown are the ones that cot counted itself.
func withoutNumbers(s string) string {
	var kept []string
	start := 0
	for _, end := range append(sentenceEnd.FindAllStringIndex(s, -1), []int{len(s), len(s)}) {
		if sentence := strings.TrimSpace(s[start:end[1]]); sentence != "" && !number.MatchString(sentence) {
			kept = append(kept, sentence)
		}
		start = end[1]
	}
	return strings.Join(kept, " ")
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	const limit = 40
	s = strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
	return strings.TrimRight(s[:min(limit, len(s))], "-")
}

func hasID(findings []finding.Finding, id string) bool { return finding.Find(findings, id) != nil }
