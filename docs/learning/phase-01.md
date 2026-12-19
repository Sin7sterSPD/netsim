# Phase 1 learning notes: how a discrete-event simulator works

These notes explain the kernel built in Phase 1 (`internal/sim`): what it does, and why each part
is the way it is. They assume you know Go and are learning networking and systems engineering.
The rules themselves are in [the specification](../specs/phase-01.md); the quotations are in
[the source notes](../research/phase-01-sources.md).

## 1. What discrete-event simulation is

A network is too big and too fast to study by watching a real one, so we build a model and let a
program run it. In a **discrete-event simulation**, the model's state changes only at separate
moments, and nothing changes in between. Each such moment is an **event**: a packet arriving, a
timer expiring, a link coming up.

The ns-3 manual puts it well: a simulation "is not much different from a “normal” program where
the functions are not called immediately, but are marked with a “time”, and the time is used to
decide the order of the functions execution".

That is the whole idea. An event is a function with a time stamp on it. The simulator keeps the
functions in a pile and calls them one at a time, earliest time stamp first.

## 2. Virtual time versus real time

Each simulator has its own clock, called **virtual time** or **simulated time**. It is not
connected to the clock on your wall.

- **Real time** advances continuously, whether or not anything happens.
- **Virtual time** advances only when an event executes, and it *jumps*. If an event runs at
  100 ms and the next is due at 200 ms, the clock goes from 100 to 200 in one step. Nothing
  happens in between, so there is nothing to simulate. Running those 100 ms takes the program no
  time at all.

The kernel never calls `time.Now`, `time.Sleep` or any timer. If it did, a run would depend on
when it ran and how busy the machine was, and two runs would differ. Virtual time is just a
number the kernel sets.

**Why whole nanoseconds.** Virtual time is an integer count of nanoseconds. A floating-point
`double` stores only 52 fraction bits (53 bits of precision), so after enough additions two times
that should be equal differ in the last digit, and comparing them gives the wrong answer. OMNeT++
used `double` for years and reports that it "caused problems in long simulations that relied on
fine-grained timing". A signed 64-bit integer of nanoseconds spans about 292 years, which is
enough.

## 3. The Future Event Set

Events that have been scheduled but have not run yet sit in one structure: the **Future Event Set**
(FES), also called the future event list. The kernel does three things with it:

1. **Insert** an event when something schedules it.
2. **Take out the earliest** event, over and over, while running.
3. **Remove** a specific event, when something cancels it.

Everything the simulator does is one of those three.

## 4. Why a priority queue, and why a heap

"Take out the earliest" is the operation that matters, and it happens once per event. A plain
unsorted list makes it cost a scan of the whole list every time. A **priority queue** returns the
smallest element at once, which is exactly what is needed.

The kernel uses a **binary heap**, through Go's `container/heap`. A heap keeps the smallest
element at index 0 and keeps that true after every insert and removal, each in O(log n) steps.
You can read it as a tournament tree: every parent is no later than its children, so the winner
(earliest) is always at the top.

Both reference simulators agree this is a sensible default. OMNeT++: "the default FES
implementation uses binary heap as the data structure". ns-3 offers several schedulers, because
"there is no one best strategy for the priority queue", and a heap is one of them.

The order is written in one function, `Less`. Ours says: the earlier time stamp wins; if the time
stamps are equal, the smaller event ID wins. That second clause is the subject of the next
section.

## 5. Why identical time stamps need a deterministic rule

Two events often get the same time stamp. A link with zero delay, a frame that arrives on the same
tick as a timer, a model that rounds times to microseconds: ties are the normal case, not the
exception.

A heap does not preserve the order of elements that compare equal. So if `Less` looked at the time
stamp only, which of two same-time events ran first would depend on the heap's internal shape. A
different insertion order, a cancellation, even adding an unrelated event could swap them. Two
runs of "the same" scenario would then disagree, and a bug would appear and disappear at random.

The fix is to make the order **total**: no two events ever compare equal. Every event gets an ID
when it is scheduled, counting up from 1, and the ID breaks ties. A smaller ID means scheduled
earlier, so same-time events run first-in, first-out. ns-3 uses exactly this rule: "the event
with the lowest unique ID (a monotonically increasing counter) will be handled first."

This bit us for real while building Phase 1. Our first tests for same-time ordering mixed events
at different times. A heap with the tie-break removed *passed* them anyway, by the luck of its
internal shape. The tests only caught the bug once they included a run of same-time events:

```text
Schedule A, B and C, all at 20 ms.

With the tie-break:      A, B, C
Without the tie-break:   A, C, B     (the heap happens to hand C out before B)
```

A test that cannot fail is not a test. It is worth breaking your code on purpose, once, to check
that your tests notice.

## 6. How callbacks create the events of the future

So far events have come from outside. What makes simulation powerful is that events create other
events. When an event executes, its **callback** runs. Inside the callback, `Now()` is that
event's time, and the callback can schedule new events, cancel pending ones, or stop the run.

A timer is the simplest example. To retransmit 200 ms from now:

```go
s.ScheduleAfter("retransmit", 200*time.Millisecond, retransmit)
```

The new event goes into the Future Event Set like any other. `ScheduleAfter` just adds the delay
to the current time, so it means "200 ms from the moment this callback runs".

**Scheduling at "now".** A callback can also schedule an event for the current time, with a zero
delay. It will run *after* every event already waiting at that time, because it gets a larger ID.
So a callback cannot jump ahead of the queue. ns-3 describes the same behavior for its
`ScheduleNow`: such an event runs "_after_ the current event is finished executing but _before_
the simulation time is changed for the next event."

**Not allowed: running the engine from inside a callback.** A callback that called `Run` would
start a second, nested run with its own idea of "now" and its own result. The kernel rejects it
with `ErrReentrant`, and the outer run carries on.

## 7. Why seeded randomness matters

Sooner or later a model needs chance: a link that drops 1 % of packets, a delay with jitter. A
program that uses Go's package-level `rand` gets a different sequence every time it runs, because
the global generator is seeded from the operating system. A test that fails once in a hundred
runs is worse than no test.

The kernel therefore gives each simulator its **own** generator, seeded with a number you choose:

```go
s, _ := sim.New(sim.WithSeed(42))
s.RNG().Float64() // always the same sequence for seed 42
```

A run is now a pure function of its inputs: same scenario, same seed, same result. When a test
fails, you repeat the seed and get the same failure. OMNeT++ states the goal directly: "Starting
from the same seed, RNGs always produce the same sequence of random numbers."

Three details worth knowing:

- **The algorithm is PCG**, from `math/rand/v2`. It is fast and its whole state is 128 bits.
- **Two simulators never affect each other's draws**, so tests can run in any order.
- **The guarantee is per Go version.** Go's documentation does not promise that the sequence
  stays the same across releases, so record the toolchain version with any trace you want to
  reproduce. Phase 1 used go1.25.1.

## 8. Why a single-threaded kernel is enough

The kernel runs one event at a time, on one goroutine, with no locks. That is not a shortcut; it
is what makes the guarantees possible.

The order of events is the model's causality. If two events ran at the same moment on two
threads, "which one saw the other's effect" would depend on timing, and the total order from
Section 5 would be gone. One event at a time means every callback sees the complete effect of
every event before it.

There is also nothing to gain from threads here: a callback is a short function, and the kernel
is not waiting on anything. ns-3's default engine "uses a single thread of execution", and
OMNeT++ notes that "the simulation program is single-threaded". Parallel simulation exists, but
it is an advanced technique that has to prove two events cannot affect each other before it may
run them at once. Not Phase 1.

## 9. From here to packets and retransmission timers

Nothing in the kernel knows about networks, and that is the point. Packets and timers will be
ordinary events on this same queue. A sketch of how Phase 2 will use it (illustrative; not
implemented in Phase 1):

```go
// Sending a frame: the receiver's event is created now, for later.
s.ScheduleAfter("receive", propagationDelay, receive)

// A retransmission timer is just another event. Keep its ID.
timer, _ := s.ScheduleAfter("retransmit", retransmissionTimeout, retransmit)

// An acknowledgement that arrives in time stops the timer.
// If the timer has already fired, Cancel says so with ErrEventNotPending.
_ = s.Cancel(timer.ID)
```

| Networking concept | What it becomes in the kernel |
|--------------------|-------------------------------|
| A frame takes 5 µs to cross a link | `ScheduleAfter("receive", 5*time.Microsecond, …)` |
| A retransmission timeout | An event whose ID is kept, so an ACK can cancel it |
| A timer that fires | The event executes; its callback resends |
| A link that drops 1 % of frames | `s.RNG().Float64() < 0.01` inside `receive` |
| A simulation that ends at 10 s | `RunUntil(10 * time.Second)` |
| A bug that loops forever | The event budget stops it, with a reason you can see |

## The demonstration, on a timeline

This is the scenario `go run ./cmd/netsim demo` runs. A, B, C, D and E are scheduled in that
order; E is cancelled; B's callback schedules F.

```text
virtual time:   0 ms          10 ms          20 ms          30 ms          40 ms
                |              |              |              |              |
scheduled:      A  at 30 ms    |              |              |              |
                B  at 10 ms    |              |              |              |
                C  at 20 ms    |              |              |              |
                D  at 20 ms    |              |              |              |
                E  at 40 ms    |              |              |              |
                               |              |              |              |
cancelled:      E              |              |              |              |
                               |              |              |              |
executes:                      B              C              A              .
                                              D              .
                                              F              .
                               |              |              |
                               |              `-- F was scheduled by B's callback,
                               |                  and still runs after C and D
                               `-- inside B: ScheduleAt("F", 20 ms, …)
```

The order at 20 ms is C, D, F. C and D were scheduled before the run started; F was scheduled
later, from inside B, so it has a larger ID and goes last, although its time stamp is the same.

## What the demonstration prints

```text
NetSim demo: a deterministic discrete-event simulation kernel

Scheduled, in this order: A at 30ms, B at 10ms, C at 20ms, D at 20ms, E at 40ms.
Cancelled before it could execute: E.
B's callback schedules F at 20ms while the simulation runs.

Execution trace (virtual time: event):
  10ms: B
  20ms: C
  20ms: D
  20ms: F
  30ms: A

Final state:
  Executed events:    5
  Cancelled events:   1
  Pending events:     0
  Final virtual time: 30ms
```

Two things to notice in the final state. The clock reads 30 ms, not 40 ms: E was cancelled, so
nothing ever ran at 40 ms, and the clock only moves when an event executes. And the trace is
identical every time the command runs, on every machine, for the same Go version.

## Where this comes from

The design follows two established network simulators, read as references only:

- [ns-3 manual, "Events and Simulator"](https://www2.nsnam.org/docs/release/3.45/manual/html/events.html):
  events, time, the scheduler, and the rule for simultaneous events.
- [OMNeT++ Simulation Manual](https://doc.omnetpp.org/manual/index): the Future Event Set, event
  order, simulation time, and self-messages as timers.
- Go documentation: [`container/heap`](https://pkg.go.dev/container/heap),
  [`math/rand/v2`](https://pkg.go.dev/math/rand/v2), [`testing`](https://pkg.go.dev/testing) and
  [Go fuzzing](https://go.dev/doc/security/fuzz/).

Which decisions follow from these sources, and which are this project's own, is marked decision
by decision in [the specification](../specs/phase-01.md).
