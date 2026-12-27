package behavior

import (
	"fmt"
	"unicode/utf8"

	"github.com/cot-intelligence/cli/internal/finding"
	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/text"
)

// A few unused skills are normal, and a short history proves little.
const (
	minUnusedSkills     = 10
	minSessionsForUsage = 10
)

var unusedSkills = detector{
	id:      "unused-skills",
	subject: finding.You,
	always:  true,
	title:   "You have skills installed that are never used.",
	detect: func(in Input) result {
		used := map[string]bool{}
		sessions := map[string]bool{}
		for _, s := range in.Sessions {
			sessions[s.ID] = true
			for _, e := range s.Events {
				switch {
				case e.Kind == session.Command:
					used[e.Text] = true
				case e.Kind == session.Tool && e.Call.Op == session.OpSkill:
					used[e.Call.Target] = true
				}
			}
		}
		var found []finding.Evidence
		var names []string
		chars := 0
		for _, skill := range in.Skills {
			if !used[skill.Name] {
				found = append(found, finding.Evidence{Path: skill.Path, Detail: skill.Name})
				names = append(names, skill.Name)
				chars += utf8.RuneCountInString(skill.Name + skill.Description)
			}
		}
		if len(found) < minUnusedSkills || len(sessions) < minSessionsForUsage {
			return result{}
		}
		return result{
			evidence: found,
			fix: &finding.Fix{
				Kind: finding.CleanUp, Hide: names,
				About: "The agent no longer sees these skills. Typing /name still works, and nothing is deleted.",
			},
			impact: fmt.Sprintf("%d of %s had no use in %s. Their descriptions can add up to %s tokens to a session and make the right skill harder to pick.",
				len(found), text.Count(len(in.Skills), "skill"), text.Count(len(sessions), "session"), text.Thousands(chars/charsPerToken)),
			causes: finding.Breakdown{Unit: "skill", Shares: []finding.Share{{Label: "never used", Value: len(found)}, {Label: "used", Value: len(in.Skills) - len(found)}}},
		}
	},
}
