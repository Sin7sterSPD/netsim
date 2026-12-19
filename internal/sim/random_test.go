package sim_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// draws returns the first n random numbers of a simulator built with opts.
func draws(t *testing.T, n int, opts ...sim.Option) []uint64 {
	t.Helper()
	s := newSim(t, opts...)
	out := make([]uint64, n)
	for i := range out {
		out[i] = s.RNG().Uint64()
	}
	return out
}

// G1: simulators with the same seed produce the same random numbers, the
// default seed is deterministic, and different seeds give different numbers.
func TestSeededRandomSequenceIsReproducible(t *testing.T) {
	if a, b := draws(t, 8, sim.WithSeed(42)), draws(t, 8, sim.WithSeed(42)); !slices.Equal(a, b) {
		t.Errorf("seed 42 gave %v then %v, want identical draws", a, b)
	}
	if a, b := draws(t, 8), draws(t, 8); !slices.Equal(a, b) {
		t.Errorf("default seed gave %v then %v, want identical draws", a, b)
	}
	if a, b := draws(t, 8, sim.WithSeed(42)), draws(t, 8, sim.WithSeed(43)); slices.Equal(a, b) {
		t.Errorf("seeds 42 and 43 gave the same draws %v, want different", a)
	}
}

// canonicalTrace encodes executed events in the canonical form: one JSON
// object per line, with the timestamp as an integer number of nanoseconds.
func canonicalTrace(t *testing.T, events []sim.Event) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, ev := range events {
		if err := enc.Encode(ev); err != nil {
			t.Fatalf("encoding event %+v: %v", ev, err)
		}
	}
	return buf.Bytes()
}

// runSeededScenario runs the same random scenario on s. Each event draws a
// delay and, until a fixed depth, schedules two children at that delay, so
// the whole execution order depends on the random numbers. It returns what
// each callback observed, in execution order.
func runSeededScenario(s *sim.Simulator) []string {
	var order []string
	const maxDepth = 7
	var spawn func(name string, depth int)
	spawn = func(name string, depth int) {
		delay := time.Duration(s.RNG().Int64N(1_000)) * time.Microsecond
		_, err := s.ScheduleAfter(name, delay, func() {
			order = append(order, name+"@"+s.Now().String())
			if depth < maxDepth {
				spawn(name+"l", depth+1)
				spawn(name+"r", depth+1)
			}
		})
		if err != nil {
			panic(err)
		}
	}
	for _, name := range []string{"a", "b", "c"} {
		spawn(name, 0)
	}
	if _, err := s.Run(); err != nil {
		panic(err)
	}
	return order
}

// G4: the same scenario with the same seed produces byte-identical canonical
// traces, and the canonical form is exactly as documented.
func TestIdenticalSeededScenariosProduceIdenticalCanonicalTraces(t *testing.T) {
	tracedScenario := func(seed uint64) []byte {
		var trace []sim.Event
		s := newSim(t, sim.WithSeed(seed), sim.WithTracer(func(ev sim.Event) {
			trace = append(trace, ev)
		}))
		runSeededScenario(s)
		return canonicalTrace(t, trace)
	}

	first := tracedScenario(42)
	second := tracedScenario(42)
	if !bytes.Equal(first, second) {
		t.Errorf("two runs with seed 42 differ:\n%s\n---\n%s", first, second)
	}
	if len(first) == 0 || bytes.Contains(first, []byte("error")) {
		t.Fatalf("trace is empty or malformed: %q", first)
	}
	other := tracedScenario(43)
	if bytes.Equal(first, other) {
		t.Errorf("seeds 42 and 43 produced the same trace, want different")
	}
}

// G3: separately created simulators do not share a random generator, a clock,
// a queue or an ID space.
func TestSimulatorsHaveIndependentState(t *testing.T) {
	a := newSim(t, sim.WithSeed(7))
	b := newSim(t, sim.WithSeed(7))
	untouched := draws(t, 1, sim.WithSeed(7))[0] // first draw of a fresh simulator

	for i := 0; i < 25; i++ {
		a.RNG().Uint64()
	}
	if got := b.RNG().Uint64(); got != untouched {
		t.Errorf("first draw of an untouched simulator = %d after another drew 25 numbers, want %d", got, untouched)
	}

	var order []string
	evA := mustSchedule(t, a, "A", 10*time.Millisecond, record(&order, "A"))
	if _, err := a.Run(); err != nil {
		t.Fatalf("a.Run() error = %v, want nil", err)
	}
	if b.Now() != 0 || b.Pending() != 0 || b.Executed() != 0 {
		t.Errorf("fresh simulator b after a ran: Now=%v Pending=%d Executed=%d, want 0/0/0", b.Now(), b.Pending(), b.Executed())
	}

	evB := mustSchedule(t, b, "B", 5*time.Millisecond, record(&order, "B"))
	if _, err := b.Run(); err != nil {
		t.Fatalf("b.Run() error = %v, want nil", err)
	}
	if a.Now() != 10*time.Millisecond || a.Executed() != 1 {
		t.Errorf("a after b ran: Now=%v Executed=%d, want 10ms/1: b must not touch a", a.Now(), a.Executed())
	}
	if b.Now() != 5*time.Millisecond {
		t.Errorf("b.Now() = %v, want 5ms", b.Now())
	}
	if want := []string{"A", "B"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if evA.ID != 1 || evB.ID != 1 {
		t.Errorf("event IDs = %d and %d, want 1 and 1: IDs are unique per simulator", evA.ID, evB.ID)
	}
}

// T6: the canonical trace encoding is one JSON object per line, in order,
// with the keys id, name and time_ns and the timestamp as an integer.
func TestCanonicalTraceEncoding(t *testing.T) {
	got := canonicalTrace(t, []sim.Event{
		{ID: 1, Name: "A", Time: 0},
		{ID: 2, Name: "B", Time: 10 * time.Millisecond},
	})
	want := "{\"id\":1,\"name\":\"A\",\"time_ns\":0}\n" +
		"{\"id\":2,\"name\":\"B\",\"time_ns\":10000000}\n"
	if string(got) != want {
		t.Errorf("canonical trace = %q, want %q", got, want)
	}
}

// T4: enabling tracing does not change what the simulation does.
func TestTracingDoesNotChangeSimulationBehavior(t *testing.T) {
	var trace []sim.Event
	untraced := newSim(t, sim.WithSeed(42))
	traced := newSim(t, sim.WithSeed(42), sim.WithTracer(func(ev sim.Event) {
		trace = append(trace, ev)
	}))

	want := runSeededScenario(untraced)
	got := runSeededScenario(traced)
	if !slices.Equal(got, want) {
		t.Errorf("traced execution order = %v, want the untraced order %v", got, want)
	}
	if len(trace) != len(want) {
		t.Errorf("tracer received %d events, want %d", len(trace), len(want))
	}
	if a, b := untraced.RNG().Uint64(), traced.RNG().Uint64(); a != b {
		t.Errorf("next random number after the run = %d traced vs %d untraced, want equal", b, a)
	}
}
