package investigate

import (
	"context"
	"errors"
	"regexp"
	"sync"
)

// Reasons why no more agents start in a run.
var (
	// ErrPlanLimit is returned by a Runner if the person's plan or account is
	// used up, so that every other agent would fail too.
	ErrPlanLimit = errors.New("the usage limit of your plan is reached")
	// ErrRunLimit says that the run has cost what it may.
	ErrRunLimit = errors.New("the limit for this run is reached")
)

var planLimit = regexp.MustCompile(`(?i)usage limit|hit your .{0,20}limit|(hour|daily|weekly|monthly|session) limit|quota|insufficient (balance|credit|funds)|credit balance|out of credits`)

// IsPlanLimit reports whether a provider's message means that a plan is used
// up. Too many requests at once is something else: that passes.
func IsPlanLimit(message string) bool { return planLimit.MatchString(message) }

// Usage is what agents used.
type Usage struct {
	// CostUSD is what it would cost at API prices, as far as they are known.
	CostUSD float64
	Tokens  int64
}

// Meter is a Runner that adds up what the agents of a run use. It starts no
// more of them once the run or the person's plan has reached its limit.
type Meter struct {
	Runner Runner
	// LimitUSD is what all agents may cost together. An agent that is running
	// when it is reached can still go a little over it.
	LimitUSD float64

	mu      sync.Mutex
	used    Usage
	stopped error
}

// Run implements Runner.
func (m *Meter) Run(ctx context.Context, task Task) (Reply, error) {
	left, err := m.left()
	if err != nil {
		return Reply{}, err
	}
	task.LimitUSD = left
	reply, err := m.Runner.Run(ctx, task)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.used.CostUSD += reply.CostUSD
	m.used.Tokens += reply.Tokens
	switch {
	case errors.Is(err, ErrPlanLimit):
		m.stopped = err
	case err != nil && m.used.CostUSD >= m.LimitUSD:
		err = ErrRunLimit // whatever it says, that is why it was cut off
	}
	return reply, err
}

func (m *Meter) left() (float64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped == nil && m.used.CostUSD >= m.LimitUSD {
		m.stopped = ErrRunLimit
	}
	return m.LimitUSD - m.used.CostUSD, m.stopped
}

// Reserve says whether there is room for work that may cost this much. If not,
// it is better not to begin: an agent that is cut off has nothing to show.
func (m *Meter) Reserve(usd float64) error {
	left, err := m.left()
	if err == nil && left < min(usd, m.LimitUSD) {
		return ErrRunLimit
	}
	return err
}

// Used returns what was used so far.
func (m *Meter) Used() Usage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.used
}
