package sim_test

import (
	"errors"
	"testing"

	"netsim/internal/sim"
)

// startZeroDelayChain schedules an event that reschedules itself at the
// current time forever. It returns a counter of how many times it ran.
func startZeroDelayChain(t *testing.T, s *sim.Simulator) *int {
	t.Helper()
	links := new(int)
	var relink func()
	relink = func() {
		*links++
		if _, err := s.ScheduleAfter("tick", 0, relink); err != nil {
			t.Errorf("ScheduleAfter(tick) error = %v, want nil", err)
		}
	}
	mustSchedule(t, s, "tick", 0, relink)
	return links
}

// L1: the default event budget is finite. With no WithMaxEvents option, an
// infinite chain of zero-delay events stops after DefaultMaxEvents
// executions.
func TestDefaultEventBudgetIsFinite(t *testing.T) {
	if sim.DefaultMaxEvents <= 0 {
		t.Fatalf("DefaultMaxEvents = %d, want a positive number", sim.DefaultMaxEvents)
	}
	s := newSim(t)
	links := startZeroDelayChain(t, s)

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.EventBudgetExhausted, Executed: sim.DefaultMaxEvents}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if *links != sim.DefaultMaxEvents {
		t.Errorf("chain ran %d links, want %d", *links, sim.DefaultMaxEvents)
	}
}

// L1: the event budget must be positive. A non-positive budget is rejected
// when the simulator is created.
func TestWithMaxEventsMustBePositive(t *testing.T) {
	for _, n := range []int{0, -1} {
		s, err := sim.New(sim.WithMaxEvents(n))
		if !errors.Is(err, sim.ErrInvalidMaxEvents) {
			t.Errorf("New(WithMaxEvents(%d)) error = %v, want ErrInvalidMaxEvents", n, err)
		}
		if s != nil {
			t.Errorf("New(WithMaxEvents(%d)) simulator = %v, want nil", n, s)
		}
	}
}
