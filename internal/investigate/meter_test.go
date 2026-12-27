package investigate_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/cot-intelligence/cli/internal/investigate"
)

// spender costs the same each time, or fails.
type spender struct {
	cost  float64
	err   error
	runs  int
	limit float64
}

func (s *spender) Run(_ context.Context, task investigate.Task) (investigate.Reply, error) {
	s.runs++
	s.limit = task.LimitUSD
	return investigate.Reply{CostUSD: s.cost, Tokens: 100}, s.err
}

func TestMeterStopsAtTheLimitOfARun(t *testing.T) {
	agent := &spender{cost: 0.75}
	m := &investigate.Meter{Runner: agent, LimitUSD: 2}
	for range 2 {
		if err := m.Reserve(1); err != nil {
			t.Fatal(err)
		}
		if _, err := m.Run(t.Context(), investigate.Task{}); err != nil {
			t.Fatal(err)
		}
	}
	if agent.limit != 1.25 {
		t.Errorf("the second agent may use $%v, but only $1.25 are left", agent.limit)
	}
	// 50 cents are left: too little to begin something new, but not to finish.
	if err := m.Reserve(1); !errors.Is(err, investigate.ErrRunLimit) {
		t.Errorf("err = %v", err)
	}
	if _, err := m.Run(t.Context(), investigate.Task{}); err != nil {
		t.Error(err)
	}
	if _, err := m.Run(t.Context(), investigate.Task{}); !errors.Is(err, investigate.ErrRunLimit) || agent.runs != 3 {
		t.Errorf("%d runs, %v", agent.runs, err)
	}
	if got := m.Used(); got != (investigate.Usage{CostUSD: 2.25, Tokens: 300}) {
		t.Errorf("used %+v", got)
	}
}

func TestMeterStopsWhenThePlanIsUsedUp(t *testing.T) {
	agent := &spender{cost: 0.1, err: fmt.Errorf("%w (until 3am)", investigate.ErrPlanLimit)}
	m := &investigate.Meter{Runner: agent, LimitUSD: 2}
	for range 3 {
		if _, err := m.Run(t.Context(), investigate.Task{}); !errors.Is(err, investigate.ErrPlanLimit) {
			t.Errorf("err = %v", err)
		}
	}
	if agent.runs != 1 || m.Reserve(1) == nil || m.Used().Tokens != 100 {
		t.Errorf("%d agents were started, used %+v", agent.runs, m.Used())
	}
	// Any other failure concerns only one agent.
	agent = &spender{err: errors.New("odd")}
	m = &investigate.Meter{Runner: agent, LimitUSD: 2}
	for range 2 {
		_, _ = m.Run(t.Context(), investigate.Task{})
	}
	if agent.runs != 2 {
		t.Error("one failure stopped the others")
	}
}
