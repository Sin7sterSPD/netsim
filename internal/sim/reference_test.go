package sim_test

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"netsim/internal/sim"
)

// This file checks the engine against a reference model.
//
// The reference model is the simplest scheduler that follows the
// specification: pending events sit in a plain slice that is kept sorted by
// timestamp with a STABLE sort, so events with equal timestamps stay in
// insertion order. It finds events by linear search. It shares no code, no
// comparator and no data structure with the engine.
//
// A random script of operations is generated from a recorded seed and applied
// to the engine and the model in lockstep. After every operation the two must
// agree on the clock, the pending count, the counters, the execution order and
// the termination reasons, and the engine's trace must satisfy the
// invariants below.

// quantum is the time unit of the scripts. Small multiples of it make many
// events share a timestamp, which is where ordering bugs hide.
const quantum = time.Microsecond

var forever = time.Duration(math.MaxInt64)

// opKind is the kind of operation in a script.
type opKind uint8

const (
	opSchedule     opKind = iota // schedule an event
	opCancel                     // cancel a pending, finished or unknown event
	opStep                       // Step
	opRunUntil                   // RunUntil(now + delay)
	opRun                        // Run
	opStop                       // Stop, outside any callback
	opPastRunUntil               // RunUntil(now - quantum): must be rejected
)

// action is what an event's callback does when the event executes.
type action uint8

const (
	actPlain      action = iota // nothing
	actStop                     // call Stop
	actCancel                   // cancel a target chosen when the event was scheduled
	actReschedule               // schedule one new plain event at now + delta
)

type op struct {
	kind   opKind
	name   string
	delay  time.Duration
	action action
	delta  time.Duration
	k      int // chooses a cancellation target
}

// genScript returns n random operations.
func genScript(rnd *rand.Rand, n int) []op {
	script := make([]op, 0, n)
	for i := range n {
		o := op{
			name:  fmt.Sprintf("e%d", i),
			k:     rnd.IntN(64),
			delay: time.Duration(rnd.IntN(8)) * quantum,
		}
		switch r := rnd.IntN(10); {
		case r < 5:
			o.kind = opSchedule
			switch a := rnd.IntN(10); {
			case a < 5:
				o.action = actPlain
			case a < 7:
				o.action = actStop
			case a < 9:
				o.action = actCancel
			default:
				o.action = actReschedule
				o.delta = time.Duration(rnd.IntN(4)) * quantum
			}
		case r < 7:
			o.kind = opCancel
		case r == 7:
			o.kind = opStep
		case r == 8:
			o.kind = opRunUntil
		default:
			switch a := rnd.IntN(6); {
			case a < 2:
				o.kind = opRun
			case a < 4:
				o.kind = opStop
			default:
				o.kind = opPastRunUntil
			}
		}
		script = append(script, o)
	}
	return script
}

// --- Reference model ---

// refEvent is one event of the reference model.
type refEvent struct {
	id     sim.EventID
	at     time.Duration
	action action
	target sim.EventID   // event to cancel when executed (actCancel)
	delta  time.Duration // delay of the event to schedule when executed (actReschedule)
}

// cancelStatus classifies the outcome of a cancellation.
type cancelStatus uint8

const (
	statusNotFound   cancelStatus = iota // the ID was never issued
	statusNotPending                     // issued, but already executed or cancelled
	statusCancelled                      // a pending event was cancelled
)

// refModel is the reference model.
type refModel struct {
	events        []refEvent // pending, sorted by timestamp; ties in insertion order
	now           time.Duration
	lastID        sim.EventID
	executed      int
	cancelled     int
	budget        int
	stop          bool // a stop is latched
	order         []sim.Event
	cancelResults []cancelStatus // results of Cancel calls made from callbacks
}

// schedule adds an event delay from now and returns its ID.
func (m *refModel) schedule(delay time.Duration, act action, target sim.EventID, delta time.Duration) sim.EventID {
	m.lastID++
	m.events = append(m.events, refEvent{
		id: m.lastID, at: m.now + delay, action: act, target: target, delta: delta,
	})
	// The slice is already ordered by (timestamp, insertion) and the new
	// event is last, so a stable sort by timestamp keeps ties in insertion
	// order.
	slices.SortStableFunc(m.events, func(a, b refEvent) int { return cmp.Compare(a.at, b.at) })
	return m.lastID
}

// cancel removes the pending event with the given ID, if there is one.
func (m *refModel) cancel(id sim.EventID) cancelStatus {
	if id == 0 || id > m.lastID {
		return statusNotFound
	}
	for i, e := range m.events {
		if e.id == id {
			m.events = slices.Delete(m.events, i, i+1)
			m.cancelled++
			return statusCancelled
		}
	}
	return statusNotPending
}

// pendingIDs returns the IDs of the pending events in ascending order.
func (m *refModel) pendingIDs() []sim.EventID {
	ids := make([]sim.EventID, len(m.events))
	for i, e := range m.events {
		ids[i] = e.id
	}
	slices.Sort(ids)
	return ids
}

// execute runs events by the specification's rules: stop first, then an empty
// queue or the time boundary, and only then the budget.
func (m *refModel) execute(until time.Duration, budget int) sim.Result {
	var res sim.Result
	for {
		if m.stop {
			m.stop = false
			res.Reason = sim.StopRequested
			return res
		}
		if len(m.events) == 0 {
			res.Reason = sim.QueueExhausted
			return res
		}
		if m.events[0].at > until {
			res.Reason = sim.TimeBoundaryReached
			return res
		}
		if res.Executed == budget {
			res.Reason = sim.EventBudgetExhausted
			return res
		}
		m.fire()
		res.Executed++
	}
}

// fire executes the first pending event and does what its callback does.
func (m *refModel) fire() {
	e := m.events[0]
	m.events = m.events[1:]
	m.now = e.at
	m.executed++
	m.order = append(m.order, sim.Event{ID: e.id, Time: e.at})
	switch e.action {
	case actStop:
		m.stop = true
	case actCancel:
		if e.target != 0 {
			m.cancelResults = append(m.cancelResults, m.cancel(e.target))
		}
	case actReschedule:
		m.schedule(e.delta, actPlain, 0, 0)
	}
}

// --- Driver for the engine ---

// driver replays a script on one simulator through its public API only, and
// remembers what it observed.
type driver struct {
	t             *testing.T
	s             *sim.Simulator
	trace         []sim.Event   // executed events, in order
	issued        []sim.EventID // every ID issued, ascending
	scheduled     map[sim.EventID]bool
	done          map[sim.EventID]bool // executed or cancelled
	cancelled     map[sim.EventID]bool // Cancel reported success
	cancelResults []cancelStatus       // results of Cancel calls made from callbacks
}

func newDriver(t *testing.T, opts ...sim.Option) *driver {
	t.Helper()
	d := &driver{
		t:         t,
		scheduled: map[sim.EventID]bool{},
		done:      map[sim.EventID]bool{},
		cancelled: map[sim.EventID]bool{},
	}
	all := append([]sim.Option(nil), opts...)
	all = append(all, sim.WithTracer(func(ev sim.Event) {
		d.trace = append(d.trace, ev)
		d.done[ev.ID] = true
	}))
	d.s = newSim(t, all...)
	return d
}

// pendingIDs returns the IDs of the events the driver believes are pending,
// in ascending order, and checks that belief against the simulator.
func (d *driver) pendingIDs() []sim.EventID {
	d.t.Helper()
	var ids []sim.EventID
	for _, id := range d.issued {
		if !d.done[id] {
			ids = append(ids, id)
		}
	}
	if got := d.s.Pending(); got != len(ids) {
		d.t.Fatalf("Pending() = %d, but %d issued events are unfinished: %v", got, len(ids), ids)
	}
	return ids
}

// cancel cancels the event with the given ID and classifies the outcome.
func (d *driver) cancel(id sim.EventID) cancelStatus {
	err := d.s.Cancel(id)
	switch {
	case err == nil:
		d.done[id] = true
		d.cancelled[id] = true
		return statusCancelled
	case errors.Is(err, sim.ErrEventNotFound):
		return statusNotFound
	case errors.Is(err, sim.ErrEventNotPending):
		return statusNotPending
	default:
		d.t.Fatalf("Cancel(%d) error = %v, want nil, ErrEventNotFound or ErrEventNotPending", id, err)
		return 0
	}
}

// schedule adds o's event. The target of a canceling event is chosen now,
// among the events pending at this moment, in ascending ID order. It returns
// the new event's ID and its target.
func (d *driver) schedule(o op) (id, target sim.EventID) {
	if o.action == actCancel {
		if pending := d.pendingIDs(); len(pending) > 0 {
			target = pending[o.k%len(pending)]
		}
	}
	ev, err := d.s.ScheduleAfter(o.name, o.delay, func() {
		switch o.action {
		case actStop:
			d.s.Stop()
		case actCancel:
			if target != 0 {
				d.cancelResults = append(d.cancelResults, d.cancel(target))
			}
		case actReschedule:
			d.schedule(op{name: o.name + "+", delay: o.delta})
		}
	})
	if err != nil {
		d.t.Fatalf("ScheduleAfter(%s) error = %v, want nil", o.name, err)
	}
	d.issued = append(d.issued, ev.ID)
	d.scheduled[ev.ID] = true
	return ev.ID, target
}

// scriptCancel cancels an event chosen by k: a pending one, a finished one or
// an unknown ID, so that every documented outcome is exercised. Unknown means
// the zero ID or one past the last issued.
func (d *driver) scriptCancel(k int) (sim.EventID, cancelStatus) {
	d.t.Helper()
	pending := d.pendingIDs()
	var finished []sim.EventID
	for _, id := range d.issued {
		if d.done[id] {
			finished = append(finished, id)
		}
	}
	var unknown sim.EventID
	if k%2 == 0 || len(d.issued) == 0 {
		unknown = sim.EventID(0) //nolint:revive // the zero ID is the point here
	} else {
		unknown = d.issued[len(d.issued)-1] + 1
	}
	var target sim.EventID
	switch k % 3 {
	case 0:
		if len(pending) > 0 {
			target = pending[(k/3)%len(pending)]
		} else {
			target = unknown
		}
	case 1:
		if len(finished) > 0 {
			target = finished[(k/3)%len(finished)]
		} else {
			target = unknown
		}
	default:
		target = unknown
	}
	return target, d.cancel(target)
}

// --- Invariants ---

// checkTrace verifies the invariants of an execution trace.
func checkTrace(t *testing.T, where string, trace []sim.Event, scheduled, cancelled map[sim.EventID]bool, now time.Duration) {
	t.Helper()
	seen := make(map[sim.EventID]bool, len(trace))
	for i, ev := range trace {
		if !scheduled[ev.ID] {
			t.Fatalf("%s: event %d executed but was never scheduled", where, ev.ID)
		}
		if seen[ev.ID] {
			t.Fatalf("%s: event %d executed twice (positions %d and later)", where, ev.ID, i)
		}
		if cancelled[ev.ID] {
			t.Fatalf("%s: cancelled event %d executed", where, ev.ID)
		}
		if i > 0 && ev.Time < trace[i-1].Time {
			t.Fatalf("%s: time went backwards from %v to %v", where, trace[i-1].Time, ev.Time)
		}
		seen[ev.ID] = true
	}
	want := time.Duration(0)
	if len(trace) > 0 {
		want = trace[len(trace)-1].Time
	}
	if now != want {
		t.Fatalf("%s: Now() = %v, want the last executed event's time %v", where, now, want)
	}
}

// --- Tests ---

// recordedSeeds lists the seeds whose scripts the tests replay. They are
// recorded here so that every run replays exactly the same scripts; a failure
// reports its seed and budget.
var recordedSeeds = [...]uint64{1, 2, 3, 5, 8, 13, 21, 34, 55, 89, 144, 233, 377, 610, 987, 1597, 2584, 4181, 6765, 10946}

// The engine must agree with the reference model after every operation of
// every recorded script: C3 (time never decreases), E1-E4 (IDs), X1-X5
// (cancellation), R1-R7 (execution, stop, reasons), L1-L3 (budget).
func TestEngineMatchesReferenceModel(t *testing.T) {
	for _, seed := range recordedSeeds {
		for _, budget := range []int{1, 3, 7, 50} {
			t.Run(fmt.Sprintf("seed=%d/budget=%d", seed, budget), func(t *testing.T) {
				script := genScript(rand.New(rand.NewPCG(seed, uint64(budget))), 120)
				compareWithReference(t, seed, budget, script)
			})
		}
	}
}

func compareWithReference(t *testing.T, seed uint64, budget int, script []op) {
	t.Helper()
	d := newDriver(t, sim.WithMaxEvents(budget))
	m := &refModel{budget: budget}

	check := func(where string) {
		t.Helper()
		if d.s.Now() != m.now {
			t.Fatalf("%s: Now() = %v, reference model %v", where, d.s.Now(), m.now)
		}
		if d.s.Pending() != len(m.events) {
			t.Fatalf("%s: Pending() = %d, reference model %d", where, d.s.Pending(), len(m.events))
		}
		if d.s.Executed() != m.executed || d.s.Cancelled() != m.cancelled {
			t.Fatalf("%s: Executed() = %d and Cancelled() = %d, reference model %d and %d",
				where, d.s.Executed(), d.s.Cancelled(), m.executed, m.cancelled)
		}
		// The reference model does not keep names: an execution order is a
		// sequence of (ID, timestamp) pairs.
		for i := range max(len(d.trace), len(m.order)) {
			var got, want sim.Event
			if i < len(d.trace) {
				got = d.trace[i]
			}
			if i < len(m.order) {
				want = m.order[i]
			}
			if got.ID != want.ID || got.Time != want.Time {
				t.Fatalf("%s: execution order differs at position %d: engine %d@%v, reference model %d@%v",
					where, i, got.ID, got.Time, want.ID, want.Time)
			}
		}
		if !slices.Equal(d.cancelResults, m.cancelResults) {
			t.Fatalf("%s: Cancel calls from callbacks gave %d, reference model %d",
				where, d.cancelResults, m.cancelResults)
		}
		checkTrace(t, where, d.trace, d.scheduled, d.cancelled, d.s.Now())
	}

	for i, o := range script {
		where := fmt.Sprintf("seed %d, budget %d, after operation %d %+v", seed, budget, i, o)
		switch o.kind {
		case opSchedule:
			// Both sides must pick the same target, so the driver chooses it
			// and hands it to the model.
			id, target := d.schedule(o)
			if ref := m.schedule(o.delay, o.action, target, o.delta); ref != id {
				t.Fatalf("%s: engine issued ID %d, reference model %d", where, id, ref)
			}
		case opCancel:
			id, got := d.scriptCancel(o.k)
			if want := m.cancel(id); got != want {
				t.Fatalf("%s: Cancel(%d) reported %d, reference model %d", where, id, got, want)
			}
		case opStep:
			got, err := d.s.Step()
			if err != nil {
				t.Fatalf("%s: Step() error = %v, want nil", where, err)
			}
			if want := m.execute(forever, 1); got != want {
				t.Fatalf("%s: Step() = %v, reference model %v", where, got, want)
			}
		case opRunUntil:
			until := m.now + o.delay
			got, err := d.s.RunUntil(until)
			if err != nil {
				t.Fatalf("%s: RunUntil(%v) error = %v, want nil", where, until, err)
			}
			if want := m.execute(until, budget); got != want {
				t.Fatalf("%s: RunUntil(%v) = %v, reference model %v", where, until, got, want)
			}
		case opRun:
			got, err := d.s.Run()
			if err != nil {
				t.Fatalf("%s: Run() error = %v, want nil", where, err)
			}
			if want := m.execute(forever, budget); got != want {
				t.Fatalf("%s: Run() = %v, reference model %v", where, got, want)
			}
		case opStop:
			d.s.Stop()
			m.stop = true
		case opPastRunUntil:
			got, err := d.s.RunUntil(d.s.Now() - quantum)
			if !errors.Is(err, sim.ErrBoundaryInPast) {
				t.Fatalf("%s: RunUntil(before now) error = %v, want ErrBoundaryInPast", where, err)
			}
			if got != (sim.Result{}) {
				t.Fatalf("%s: RunUntil(before now) = %+v, want the zero Result", where, got)
			}
		}
		check(where)
	}

	// Drain whatever is left and compare once more.
	for round := 0; ; round++ {
		if round > 1000 {
			t.Fatalf("seed %d, budget %d: draining the queue did not finish", seed, budget)
		}
		got, err := d.s.Run()
		if err != nil {
			t.Fatalf("seed %d, budget %d: Run() while draining error = %v", seed, budget, err)
		}
		if want := m.execute(forever, budget); got != want {
			t.Fatalf("seed %d, budget %d: Run() while draining = %v, reference model %v", seed, budget, got, want)
		}
		if got.Reason == sim.QueueExhausted {
			break
		}
	}
	check(fmt.Sprintf("seed %d, budget %d, after draining", seed, budget))
}

// R1, R2: draining the same workload through Step alone and through Run alone
// executes exactly the same events in the same order.
func TestStepAndRunProduceTheSameOrder(t *testing.T) {
	for _, seed := range recordedSeeds[:10] {
		t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
			script := genScript(rand.New(rand.NewPCG(seed, 1)), 80)
			drain := func(next func(d *driver) (sim.Result, error)) []sim.Event {
				d := newDriver(t, sim.WithMaxEvents(3))
				for _, o := range script {
					if o.kind == opSchedule {
						d.schedule(o)
					}
				}
				for round := 0; ; round++ {
					if round > 10000 {
						t.Fatalf("seed %d: draining did not finish", seed)
					}
					res, err := next(d)
					if err != nil {
						t.Fatalf("seed %d: error while draining: %v", seed, err)
					}
					if res.Reason == sim.QueueExhausted {
						break
					}
				}
				checkTrace(t, fmt.Sprintf("seed %d", seed), d.trace, d.scheduled, d.cancelled, d.s.Now())
				return d.trace
			}

			byStep := drain(func(d *driver) (sim.Result, error) { return d.s.Step() })
			byRun := drain(func(d *driver) (sim.Result, error) { return d.s.Run() })
			if len(byStep) == 0 {
				t.Fatalf("seed %d: the workload executed nothing, so it compares nothing", seed)
			}
			if !slices.Equal(byStep, byRun) {
				t.Fatalf("seed %d: Step executed %d events, Run executed %d, or in a different order", seed, len(byStep), len(byRun))
			}
		})
	}
}
