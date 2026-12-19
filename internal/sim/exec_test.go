package sim_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// R2, R5: an empty simulation terminates immediately. Nothing executes, the
// clock does not move, and the reason is QueueExhausted.
func TestRunOnEmptySimulationReportsQueueExhausted(t *testing.T) {
	s := newSim(t)

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	want := sim.Result{Reason: sim.QueueExhausted, Executed: 0}
	if res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if got := s.Now(); got != 0 {
		t.Errorf("Now() = %v, want 0", got)
	}
	if got := s.Pending(); got != 0 {
		t.Errorf("Pending() = %d, want 0", got)
	}
}

// R1, R5: Step executes exactly one event even when more are pending. The
// rest stay pending in order. While events remain the reason reports the
// one-event budget as exhausted; once the queue is empty it is
// QueueExhausted.
func TestStepExecutesExactlyOneEventAndLeavesTheRest(t *testing.T) {
	s := newSim(t)
	var order []string
	record := func(name string) sim.Callback {
		return func() { order = append(order, name) }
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

	steps := []struct {
		ran     string
		now     time.Duration
		pending int
		reason  sim.Reason
	}{
		{"B", 10 * time.Millisecond, 2, sim.EventBudgetExhausted},
		{"C", 20 * time.Millisecond, 1, sim.EventBudgetExhausted},
		{"A", 30 * time.Millisecond, 0, sim.QueueExhausted},
	}
	for i, want := range steps {
		res, err := s.Step()
		if err != nil {
			t.Fatalf("Step() #%d error = %v, want nil", i+1, err)
		}
		wantRes := sim.Result{Reason: want.reason, Executed: 1}
		if res != wantRes {
			t.Errorf("Step() #%d = %+v, want %+v", i+1, res, wantRes)
		}
		if len(order) != i+1 || order[i] != want.ran {
			t.Errorf("after Step #%d, executed = %v, want %q last", i+1, order, want.ran)
		}
		if got := s.Now(); got != want.now {
			t.Errorf("after Step #%d, Now() = %v, want %v", i+1, got, want.now)
		}
		if got := s.Pending(); got != want.pending {
			t.Errorf("after Step #%d, Pending() = %d, want %d", i+1, got, want.pending)
		}
	}
}

// R3, R7: RunUntil executes the events due up to and including its boundary
// and leaves later events pending. A later Run picks them up.
func TestRunUntilIncludesBoundaryAndLeavesLaterEventsPending(t *testing.T) {
	s := newSim(t)
	var order []string
	recordAt := func(name string) sim.Callback {
		return func() { order = append(order, name+"@"+s.Now().String()) }
	}
	mustSchedule(t, s, "A", 10*time.Millisecond, recordAt("A"))
	mustSchedule(t, s, "B", 20*time.Millisecond, recordAt("B"))
	mustSchedule(t, s, "C", 20*time.Millisecond, recordAt("C"))
	mustSchedule(t, s, "D", 30*time.Millisecond, recordAt("D"))

	res, err := s.RunUntil(20 * time.Millisecond)
	if err != nil {
		t.Fatalf("RunUntil(20ms) error = %v, want nil", err)
	}
	if want := []string{"A@10ms", "B@20ms", "C@20ms"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if want := (sim.Result{Reason: sim.TimeBoundaryReached, Executed: 3}); res != want {
		t.Errorf("RunUntil(20ms) = %+v, want %+v", res, want)
	}
	if got := s.Now(); got != 20*time.Millisecond {
		t.Errorf("Now() = %v, want 20ms", got)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1: D is beyond the boundary", got)
	}

	res, err = s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.QueueExhausted, Executed: 1}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if want := []string{"A@10ms", "B@20ms", "C@20ms", "D@30ms"}; !slices.Equal(order, want) {
		t.Errorf("execution order after resuming = %v, want %v", order, want)
	}
}

// R4: reaching the RunUntil boundary without an event there does not move the
// clock to the boundary. The clock only moves when an event executes.
func TestRunUntilDoesNotAdvanceTimeArtificially(t *testing.T) {
	s := newSim(t)
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {})
	mustSchedule(t, s, "B", 50*time.Millisecond, func() {
		t.Error("B executed, but it is beyond the boundary")
	})

	res, err := s.RunUntil(20 * time.Millisecond)
	if err != nil {
		t.Fatalf("RunUntil(20ms) error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.TimeBoundaryReached, Executed: 1}); res != want {
		t.Errorf("RunUntil(20ms) = %+v, want %+v", res, want)
	}
	if got := s.Now(); got != 10*time.Millisecond {
		t.Errorf("Now() = %v, want 10ms: the clock must not jump to the boundary", got)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1", got)
	}

	// With no event due before the boundary at all, nothing runs at all.
	s = newSim(t)
	mustSchedule(t, s, "C", 10*time.Millisecond, func() { t.Error("C executed") })
	res, err = s.RunUntil(5 * time.Millisecond)
	if err != nil {
		t.Fatalf("RunUntil(5ms) error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.TimeBoundaryReached, Executed: 0}); res != want {
		t.Errorf("RunUntil(5ms) = %+v, want %+v", res, want)
	}
	if got := s.Now(); got != 0 {
		t.Errorf("Now() = %v, want 0", got)
	}
}

// R3: RunUntil rejects a boundary before the current simulated time and
// executes nothing. A boundary equal to the current time is accepted.
func TestRunUntilRejectsBoundaryBeforeNow(t *testing.T) {
	s := newSim(t)
	var order []string
	mustSchedule(t, s, "A", 10*time.Millisecond, record(&order, "A"))
	if _, err := s.Step(); err != nil {
		t.Fatalf("Step() error = %v, want nil", err)
	}
	mustSchedule(t, s, "B", 10*time.Millisecond, record(&order, "B"))
	mustSchedule(t, s, "C", 20*time.Millisecond, record(&order, "C"))

	for _, boundary := range []time.Duration{9 * time.Millisecond, -time.Second} {
		res, err := s.RunUntil(boundary)
		if !errors.Is(err, sim.ErrBoundaryInPast) {
			t.Errorf("RunUntil(%v) error = %v, want ErrBoundaryInPast", boundary, err)
		}
		if res != (sim.Result{}) {
			t.Errorf("RunUntil(%v) = %+v, want the zero Result", boundary, res)
		}
	}
	if want := []string{"A"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v: a rejected call must execute nothing", order, want)
	}
	if got := s.Now(); got != 10*time.Millisecond {
		t.Errorf("Now() = %v, want 10ms", got)
	}
	if got := s.Pending(); got != 2 {
		t.Errorf("Pending() = %d, want 2: a rejected call must keep everything pending", got)
	}

	res, err := s.RunUntil(10 * time.Millisecond)
	if err != nil {
		t.Fatalf("RunUntil(10ms, the current time) error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.TimeBoundaryReached, Executed: 1}); res != want {
		t.Errorf("RunUntil(10ms) = %+v, want %+v", res, want)
	}
	if want := []string{"A", "B"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}

// R6, R7: Stop, called from a callback, ends the execution call once that
// callback returns. Remaining events stay pending, including those the
// stopping callback scheduled, and run in a later call.
func TestStopPreservesPendingEventsAndExecutionResumes(t *testing.T) {
	s := newSim(t)
	var order []string
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		order = append(order, "A")
		mustSchedule(t, s, "D", 10*time.Millisecond, record(&order, "D"))
		s.Stop()
	})
	mustSchedule(t, s, "B", 20*time.Millisecond, record(&order, "B"))
	mustSchedule(t, s, "C", 20*time.Millisecond, record(&order, "C"))

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.StopRequested, Executed: 1}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if want := []string{"A"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if got := s.Now(); got != 10*time.Millisecond {
		t.Errorf("Now() = %v, want 10ms", got)
	}
	if got := s.Pending(); got != 3 {
		t.Errorf("Pending() = %d, want 3: stopping must keep the remaining events", got)
	}

	res, err = s.Run()
	if err != nil {
		t.Fatalf("Run() after stopping error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.QueueExhausted, Executed: 3}); res != want {
		t.Errorf("Run() after stopping = %+v, want %+v", res, want)
	}
	if want := []string{"A", "D", "B", "C"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}

// R6: Stop called while no execution call is running is honored by the next
// call, which returns StopRequested without executing anything. The call
// after that runs normally.
func TestStopOutsideExecutionIsSeenByNextCall(t *testing.T) {
	s := newSim(t)
	var order []string
	mustSchedule(t, s, "A", 10*time.Millisecond, record(&order, "A"))

	s.Stop()
	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.StopRequested, Executed: 0}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if len(order) != 0 {
		t.Errorf("executed %v, want nothing", order)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1", got)
	}

	res, err = s.Run()
	if err != nil {
		t.Fatalf("second Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.QueueExhausted, Executed: 1}); res != want {
		t.Errorf("second Run() = %+v, want %+v", res, want)
	}
	if want := []string{"A"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}

// R8: Run, RunUntil and Step are rejected when called from inside a callback.
// The outer call is unaffected and completes normally.
func TestReentrantExecutionIsRejected(t *testing.T) {
	s := newSim(t)
	var order []string
	var inner []sim.Result
	var errs []error
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		order = append(order, "A")
		var res sim.Result
		var err error
		res, err = s.Run()
		inner, errs = append(inner, res), append(errs, err)
		res, err = s.Step()
		inner, errs = append(inner, res), append(errs, err)
		res, err = s.RunUntil(20 * time.Millisecond)
		inner, errs = append(inner, res), append(errs, err)
		// Reentrant and also an invalid boundary: reentrancy is reported.
		res, err = s.RunUntil(s.Now() - time.Millisecond)
		inner, errs = append(inner, res), append(errs, err)
	})
	mustSchedule(t, s, "B", 20*time.Millisecond, record(&order, "B"))

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.QueueExhausted, Executed: 2}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if want := []string{"A", "B"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if len(errs) != 4 {
		t.Fatalf("callback made %d execution calls, want 4", len(errs))
	}
	for i, err := range errs {
		if !errors.Is(err, sim.ErrReentrant) {
			t.Errorf("execution call #%d from callback error = %v, want ErrReentrant", i+1, err)
		}
		if inner[i] != (sim.Result{}) {
			t.Errorf("execution call #%d from callback result = %+v, want the zero Result", i+1, inner[i])
		}
	}
}

// L1, L3: the event budget terminates an infinite chain of zero-delay events.
// The chain's next link stays pending, so a later call continues the chain.
func TestEventBudgetTerminatesInfiniteZeroDelayChain(t *testing.T) {
	const budget = 1000
	s := newSim(t, sim.WithMaxEvents(budget))
	links := startZeroDelayChain(t, s)

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.EventBudgetExhausted, Executed: budget}); res != want {
		t.Errorf("Run() = %+v, want %+v", res, want)
	}
	if *links != budget {
		t.Errorf("chain ran %d links, want %d", *links, budget)
	}
	if got := s.Now(); got != 0 {
		t.Errorf("Now() = %v, want 0: zero-delay events do not advance time", got)
	}
	if got := s.Pending(); got != 1 {
		t.Errorf("Pending() = %d, want 1: the next link must stay pending", got)
	}

	res, err = s.Run()
	if err != nil {
		t.Fatalf("second Run() error = %v, want nil", err)
	}
	if want := (sim.Result{Reason: sim.EventBudgetExhausted, Executed: budget}); res != want {
		t.Errorf("second Run() = %+v, want %+v", res, want)
	}
	if want := 2 * budget; *links != want {
		t.Errorf("chain ran %d links in total, want %d", *links, want)
	}
}

// catchPanic runs f and returns the value it panicked with, or nil.
func catchPanic(f func()) (recovered any) {
	defer func() { recovered = recover() }()
	f()
	return recovered
}

// R9: a callback panic is not swallowed. It reaches the caller unchanged, and
// afterwards the simulator is usable again: it is not left marked as
// running, a stop requested by the panicking callback is cleared, and the
// events scheduled before the panic are still pending.
func TestCallbackPanicPropagatesAndSimulatorStaysUsable(t *testing.T) {
	s := newSim(t)
	var order []string
	boom := errors.New("boom")
	mustSchedule(t, s, "A", 10*time.Millisecond, func() {
		order = append(order, "A")
		mustSchedule(t, s, "C", 10*time.Millisecond, record(&order, "C"))
		s.Stop()
		panic(boom)
	})
	mustSchedule(t, s, "B", 20*time.Millisecond, record(&order, "B"))

	recovered := catchPanic(func() { _, _ = s.Run() })
	if recovered != boom {
		t.Fatalf("Run() panicked with %v, want the callback's own value %v", recovered, boom)
	}
	if want := []string{"A"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
	if got := s.Now(); got != 10*time.Millisecond {
		t.Errorf("Now() = %v, want 10ms", got)
	}
	if got := s.Pending(); got != 2 {
		t.Errorf("Pending() = %d, want 2: events scheduled before the panic stay pending", got)
	}

	res, err := s.Run()
	if err != nil {
		t.Fatalf("Run() after the panic error = %v, want nil (the simulator must not be stuck as running)", err)
	}
	if want := (sim.Result{Reason: sim.QueueExhausted, Executed: 2}); res != want {
		t.Errorf("Run() after the panic = %+v, want %+v", res, want)
	}
	if want := []string{"A", "C", "B"}; !slices.Equal(order, want) {
		t.Errorf("execution order = %v, want %v", order, want)
	}
}

// R5: StopRequested takes priority over the other reasons. It is reported even
// when the stopping callback also emptied the queue or used up the budget.
func TestStopRequestedTakesPriorityOverOtherReasons(t *testing.T) {
	scenarios := []struct {
		name string
		opts []sim.Option
	}{
		{"queue also emptied", nil},
		{"budget also used up", []sim.Option{sim.WithMaxEvents(1)}},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			s := newSim(t, sc.opts...)
			mustSchedule(t, s, "A", 10*time.Millisecond, func() { s.Stop() })
			mustSchedule(t, s, "B", 20*time.Millisecond, func() {})

			res, err := s.Run()
			if err != nil {
				t.Fatalf("Run() error = %v, want nil", err)
			}
			if want := (sim.Result{Reason: sim.StopRequested, Executed: 1}); res != want {
				t.Errorf("Run() = %+v, want %+v", res, want)
			}
		})
	}
}
