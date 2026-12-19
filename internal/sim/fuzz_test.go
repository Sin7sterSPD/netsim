package sim_test

import (
	"errors"
	"fmt"
	"math"
	"testing"
	"time"

	"netsim/internal/sim"
)

// FuzzScheduler feeds the engine byte strings that decode to scripts of
// scheduling, cancellation and execution operations, and checks the engine's
// invariants and its handling of invalid input.
//
// An input is a budget byte followed by operations of three bytes each:
// kind, a and b. Two bounds keep every fuzzed simulation small, so that
// fuzzing cannot build an unbounded run:
//
//   - at most maxFuzzOps operations are decoded from one input;
//   - the event budget of one execution call is at most maxFuzzBudget.
//
// No fuzzed callback ever schedules another event, so an input can create at
// most one event per operation.
//
// Checked after every operation:
//
//   - every executed event was scheduled, exactly once;
//   - a cancelled event never executes;
//   - time never goes backwards, and Now equals the last executed event's time;
//   - every issued event is exactly one of executed, cancelled or pending;
//   - invalid input is reported with the documented error, never a panic.
//
// The fuzzing engine writes any input that fails to testdata/fuzz, where it
// is replayed by every later `go test`.
func FuzzScheduler(f *testing.F) {
	for _, seed := range fuzzSeedCorpus {
		f.Add(seed)
	}
	f.Fuzz(fuzzScheduler)
}

const (
	maxFuzzOps    = 64 // operations decoded from one input
	maxFuzzBudget = 32 // largest event budget of one execution call
)

// fuzzPanic is thrown by the panicking callback that a fuzz script can
// schedule.
var fuzzPanic = errors.New("fuzz callback panic")

// fuzzSeedCorpus is run by every `go test`. Each entry exercises one kind of
// operation or one documented error.
var fuzzSeedCorpus = [][]byte{
	{},                              // no input at all
	{0},                             // a budget byte and nothing else
	{0, 4, 0, 0},                    // Step on an empty simulator
	{0, 8, 0, 0},                    // Run on an empty simulator
	{0, 0, 5, 0, 4, 0, 0},           // schedule, then Step
	{0, 0, 5, 0, 3, 0, 1},           // schedule, then cancel while pending
	{0, 0, 5, 0, 4, 0, 0, 3, 0, 1},  // schedule, Step, cancel after execution
	{0, 0, 3, 1},                    // schedule with a nil callback
	{0, 1, 255, 0},                  // absolute schedule at a negative time
	{0, 0, 5, 0, 4, 0, 0, 1, 2, 0},  // absolute schedule in the past
	{0, 0, 5, 0, 4, 0, 0, 2, 0, 1},  // relative schedule that overflows the clock
	{0, 6, 255, 0},                  // RunUntil before the current time
	{0, 7, 0, 0, 8, 0, 0, 8, 0, 0},  // Stop outside a callback, then two Runs
	{0, 9, 1, 0, 8, 0, 0},           // a callback that runs the engine again
	{0, 10, 1, 0, 0, 2, 0, 8, 0, 0}, // a callback that stops the run
	{0, 11, 1, 0, 0, 2, 0, 8, 0, 0}, // a callback that cancels another event
	{0, 12, 1, 0, 8, 0, 0, 8, 0, 0}, // a callback that panics
	{31, 0, 1, 0, 0, 1, 0, 0, 1, 0, 8, 0, 0, 8, 0, 0}, // budget used up, then resumed
	{7, 0, 3, 0, 0, 7, 0, 0, 7, 0, 3, 0, 2, 9, 4, 0, 12, 2, 1, 8, 0, 0, 5, 9, 0, 7, 0, 0, 8, 0, 0, 6, 200, 3, 1, 9, 1},
}

func fuzzScheduler(t *testing.T, data []byte) {
	if len(data) == 0 {
		data = []byte{0}
	}
	d := newDriver(t, sim.WithMaxEvents(1+int(data[0])%maxFuzzBudget))

	rest := data[1:]
	for ops := 1; len(rest) >= 3 && ops <= maxFuzzOps; ops++ {
		kind, a, b := rest[0], rest[1], rest[2]
		rest = rest[3:]
		applyFuzzOp(t, d, kind, a, b)
		checkFuzzInvariants(t, d, fmt.Sprintf("operation %d (kind %d, a %d, b %d)", ops, kind, a, b))
	}

	// Drain whatever is left.
	for round := 0; round <= 4*maxFuzzOps; round++ {
		if fuzzExec(t, d, d.s.Run) {
			break
		}
		if round == 4*maxFuzzOps {
			t.Fatalf("the queue did not drain in %d runs", 4*maxFuzzOps)
		}
	}
	checkFuzzInvariants(t, d, "after draining")
}

// applyFuzzOp performs one operation of the fuzz script.
func applyFuzzOp(t *testing.T, d *driver, kind, a, b byte) {
	t.Helper()
	delay := time.Duration(a) * quantum
	switch kind % 13 {
	case 0: // relative schedule, half of the time without a callback
		var cb sim.Callback
		if b%2 == 0 {
			cb = func() {}
		}
		fuzzScheduleAfter(t, d, "rel", delay, cb)
	case 1: // absolute schedule, possibly at a negative or past time
		fuzzScheduleAt(t, d, "abs", time.Duration(int8(a))*quantum)
	case 2: // relative schedule with a huge delay, which may overflow the clock
		huge := time.Duration(math.MaxInt64) - time.Duration(b)*quantum + time.Duration(a%2)
		fuzzScheduleAfter(t, d, "huge", huge, func() {})
	case 3: // cancel any ID from 0 to 255
		d.cancel(sim.EventID(b)) // d.cancel fails the test on an unexpected error
	case 4: // Step
		fuzzExec(t, d, d.s.Step)
	case 5: // RunUntil at a boundary relative to now: always valid
		fuzzExec(t, d, func() (sim.Result, error) { return d.s.RunUntil(d.s.Now() + delay) })
	case 6: // RunUntil at an absolute boundary, possibly before now
		fuzzExec(t, d, func() (sim.Result, error) { return d.s.RunUntil(time.Duration(int8(a)) * quantum) })
	case 7: // Stop outside any callback
		d.s.Stop()
	case 8: // Run
		fuzzExec(t, d, d.s.Run)
	case 9: // an event whose callback runs the engine again: must be rejected
		var inner error
		fuzzScheduleAfter(t, d, "reentrant", delay, func() {
			switch b % 3 {
			case 0:
				_, inner = d.s.Run()
			case 1:
				_, inner = d.s.Step()
			case 2:
				_, inner = d.s.RunUntil(d.s.Now())
			}
			if !errors.Is(inner, sim.ErrReentrant) {
				t.Errorf("execution call from a callback error = %v, want ErrReentrant", inner)
			}
		})
	case 10: // an event whose callback stops the run
		fuzzScheduleAfter(t, d, "stopper", delay, func() { d.s.Stop() })
	case 11: // an event whose callback cancels another event
		fuzzScheduleAfter(t, d, "canceller", delay, func() { d.cancel(sim.EventID(b)) })
	case 12: // an event whose callback panics
		fuzzScheduleAfter(t, d, "panicker", delay, func() { panic(fuzzPanic) })
	}
}

// fuzzScheduleAfter schedules a relative event and accepts only the
// documented outcomes.
func fuzzScheduleAfter(t *testing.T, d *driver, name string, delay time.Duration, cb sim.Callback) {
	t.Helper()
	ev, err := d.s.ScheduleAfter(name, delay, cb)
	if err != nil {
		if !errors.Is(err, sim.ErrNilCallback) && !errors.Is(err, sim.ErrNegativeDelay) && !errors.Is(err, sim.ErrTimeOverflow) {
			t.Fatalf("ScheduleAfter(%s, %v) error = %v, want nil, ErrNilCallback, ErrNegativeDelay or ErrTimeOverflow", name, delay, err)
		}
		if ev != (sim.Event{}) {
			t.Fatalf("ScheduleAfter(%s, %v) = %+v together with error %v, want the zero Event", name, delay, ev, err)
		}
		return
	}
	d.issued = append(d.issued, ev.ID)
	d.scheduled[ev.ID] = true
}

// fuzzScheduleAt schedules an absolute event and accepts only the documented
// outcomes.
func fuzzScheduleAt(t *testing.T, d *driver, name string, at time.Duration) {
	t.Helper()
	ev, err := d.s.ScheduleAt(name, at, func() {})
	if err != nil {
		if !errors.Is(err, sim.ErrNegativeTimestamp) && !errors.Is(err, sim.ErrScheduleInPast) {
			t.Fatalf("ScheduleAt(%s, %v) error = %v, want nil, ErrNegativeTimestamp or ErrScheduleInPast", name, at, err)
		}
		if ev != (sim.Event{}) {
			t.Fatalf("ScheduleAt(%s, %v) = %+v together with error %v, want the zero Event", name, at, ev, err)
		}
		return
	}
	d.issued = append(d.issued, ev.ID)
	d.scheduled[ev.ID] = true
}

// tryExec calls exec and returns its outcome, or the value it panicked with.
func tryExec(exec func() (sim.Result, error)) (res sim.Result, err error, panicked any) {
	defer func() { panicked = recover() }()
	res, err = exec()
	return res, err, nil
}

// fuzzExec calls one execution operation. A panic from the fuzz script's own
// panicking callback is recovered, any other panic is a failure. After such a
// panic the simulator must be usable again at once. It reports whether the
// call ended because the queue is empty.
func fuzzExec(t *testing.T, d *driver, exec func() (sim.Result, error)) bool {
	t.Helper()
	for attempt := 0; ; attempt++ {
		if attempt > 4*maxFuzzOps {
			t.Fatalf("execution calls did not settle in %d attempts", 4*maxFuzzOps)
		}
		res, err, panicked := tryExec(exec)
		if panicked == nil {
			if err != nil && !errors.Is(err, sim.ErrBoundaryInPast) {
				t.Fatalf("execution call error = %v, want nil or ErrBoundaryInPast", err)
			}
			if err != nil && res != (sim.Result{}) {
				t.Fatalf("execution call = %+v together with error %v, want the zero Result", res, err)
			}
			return res.Reason == sim.QueueExhausted
		}
		if panicked != fuzzPanic {
			t.Fatalf("execution call panicked with %v, want no panic", panicked)
		}
		// A callback panicked. Stepping once proves the engine was not left
		// marked as running: a stuck engine answers ErrReentrant.
		fuzzExec(t, d, d.s.Step)
	}
}

// checkFuzzInvariants checks the engine's invariants through its public API.
func checkFuzzInvariants(t *testing.T, d *driver, where string) {
	t.Helper()
	checkTrace(t, where, d.trace, d.scheduled, d.cancelled, d.s.Now())
	if got, want := d.s.Executed()+d.s.Cancelled()+d.s.Pending(), len(d.scheduled); got != want {
		t.Fatalf("%s: %d events executed, cancelled or pending, but %d were scheduled", where, got, want)
	}
	if got, want := len(d.trace), d.s.Executed(); got != want {
		t.Fatalf("%s: tracer saw %d events, Executed() says %d", where, got, want)
	}
	d.pendingIDs() // fails the test if the simulator disagrees with the driver
}
