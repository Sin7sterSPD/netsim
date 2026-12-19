// Package sim implements a deterministic discrete-event simulation kernel.
//
// A [Simulator] owns a virtual clock, a Future Event Set, a private
// pseudo-random generator and an optional tracer. Callers schedule named
// callbacks at simulated times with [Simulator.ScheduleAt] or
// [Simulator.ScheduleAfter] and advance the simulation with [Simulator.Step],
// [Simulator.Run] or [Simulator.RunUntil].
//
// # Time
//
// Simulated time is a count of nanoseconds, kept in a time.Duration and never
// read from a wall clock. It moves only when an event executes: it jumps to
// that event's timestamp, and it never goes backwards.
//
// # Order
//
// Events execute in increasing timestamp order. Events with the same
// timestamp execute in the order they were scheduled. That includes events a
// callback schedules for the current time: they run after the events already
// waiting there.
//
// # Events
//
// An [Event] is pending from ScheduleAt or ScheduleAfter until it executes or
// is cancelled. [Simulator.Cancel] removes a pending event for good. The
// kernel keeps no history of finished events, only two counters.
//
// # Limits
//
// Each execution call may run at most the simulator's event budget, which is
// always finite (see [DefaultMaxEvents]). [Simulator.Stop] ends a call early.
// The returned [Result] says why a call ended. Pending events survive all of
// these, so a later call continues the simulation.
//
// # Randomness
//
// Each simulator has its own generator, seeded at construction (see
// [WithSeed]) and reached through [Simulator.RNG]. The same scenario, seed and
// Go toolchain version give identical results.
//
// # Failure
//
// Invalid input is reported through error values. A panic in a callback is
// not caught: it reaches the caller of Step, Run or RunUntil, and the
// simulator is usable again afterwards.
//
// A Simulator must be created with [New] and used from one goroutine at a
// time. The behavioral specification is in docs/specs/phase-01.md.
package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
	"time"
)

// Simulator is a discrete-event simulation kernel. Each one has its own clock,
// queue, counters and random generator, and shares nothing with any other.
//
// A Simulator is not safe for concurrent use. Create it with [New].
type Simulator struct {
	now           time.Duration
	pending       eventQueue
	lastID        EventID    // ID of the most recently scheduled event; 0 before any
	rng           *rand.Rand // this simulator's own random generator
	executed      int
	cancelled     int
	maxEvents     int
	tracer        Tracer
	stopRequested bool
	running       bool // an execution call is in progress
}

// New returns an empty simulator whose clock reads zero. The options are
// applied in order. If one is invalid, New returns the error it reports and
// no simulator.
func New(opts ...Option) (*Simulator, error) {
	s := &Simulator{
		rng:       rand.New(rand.NewPCG(DefaultSeed, DefaultSeed)),
		maxEvents: DefaultMaxEvents,
		pending:   eventQueue{index: make(map[EventID]*entry)},
	}
	for _, opt := range opts {
		if err := opt(s); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Now returns the current simulated time in nanoseconds.
func (s *Simulator) Now() time.Duration {
	return s.now
}

// RNG returns the simulator's own random generator, seeded at construction.
// Randomness used by callbacks should come from here, so that a run can be
// reproduced by repeating the seed.
func (s *Simulator) RNG() *rand.Rand {
	return s.rng
}

// ScheduleAt schedules cb to run at the simulated time at, which may be the
// current time. It returns the event, whose ID can cancel it while it is
// pending.
//
// It fails with [ErrNilCallback], [ErrNegativeTimestamp] or
// [ErrScheduleInPast]. A failed call schedules nothing and consumes no ID.
func (s *Simulator) ScheduleAt(name string, at time.Duration, cb Callback) (Event, error) {
	if cb == nil {
		return Event{}, fmt.Errorf("%w for event %q", ErrNilCallback, name)
	}
	if at < 0 {
		return Event{}, fmt.Errorf("%w: %s for event %q", ErrNegativeTimestamp, at, name)
	}
	if at < s.now {
		return Event{}, fmt.Errorf("%w: %s is before %s", ErrScheduleInPast, at, s.now)
	}
	if s.lastID == math.MaxUint64 {
		// Every ID has been issued. Never wrap around: a repeated ID would
		// make a finished event look pending.
		return Event{}, ErrIDsExhausted
	}
	s.lastID++
	e := &entry{ev: Event{ID: s.lastID, Name: name, Time: at}, fn: cb}
	s.pending.push(e)
	return e.ev, nil
}

// ScheduleAfter schedules cb to run delay nanoseconds from the current
// simulated time. It behaves like ScheduleAt at Now plus delay, and can also
// fail with [ErrNegativeDelay] or [ErrTimeOverflow].
func (s *Simulator) ScheduleAfter(name string, delay time.Duration, cb Callback) (Event, error) {
	if delay < 0 {
		return Event{}, fmt.Errorf("%w: %s for event %q", ErrNegativeDelay, delay, name)
	}
	if delay > time.Duration(math.MaxInt64)-s.now {
		return Event{}, fmt.Errorf("%w: %s after %s for event %q", ErrTimeOverflow, delay, s.now, name)
	}
	return s.ScheduleAt(name, s.now+delay, cb)
}

// Pending returns how many events are waiting to execute.
func (s *Simulator) Pending() int {
	return s.pending.len()
}

// Cancel removes the pending event with the given ID, which then never
// executes. Other events are not disturbed and the clock does not move.
//
// Cancel fails with [ErrEventNotFound] if this simulator never issued the ID,
// or with [ErrEventNotPending] if the event has already executed or already
// been cancelled.
func (s *Simulator) Cancel(id EventID) error {
	if id == 0 || id > s.lastID {
		return fmt.Errorf("%w: event %d", ErrEventNotFound, id)
	}
	if !s.pending.remove(id) {
		return fmt.Errorf("%w: event %d", ErrEventNotPending, id)
	}
	s.cancelled++
	return nil
}

// Executed returns how many events the simulator has executed so far.
func (s *Simulator) Executed() int {
	return s.executed
}

// Cancelled returns how many events have been cancelled so far.
func (s *Simulator) Cancelled() int {
	return s.cancelled
}

// Run executes pending events, in order, until none remain, Stop is called or
// the event budget is used up.
func (s *Simulator) Run() (Result, error) {
	return s.execute(time.Duration(math.MaxInt64), s.maxEvents)
}

// RunUntil executes the pending events, in order, whose timestamp is at most
// t. Later events stay pending, and the clock moves only when an event
// executes.
//
// RunUntil fails with [ErrBoundaryInPast] if t is before the current time.
func (s *Simulator) RunUntil(t time.Duration) (Result, error) {
	if s.running {
		return Result{}, ErrReentrant
	}
	if t < s.now {
		return Result{}, fmt.Errorf("%w: %s is before %s", ErrBoundaryInPast, t, s.now)
	}
	return s.execute(t, s.maxEvents)
}

// Step executes the event that is due next, if there is one. It is a Run with
// an event budget of one and no time boundary.
func (s *Simulator) Step() (Result, error) {
	return s.execute(time.Duration(math.MaxInt64), 1)
}

// Stop asks the running execution call to return as soon as the current
// callback finishes, with the reason [StopRequested]. Pending events are kept.
//
// If no execution call is running, the next call returns StopRequested at
// once, without executing anything. Calls after that run normally.
func (s *Simulator) Stop() {
	s.stopRequested = true
}

// execute runs pending events, in order, while the next one is due by until.
// It stops once the queue is empty, a stop is requested, or budget events
// have been executed.
//
// Step, Run and RunUntil fail with [ErrReentrant] when called while another
// execution call is in progress, that is from inside a callback or tracer.
func (s *Simulator) execute(until time.Duration, budget int) (Result, error) {
	if s.running {
		return Result{}, ErrReentrant
	}
	s.running = true
	// Runs even if a callback panics, so the panic cannot leave the simulator
	// marked as running or hold on to a stop request.
	defer func() {
		s.running = false
		s.stopRequested = false
	}()

	// A stop is reported over every other reason. The budget is reported only
	// if an event was actually left waiting.
	res := Result{}
	for {
		if s.stopRequested {
			res.Reason = StopRequested
			return res, nil
		}
		next, ok := s.pending.peek()
		if !ok {
			res.Reason = QueueExhausted
			return res, nil
		}
		if next.ev.Time > until {
			res.Reason = TimeBoundaryReached
			return res, nil
		}
		if res.Executed >= budget {
			res.Reason = EventBudgetExhausted
			return res, nil
		}
		s.pending.pop()
		s.now = next.ev.Time
		s.executed++
		if s.tracer != nil {
			s.tracer(next.ev)
		}
		next.fn()
		res.Executed++
	}
}
