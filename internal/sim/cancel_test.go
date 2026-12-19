package sim_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// X1: a cancelled event never executes.
func TestCancelledEventNeverExecutes(t *testing.T) {
	s := newSim(t)
	ev := mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		t.Error("A executed after being cancelled")
	})
	if err := s.Cancel(ev.ID); err != nil {
		t.Fatalf("Cancel(A) error = %v, want nil", err)
	}

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if res != (sim.Result{Reason: sim.QueueExhausted, Executed: 0}) {
		t.Errorf("Run() = %+v, want {QueueExhausted 0}", res)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0: a cancelled event is no longer pending", got)
	}
}

// X3, X5: cancelling an event a second time reports ErrEventNotPending and
// changes nothing else.
func TestCancelTwiceReportsNotPending(t *testing.T) {
	s := newSim(t)
	a := mustSchedule(t, s, "A", 10*time.Millisecond, func() {})
	mustSchedule(t, s, "B", 20*time.Millisecond, func() {})
	if err := s.Cancel(a.ID); err != nil {
		t.Fatalf("Cancel(A) error = %v, want nil", err)
	}

	err := s.Cancel(a.ID)
	if !errors.Is(err, sim.ErrEventNotPending) {
		t.Errorf("second Cancel(A) error = %v, want ErrEventNotPending", err)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1: B must still be pending", got)
	}
}

// X2, X3: cancelling an ID that was never issued reports ErrEventNotFound.
// Cancelling an event that already executed reports ErrEventNotPending.
func TestCancelUnknownOrExecutedEventIsReported(t *testing.T) {
	s := newSim(t)
	for _, id := range []sim.EventID{0, 7} {
		if err := s.Cancel(id); !errors.Is(err, sim.ErrEventNotFound) {
			t.Errorf("Cancel(%d) on a fresh simulator error = %v, want ErrEventNotFound", id, err)
		}
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0", got)
	}

	ev := mustSchedule(t, s, "A", 10*time.Millisecond, func() {})
	if _, err := s.Step(); err != nil {
		t.Fatalf("Step() error = %v, want nil", err)
	}
	if err := s.Cancel(ev.ID); !errors.Is(err, sim.ErrEventNotPending) {
		t.Errorf("Cancel(A) after A executed error = %v, want ErrEventNotPending", err)
	}
}

// C6: cancelling an event never moves the clock, not even when the event is
// the earliest one pending.
func TestCancelEarliestEventDoesNotAdvanceClock(t *testing.T) {
	s := newSim(t)
	a := mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		t.Error("A executed after being cancelled")
	})
	mustSchedule(t, s, "B", 20*time.Millisecond, func() {})
	if err := s.Cancel(a.ID); err != nil {
		t.Fatalf("Cancel(A) error = %v, want nil", err)
	}
	if got := s.Now(); got != 0 {
		t.Errorf("Now() after Cancel(A) = %v, want 0", got)
	}

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if res != (sim.Result{Reason: sim.QueueExhausted, Executed: 1}) {
		t.Errorf("Run() = %+v, want {QueueExhausted 1}", res)
	}
	if got := s.Now(); got != 20*time.Millisecond {
		t.Errorf("Now() = %v, want 20ms", got)
	}
}

// X4: cancelling an event does not change the order in which the other events
// execute. Each case runs the same schedule with and without a cancellation.
func TestCancelDoesNotDisturbOtherEvents(t *testing.T) {
	events := []scheduled{
		{"A", 30 * time.Millisecond},
		{"B", 10 * time.Millisecond},
		{"C", 20 * time.Millisecond},
		{"D", 20 * time.Millisecond},
		{"E", 40 * time.Millisecond},
		{"F", 10 * time.Millisecond},
	}
	run := func(t *testing.T, cancel string) []string {
		t.Helper()
		s := newSim(t)
		var order []string
		for _, e := range events {
			ev := mustSchedule(t, s, e.name, e.at, record(&order, e.name))
			if e.name == cancel {
				if err := s.Cancel(ev.ID); err != nil {
					t.Fatalf("Cancel(%s) error = %v, want nil", e.name, err)
				}
			}
		}
		if _, err := s.Run(); err != nil {
			t.Fatalf("Run() error = %v, want nil", err)
		}
		return order
	}

	// Worked out by hand: by timestamp, ties in scheduling order.
	full := []string{"B", "F", "C", "D", "A", "E"}
	if got := run(t, ""); !slices.Equal(got, full) {
		t.Fatalf("execution order without cancellation = %v, want %v", got, full)
	}
	for _, victim := range []string{"B", "C", "D", "E"} {
		t.Run("cancel "+victim, func(t *testing.T) {
			var want []string
			for _, name := range full {
				if name != victim {
					want = append(want, name)
				}
			}
			if got := run(t, victim); !slices.Equal(got, want) {
				t.Errorf("execution order = %v, want %v", got, want)
			}
		})
	}
}

// X1: a callback can cancel a different pending event, which then never
// executes.
func TestCallbackCanCancelAnotherPendingEvent(t *testing.T) {
	s := newSim(t)
	var order []string
	b := mustSchedule(t, s, "B", 20*time.Millisecond, record(&order, "B"))
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		order = append(order, "A")
		if err := s.Cancel(b.ID); err != nil {
			t.Errorf("Cancel(B) from A's callback error = %v, want nil", err)
		}
	})
	mustSchedule(t, s, "C", 20*time.Millisecond, record(&order, "C"))

	if _, err := s.Run(); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := []string{"A", "C"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}

// X1, L2: cancelling every event leaves an empty simulation: nothing pending,
// nothing executed, and the clock unmoved. Cancelled events are not counted
// as executed.
func TestCancellingEveryEventLeavesEmptySimulation(t *testing.T) {
	s := newSim(t)
	for _, e := range []scheduled{
		{"A", 30 * time.Millisecond},
		{"B", 10 * time.Millisecond},
		{"C", 20 * time.Millisecond},
	} {
		ev := mustSchedule(t, s, e.name, e.at, func() {
			t.Errorf("%s executed after being cancelled", e.name)
		})
		if err := s.Cancel(ev.ID); err != nil {
			t.Fatalf("Cancel(%s) error = %v, want nil", e.name, err)
		}
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0", got)
	}
	if got := s.Now(); got != 0 {
		t.Errorf("Now() = %v, want 0", got)
	}

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if res != (sim.Result{Reason: sim.QueueExhausted, Executed: 0}) {
		t.Errorf("Run() = %+v, want {QueueExhausted 0}", res)
	}
	if got := s.Cancelled(); got != 3 {
		t.Errorf("Cancelled() = %d, want 3", got)
	}
	if got := s.Executed(); got != 0 {
		t.Errorf("Executed() = %d, want 0: cancelled events are not executed", got)
	}
}
