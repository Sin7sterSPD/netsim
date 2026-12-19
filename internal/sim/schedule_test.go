package sim_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"netsim/internal/sim"
)

// mustSchedule schedules an event at an absolute time, failing the test if
// the schedule is rejected.
func mustSchedule(t *testing.T, s *sim.Simulator, name string, at time.Duration, cb sim.Callback) sim.Event {
	t.Helper()
	ev, err := s.ScheduleAt(name, at, cb)
	if err != nil {
		t.Fatalf("ScheduleAt(%s) error = %v, want nil", name, err)
	}
	return ev
}

// S3, S6: scheduling before the current simulated time is rejected and
// changes nothing. Scheduling exactly at the current time is allowed.
func TestScheduleAtBeforeNowIsRejected(t *testing.T) {
	s := newSim(t)
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {})
	if _, err := s.Step(); err != nil {
		t.Fatalf("Step() error = %v, want nil", err)
	}

	ev, err := s.ScheduleAt("B", 9*time.Millisecond, func() {
		t.Error("B executed, but it was scheduled in the past")
	})
	if !errors.Is(err, sim.ErrScheduleInPast) {
		t.Errorf("ScheduleAt(B at 9ms) error = %v, want ErrScheduleInPast", err)
	}
	if ev != (sim.Event{}) {
		t.Errorf("ScheduleAt(B) event = %+v, want the zero Event", ev)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0: a rejected schedule must queue nothing", got)
	}

	// At the current time is fine, and the rejected schedule must not have
	// consumed an ID.
	ev, err = s.ScheduleAt("C", 10*time.Millisecond, func() {})
	if err != nil {
		t.Fatalf("ScheduleAt(C at 10ms, the current time) error = %v, want nil", err)
	}
	if ev.ID != 2 {
		t.Errorf("C ID = %d, want 2: a rejected schedule must not consume an ID", ev.ID)
	}
}

// C4, S6: a negative delay is rejected and changes nothing.
func TestScheduleAfterNegativeDelayIsRejected(t *testing.T) {
	s := newSim(t)
	ev, err := s.ScheduleAfter("A", -time.Nanosecond, func() {
		t.Error("A executed, but it had a negative delay")
	})
	if !errors.Is(err, sim.ErrNegativeDelay) {
		t.Errorf("ScheduleAfter(A, -1ns) error = %v, want ErrNegativeDelay", err)
	}
	if ev != (sim.Event{}) {
		t.Errorf("ScheduleAfter(A) event = %+v, want the zero Event", ev)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0: a rejected schedule must queue nothing", got)
	}
	if ev := mustSchedule(t, s, "B", 0, func() {}); ev.ID != 1 {
		t.Errorf("B ID = %d, want 1: a rejected schedule must not consume an ID", ev.ID)
	}
}

// C4, S6: a negative timestamp is rejected and changes nothing.
func TestScheduleAtNegativeTimestampIsRejected(t *testing.T) {
	s := newSim(t)
	ev, err := s.ScheduleAt("A", -time.Millisecond, func() {
		t.Error("A executed, but it had a negative timestamp")
	})
	if !errors.Is(err, sim.ErrNegativeTimestamp) {
		t.Errorf("ScheduleAt(A at -1ms) error = %v, want ErrNegativeTimestamp", err)
	}
	if ev != (sim.Event{}) {
		t.Errorf("ScheduleAt(A) event = %+v, want the zero Event", ev)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0: a rejected schedule must queue nothing", got)
	}
}

// C5, S6: a relative schedule whose timestamp does not fit in the clock is
// rejected and changes nothing. The largest representable timestamp is fine.
func TestScheduleAfterOverflowIsRejected(t *testing.T) {
	s := newSim(t)
	mustSchedule(t, s, "A", time.Nanosecond, func() {})
	if _, err := s.Step(); err != nil {
		t.Fatalf("Step() error = %v, want nil", err)
	}

	// Now is 1ns, so 1ns + (MaxInt64-1)ns is MaxInt64: still representable.
	if _, err := s.ScheduleAfter("B", time.Duration(math.MaxInt64-1), func() {}); err != nil {
		t.Fatalf("ScheduleAfter(B) error = %v, want nil", err)
	}

	ev, err := s.ScheduleAfter("C", time.Duration(math.MaxInt64), func() {
		t.Error("C executed, but its timestamp overflowed")
	})
	if !errors.Is(err, sim.ErrTimeOverflow) {
		t.Errorf("ScheduleAfter(C) error = %v, want ErrTimeOverflow", err)
	}
	if ev != (sim.Event{}) {
		t.Errorf("ScheduleAfter(C) event = %+v, want the zero Event", ev)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1: only B may be queued", got)
	}
}

// S4, S6: a nil callback is rejected by both scheduling operations and
// changes nothing.
func TestScheduleNilCallbackIsRejected(t *testing.T) {
	s := newSim(t)
	schedules := map[string]func() (sim.Event, error){
		"ScheduleAt":    func() (sim.Event, error) { return s.ScheduleAt("A", time.Millisecond, nil) },
		"ScheduleAfter": func() (sim.Event, error) { return s.ScheduleAfter("A", time.Millisecond, nil) },
	}
	for name, schedule := range schedules {
		ev, err := schedule()
		if !errors.Is(err, sim.ErrNilCallback) {
			t.Errorf("%s(nil) error = %v, want ErrNilCallback", name, err)
		}
		if ev != (sim.Event{}) {
			t.Errorf("%s(nil) event = %+v, want the zero Event", name, ev)
		}
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0: a rejected schedule must queue nothing", got)
	}
	if ev := mustSchedule(t, s, "B", 0, func() {}); ev.ID != 1 {
		t.Errorf("B ID = %d, want 1: a rejected schedule must not consume an ID", ev.ID)
	}
}
