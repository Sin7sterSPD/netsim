package sim_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// T1, T2: a tracer receives every executed event, in execution order, as its
// ID, name and simulated timestamp. It runs before the event's callback, with
// the clock already at the event's time. Cancelled events are not traced.
func TestTracerReceivesExecutedEvents(t *testing.T) {
	var trace []sim.Event     // records, in trace order
	var clock []time.Duration // Now() observed by the tracer
	var seen []int            // trace length observed by each callback
	var s *sim.Simulator
	s = newSim(t, sim.WithTracer(func(ev sim.Event) {
		trace = append(trace, ev)
		clock = append(clock, s.Now())
	}))

	mustSchedule(t, s, "A", 10*time.Millisecond, func() { seen = append(seen, len(trace)) })
	mustSchedule(t, s, "B", 20*time.Millisecond, func() { seen = append(seen, len(trace)) })
	c := mustSchedule(t, s, "C", 20*time.Millisecond, func() { seen = append(seen, len(trace)) })
	if err := s.Cancel(c.ID); err != nil {
		t.Fatalf("Cancel(C) error = %v, want nil", err)
	}

	if _, err := s.Run(); err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	wantTrace := []sim.Event{
		{ID: 1, Name: "A", Time: 10 * time.Millisecond},
		{ID: 2, Name: "B", Time: 20 * time.Millisecond},
	}
	if !slices.Equal(trace, wantTrace) {
		t.Errorf("trace = %+v, want %+v", trace, wantTrace)
	}
	if want := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}; !slices.Equal(clock, want) {
		t.Errorf("clock seen by the tracer = %v, want %v", clock, want)
	}
	if want := []int{1, 2}; !slices.Equal(seen, want) {
		t.Errorf("trace length seen by callbacks = %v, want %v: the tracer runs first", seen, want)
	}
}

// T1: a tracer that is not a function cannot be installed: New fails instead
// of creating a simulator that silently traces nothing.
func TestWithTracerRejectsNil(t *testing.T) {
	s, err := sim.New(sim.WithTracer(nil))
	if !errors.Is(err, sim.ErrNilTracer) {
		t.Errorf("New(WithTracer(nil)) error = %v, want ErrNilTracer", err)
	}
	if s != nil {
		t.Errorf("New(WithTracer(nil)) simulator = %v, want nil", s)
	}
}
