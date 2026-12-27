package behavior_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/cot-intelligence/cli/internal/session"
	"github.com/cot-intelligence/cli/internal/setup"
)

func TestUnusedSkills(t *testing.T) {
	var skills []setup.Skill
	for i := range 12 {
		skills = append(skills, setup.Skill{Name: fmt.Sprintf("skill-%d", i)})
	}
	in := many(10, call(session.OpSkill, "skill-0", session.Succeeded), session.Event{Kind: session.Command, Text: "skill-1"})
	in.Skills = skills
	got := details("unused-skills", in)
	if len(got) != 10 || slices.Contains(got, "skill-0") || slices.Contains(got, "skill-1") {
		t.Errorf("got %q", got)
	}
	in.Sessions = in.Sessions[:9]
	if got := details("unused-skills", in); len(got) != 0 {
		t.Error("judged skills on too little history")
	}
}
