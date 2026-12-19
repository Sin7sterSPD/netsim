package sim_test

import (
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// scheduled is an event to schedule: a name and a timestamp.
type scheduled struct {
	name string
	at   time.Duration
}

// record returns a callback that appends name to order when it executes.
func record(order *[]string, name string) sim.Callback {
	return func() { *order = append(*order, name) }
}

// S2: events with the same timestamp execute in the order they were
// scheduled, whatever else is in the queue. The scenarios include runs of
// consecutive same-time events, which a heap that ignored the tie-break
// would reorder.
func TestSameTimestampPreservesInsertionOrder(t *testing.T) {
	const ms = time.Millisecond
	scenarios := []struct {
		name   string
		events []scheduled // in scheduling order
		want   []string
	}{
		{
			name:   "only same-time events",
			events: []scheduled{{"A", 20 * ms}, {"B", 20 * ms}, {"C", 20 * ms}, {"D", 20 * ms}, {"E", 20 * ms}},
			want:   []string{"A", "B", "C", "D", "E"},
		},
		{
			name:   "same-time events interleaved with others",
			events: []scheduled{{"A", 20 * ms}, {"B", 10 * ms}, {"C", 20 * ms}, {"D", 0}, {"E", 20 * ms}},
			want:   []string{"D", "B", "A", "C", "E"},
		},
		{
			name:   "same-time events after earlier ones",
			events: []scheduled{{"A", 0}, {"B", 5 * ms}, {"C", 20 * ms}, {"D", 20 * ms}, {"E", 20 * ms}},
			want:   []string{"A", "B", "C", "D", "E"},
		},
		{
			name:   "two pairs at different times, scheduled alternately",
			events: []scheduled{{"A", 10 * ms}, {"C", 30 * ms}, {"B", 10 * ms}, {"D", 30 * ms}},
			want:   []string{"A", "B", "C", "D"},
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			s := newSim(t)
			var order []string
			for _, e := range sc.events {
				mustSchedule(t, s, e.name, e.at, record(&order, e.name))
			}

			if _, err := s.Run(); err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
			if !slices.Equal(order, sc.want) {
				t.Errorf("execution order = %v, want %v", order, sc.want)
			}
		})
	}
}

// S5: an event that a callback schedules for the current timestamp runs after
// every event already scheduled for that timestamp, even though the callback
// runs first among them.
func TestCallbackSchedulingAtCurrentTimestampRunsLast(t *testing.T) {
	s := newSim(t)
	var order []string
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		order = append(order, "A")
		mustSchedule(t, s, "F", 10*time.Millisecond, record(&order, "F"))
	})
	mustSchedule(t, s, "B", 10*time.Millisecond, record(&order, "B"))
	mustSchedule(t, s, "C", 10*time.Millisecond, record(&order, "C"))
	mustSchedule(t, s, "D", 20*time.Millisecond, record(&order, "D"))

	if _, err := s.Run(); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	want := []string{"A", "B", "C", "F", "D"}
	if !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}
