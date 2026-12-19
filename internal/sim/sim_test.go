package sim_test

import (
	"maps"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// newSim returns a simulator built with opts, failing the test if
// construction fails.
func newSim(t *testing.T, opts ...sim.Option) *sim.Simulator {
	t.Helper()
	s, err := sim.New(opts...)
	if err != nil {
		t.Fatalf("sim.New() error = %v, want nil", err)
	}
	return s
}

// C1: a new simulator's clock reads 0.
func TestNewSimulatorClockStartsAtZero(t *testing.T) {
	s := newSim(t)
	if got := s.Now(); got != 0 {
		t.Errorf("Now() = %v, want 0", got)
	}
}

// R1, C2: Step executes exactly one event when one is pending, and the clock
// jumps to that event's timestamp.
func TestStepExecutesOneEventAndAdvancesClock(t *testing.T) {
	s := newSim(t)
	calls := 0
	if _, err := s.ScheduleAt("A", 10*time.Millisecond, func() { calls++ }); err != nil {
		t.Fatalf("ScheduleAt() error = %v, want nil", err)
	}

	res, err := s.Step()
	if err != nil {
		t.Fatalf("Step() error = %v, want nil", err)
	}
	if calls != 1 {
		t.Errorf("callback called %d times, want 1", calls)
	}
	if res.Executed != 1 {
		t.Errorf("Step() Executed = %d, want 1", res.Executed)
	}
	if got := s.Now(); got != 10*time.Millisecond {
		t.Errorf("Now() = %v, want 10ms", got)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0", got)
	}
}

// S2, C3: events scheduled at 30, 10 and 20 ms execute at 10, 20 and 30 ms.
// Each callback records the name and the clock it observes.
func TestRunExecutesEventsInTimestampOrder(t *testing.T) {
	s := newSim(t)
	var order []string
	record := func(name string) sim.Callback {
		return func() { order = append(order, name+"@"+s.Now().String()) }
	}
	for _, e := range []struct {
		name string
		at   time.Duration
	}{
		{"A", 30 * time.Millisecond},
		{"B", 10 * time.Millisecond},
		{"C", 20 * time.Millisecond},
	} {
		if _, err := s.ScheduleAt(e.name, e.at, record(e.name)); err != nil {
			t.Fatalf("ScheduleAt(%s) error = %v, want nil", e.name, err)
		}
	}

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	want := []string{"B@10ms", "C@20ms", "A@30ms"}
	if !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if res.Executed != len(want) {
		t.Errorf("Run() Executed = %d, want %d", res.Executed, len(want))
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() after Run = %d, want 0", got)
	}
}

// S1: ScheduleAfter measures its delay from the current simulated time, also
// when it is called from inside a callback.
func TestScheduleAfterUsesCurrentSimulatedTime(t *testing.T) {
	s := newSim(t)
	var order []string                // name and observed clock, in execution order
	due := map[string]time.Duration{} // name -> scheduled timestamp
	schedule := func(name string, delay time.Duration) {
		t.Helper()
		ev, err := s.ScheduleAfter(name, delay, func() {
			order = append(order, name+"@"+s.Now().String())
		})
		if err != nil {
			t.Fatalf("ScheduleAfter(%s) error = %v, want nil", name, err)
		}
		due[name] = ev.Time
	}

	// A is scheduled at t=0, so "5ms from now" is 5ms for it. Its callback
	// runs at 5ms, so for the events it schedules "5ms from now" is 10ms and
	// "0 from now" is 5ms, the current time.
	evA, err := s.ScheduleAfter("A", 5*time.Millisecond, func() {
		order = append(order, "A@"+s.Now().String())
		schedule("B", 5*time.Millisecond)
		schedule("C", 0)
	})
	if err != nil {
		t.Fatalf("ScheduleAfter(A) error = %v, want nil", err)
	}
	due["A"] = evA.Time

	if _, err := s.Run(); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := []string{"A@5ms", "C@5ms", "B@10ms"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	wantDue := map[string]time.Duration{
		"A": 5 * time.Millisecond,
		"B": 10 * time.Millisecond,
		"C": 5 * time.Millisecond,
	}
	if !maps.Equal(due, wantDue) {
		t.Errorf("scheduled timestamps = %v, want %v", due, wantDue)
	}
}
