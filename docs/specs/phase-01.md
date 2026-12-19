# NetSim — Phase 1 Specification: Deterministic Discrete-Event Simulation Kernel

- **Status:** Phase 1, behavioral specification (implemented)
- **Date:** 2026-12-14
- **Toolchain:** go1.25.1 (windows/amd64), Go standard library only
- **Source notes:** [../research/phase-01-sources.md](../research/phase-01-sources.md)

This document uses the `to-spec` template. Rule IDs (`C`, `E`, `S`, `X`, `R`, `L`, `G`, `T`) are
referenced from test comments for traceability. Decision IDs (`D-…`) are labelled **[source]** for
principles a primary source supports, or **[choice]** for project-specific decisions the sources do
not dictate.

## Problem Statement

I am building a network simulator and need a trustworthy answer to "what happens, and in what
order?" before any networking exists. If events can run in a different order from one run to the
next, every later packet, timer and protocol model becomes impossible to test. I need a small,
understandable kernel whose behavior I can explain and verify, and nothing else yet.

## Solution

A Go package exposing a `Simulator` object. It owns a virtual clock, a Future Event Set, a private
pseudo-random generator and an optional trace observer. Callers schedule named callbacks at
simulated times; the simulator runs them one at a time in a total order (timestamp, then event ID).
Every run is reproducible. A tiny command, `netsim demo`, shows the guarantees working.

## User Stories

1. As a model author, I want to schedule a callback at an absolute simulated time, so that I can
   express "the packet arrives at 3 ms".
2. As a model author, I want to schedule relative to the current simulated time, so that I can
   express "retransmit 200 ms from now" without tracking the clock myself.
3. As a model author, I want events executed in timestamp order, so that cause precedes effect.
4. As a model author, I want same-time events to run in insertion order, so that a trace is
   explainable and identical on every run.
5. As a model author, I want to schedule events from inside a callback, including at the current
   time, so that handlers can trigger follow-up work.
6. As a model author, I want to cancel a pending event by ID, so that a timer can be stopped once
   it is no longer needed.
7. As a model author, I want a cancelled event never to execute and never to move the clock, so
   that cancelling means "it never happened".
8. As a model author, I want errors when I schedule in the past, use a negative delay, overflow the
   clock or pass a nil callback, so that my bugs surface at the call site.
9. As a model author, I want to advance one event (`Step`), to completion (`Run`), or to a time
   boundary (`RunUntil`), so that I can inspect state wherever I choose.
10. As a model author, I want to stop a run from inside a callback and resume later, so that I can
    pause at an interesting state without losing the rest of the scenario.
11. As a model author, I want to know why an execution call ended, so that I can tell normal
    completion apart from a safety stop.
12. As a model author, I want a finite event budget per execution call, so that an accidental
    zero-delay loop cannot hang my program.
13. As a model author, I want callback panics to reach my code with the simulator still usable, so
    that failures are visible and debuggable.
14. As a model author, I want seeded randomness owned by each simulator, so that scenarios with
    random loss or jitter replay exactly.
15. As a model author, I want separate simulators to be fully independent, so that tests cannot
    interfere with each other.
16. As a test author, I want to observe executed events (ID, name, simulated time), so that I can
    assert on traces.
17. As a test author, I want tracing to be optional and behavior-neutral, so that enabling it in
    CI is safe.
18. As a learner, I want a runnable demo with a known expected trace, so that I can see each
    guarantee in action.
19. As a CI job, I want a JSON trace mode with integer timestamps, so that I can compare demo
    output byte for byte.
20. As a maintainer, I want randomized differential tests, a bounded fuzz target and benchmarks,
    so that ordering bugs and performance regressions are caught automatically.

## Behavioral specification

### SIM-01 — Virtual clock

| ID | Rule |
|----|------|
| C1 | A new simulator's clock reads 0. |
| C2 | The clock jumps directly to the timestamp of each event as it executes. Nothing happens between events. |
| C3 | The clock never decreases. |
| C4 | Negative timestamps and negative delays are rejected with an error. |
| C5 | A relative schedule whose result does not fit in int64 nanoseconds is rejected with an error. |
| C6 | Cancelling an event never moves the clock. |

### SIM-02 — Event representation and lifecycle

| ID | Rule |
|----|------|
| E1 | Every event has a unique, stable `EventID`, a timestamp, a name and a callback. |
| E2 | Lifecycle: **pending** → **executed** or **cancelled**. Both are terminal; an event never becomes pending again. |
| E3 | IDs are issued sequentially from 1 per simulator. ID 0 means "no event" and is never issued. |
| E4 | When every ID has been issued, scheduling fails with an error. IDs never wrap around. |
| E5 | The engine drops its reference to an event's callback when that event executes or is cancelled, and keeps no per-event history afterwards — only counters. |

### SIM-03 — Scheduling

| ID | Rule |
|----|------|
| S1 | `ScheduleAfter` measures its delay from the current simulated time. |
| S2 | Execution order is increasing timestamp, then increasing event ID. Equal timestamps therefore run in insertion order. |
| S3 | Scheduling before the current time is rejected. Scheduling *at* the current time is allowed. |
| S4 | A nil callback is rejected. |
| S5 | A callback may schedule events, including at the current timestamp. They receive larger IDs, so they run after every event already scheduled for that timestamp. |
| S6 | A rejected schedule changes nothing: no ID is consumed and nothing is queued. |

### SIM-04 — Cancellation

| ID | Rule |
|----|------|
| X1 | `Cancel` removes a pending event from the Future Event Set immediately. That event never executes. |
| X2 | Cancelling an ID this simulator never issued (including 0) reports `ErrEventNotFound`. |
| X3 | Cancelling an executed or already-cancelled event reports `ErrEventNotPending`. |
| X4 | Cancellation never changes the order of other events and never moves the clock. |
| X5 | A rejected cancellation changes nothing. |

### SIM-05 — Simulation execution

| ID | Rule |
|----|------|
| R1 | `Step` executes at most one event. It is an execution call with budget 1 and no time boundary. |
| R2 | `Run` executes until no pending event remains, a stop is requested, or the budget is reached. |
| R3 | `RunUntil(T)` executes events with timestamp ≤ T. A boundary before the current time is an error and executes nothing. Events beyond T stay pending. |
| R4 | The clock moves only when an event executes; reaching a boundary without an event does not move it. |
| R5 | Termination reasons: `StopRequested` has priority over everything. Otherwise, if no eligible event remains: `QueueExhausted` (nothing pending) or `TimeBoundaryReached`. Only if an eligible event remains but the budget is used up: `EventBudgetExhausted`. |
| R6 | `Stop` records a request. A running execution call returns `StopRequested` once the current callback finishes. With no call running, the next call returns `StopRequested` having executed nothing. The call that reports the request consumes it; later calls run normally. |
| R7 | Stopping, budget exhaustion and errors never discard pending events. Execution resumes in a later call. |
| R8 | An execution call made while another is in progress (from a callback or tracer) is rejected with `ErrReentrant`. The outer call continues normally. |
| R9 | **Panic policy.** A callback or tracer panic is never swallowed. It propagates unchanged to the caller of `Step`, `Run` or `RunUntil`. Before it propagates, bookkeeping is restored: the simulator is no longer marked running and any stop request is cleared. The panicking event already left the queue and counts as executed and traced; events its callback scheduled earlier stay pending. The caller may resume afterwards. |
| R10 | Callbacks run synchronously on the caller's goroutine. |

### SIM-06 — Execution limits

| ID | Rule |
|----|------|
| L1 | The event budget is the maximum number of events one execution call may execute. It must be positive. The default is `DefaultMaxEvents` (1,000,000). |
| L2 | Cancelled events are never counted as executed. |
| L3 | On budget exhaustion the remaining events stay pending and `Result.Executed` equals the budget. |

### SIM-07 — Deterministic randomness

| ID | Rule |
|----|------|
| G1 | Each simulator owns one pseudo-random generator, seeded at construction with `WithSeed`. Default seed: `DefaultSeed` (1). |
| G2 | The engine never uses package-level random functions for simulated behavior. |
| G3 | Simulator instances never share or alter each other's generator state. |
| G4 | **Reproducibility scope.** The same scenario, seed and Go toolchain version produce byte-identical traces. Reproducibility across different Go versions is not promised (see D-G1). |

### SIM-08 — Event tracing

| ID | Rule |
|----|------|
| T1 | Tracing is optional. A tracer, if set, is called once per executed event, before that event's callback, with the clock already at the event's time. |
| T2 | A trace record is the event's ID, name and simulated timestamp — nothing else. No wall-clock time, no memory addresses. |
| T3 | The engine stores no trace. The caller collects or streams records. |
| T4 | Tracing does not change simulation results. |
| T5 | **Tracer contract.** A tracer must not mutate simulation state or draw random numbers. Reentrant execution is rejected automatically; other mutations are a contract violation with undefined ordering. |
| T6 | **Canonical encoding.** One JSON object per executed event, in execution order: `{"id":N,"name":"…","time_ns":N}` where `time_ns` is an integer. |

## Implementation Decisions

**Engine module (`internal/sim`).** Independent of any CLI.

- Public types: `Simulator`, `Event` (ID, Name, Time), `EventID`, `Callback`, `Tracer`, `Option`,
  `Reason`, `Result` (Reason, Executed).
- Construction: `New(opts ...Option) (*Simulator, error)`. Invalid options fail at construction,
  never at execution. Options: `WithSeed(uint64)`, `WithMaxEvents(int)`, `WithTracer(Tracer)`.
  Constants: `DefaultMaxEvents`, `DefaultSeed`.
- Operations: `Now`, `ScheduleAt`, `ScheduleAfter`, `Cancel`, `Pending`, `Executed`, `Cancelled`,
  `Step`, `Run`, `RunUntil`, `Stop`, `RNG`.
- `Event` is a small immutable value. It is both the handle returned by scheduling and the record
  passed to a tracer. Its JSON field names are the canonical trace keys.
- Errors are sentinel values usable with `errors.Is`, wrapped with the offending values:
  `ErrNilCallback`, `ErrNegativeTimestamp`, `ErrNegativeDelay`, `ErrScheduleInPast`,
  `ErrTimeOverflow`, `ErrIDsExhausted`, `ErrEventNotFound`, `ErrEventNotPending`,
  `ErrBoundaryInPast`, `ErrReentrant`, `ErrInvalidMaxEvents`, `ErrNilTracer`.
- `Step`, `Run`, `RunUntil` return `(Result, error)`. When `err != nil`, `Result` is zero and must
  be ignored.
- No package-level mutable state. A `Simulator` is single-goroutine.

**Demonstration module (`cmd/netsim`).** `netsim demo` prints a human-readable trace and final
state; `netsim demo -json` prints the canonical trace and final state as one JSON document. The CLI
imports the engine; the engine imports nothing from the CLI.

## Design decisions and their support

### Time, events and ordering

- **D-T1 [source]** Time is an integer. ns-3: "_ns-3_ internally represents simulation times and
  durations as 64-bit signed integers"; its table gives nanosecond resolution a span of "~292 years".
  OMNeT++: its "`SimTime` class stores simulation time in a 64-bit integer, using decimal
  fixed-point representation", and earlier versions that used `double` "caused problems in long
  simulations that relied on fine-grained timing". **[choice]** NetSim fixes the unit to nanoseconds
  by using Go's `time.Duration` as a plain integer count. No wall-clock API is involved.
- **D-T2 [source]** The clock jumps between events rather than ticking. ns-3: "the simulator will
  immediately jump from 100 seconds to 200 seconds (of simulation time) to execute the next event".
  OMNeT++: "Simulation time never elapses inside handleMessage() calls, only between them."
- **D-T3 [source]** Ties are broken by insertion order. ns-3: "Events are handled in increasing
  order of simulator time, and in the case of two events with the same scheduled time, the event
  with the lowest unique ID (a monotonically increasing counter) will be handled first." OMNeT++
  orders by arrival time, then "higher scheduling priority", then the event "scheduled/sent earlier"
  (Simple Modules §4.1.3). **[choice]** NetSim uses two levels only — timestamp, then ID — and
  omits OMNeT++'s priority level, which that manual calls "rarely used in practice". The ID doubles
  as the insertion sequence number, so no extra field is needed.
- **D-T4 [source]** Same-time events scheduled from a callback run after those already queued. ns-3
  on `ScheduleNow`: "they will execute _after_ the current event is finished executing but _before_
  the simulation time is changed for the next event." **[choice]** NetSim needs no separate
  `ScheduleNow`: a schedule at the current time gets a larger ID and therefore follows every
  earlier same-time event.
- **D-T5 [source]** Events are "delayed function calls": "a discrete event simulation is not much
  different from a “normal” program where the functions are not called immediately, but are marked
  with a “time”" (ns-3 §2.1.1). This is why a NetSim event is a name, a time and a `Callback`.
- **D-T6 [source]** Naming and meaning of the two scheduling forms follow OMNeT++: `scheduleAt()`
  takes an absolute time and `scheduleAfter()` "takes a delta instead of an absolute simulation
  time" (§4.7.1).

### Future Event Set

- **D-Q1 [source]** The pending events live in one structure, the Future Event Set. OMNeT++:
  "Discrete event simulation maintains the set of future events in a data structure often called
  FES (Future Event Set) or FEL (Future Event List)." ns-3: "The main job of the Scheduler classes
  is to maintain the priority queue of future events."
- **D-Q2 [source]** A binary heap is a sound default. OMNeT++: "the default FES implementation
  uses binary heap as the data structure" and "Binary heap is generally considered to be the best
  FES algorithm for discrete event simulation". ns-3 offers several schedulers because "there is no
  one best strategy for the priority queue". **[choice]** NetSim uses one heap on `container/heap`,
  as the project constraints require.
- **D-Q3 [source]** The `heap.Interface` contract: "Push and Pop in this interface are for package
  heap's implementation to call. To add and remove things from the heap, use heap.Push and
  heap.Pop." Documented costs: `Init` "O(n)", `Push`, `Pop` and `Remove` each "O(log n)". The
  package's priority-queue example compares priority only, so it defines no order for equal
  priorities; a FIFO tie-break therefore has to be part of `Less` (see D-T3).
- **D-Q4 [source]** Cancellation can be eager or lazy. ns-3: "Removal implies removal from the
  scheduler data structure, while cancel keeps them in the data structure but sets a boolean flag",
  and "cancelled events consumes more memory in the scheduler data structure". **[choice]** NetSim
  removes the entry eagerly (`heap.Remove` at its stored index) so that cancelled callbacks do not
  linger and the cancelled event cannot move the clock (C6).
- **D-Q5 [source]** Cancelling something that is not pending is harmless in OMNeT++: "cancelEvent()
  has no effect if the message is not scheduled at that time." **[choice]** NetSim reports it
  instead (`ErrEventNotFound`, `ErrEventNotPending`), because a silently ignored cancel usually
  hides a bug in the model.
- **D-Q6 [choice]** A map from `EventID` to queue entry provides the lookup for cancellation, and
  each entry stores its heap position. This keeps cancel at O(log n) without scanning.

### Execution and limits

- **D-X1 [source]** Single-threaded execution. ns-3: "DefaultSimulatorImpl This is a classic
  sequential discrete event simulator engine which uses a single thread of execution." OMNeT++:
  "the simulation program is single-threaded."
- **D-X2 [source]** The run loop ends when the queue is empty or a stop is requested. ns-3: "it will
  sequentially execute all scheduled events in order from oldest to most recent until there are
  either no more events left in the event queue or Simulator::Stop has been called."
- **D-X3 [source]** Simulations need limits. OMNeT++ offers `sim-time-limit` and `cpu-time-limit`
  (the CPU limit "is only checked every N events"). **[choice]** NetSim's limit is counted in
  events (L1): a deterministic kernel cannot use a wall-clock timeout without losing
  reproducibility, and counting events needs no sampling interval.
- **D-X4 [choice]** Termination reason precedence (R5). No source defines what to report when two
  end conditions hold at once. NetSim reports the budget only when an eligible event was actually
  withheld, so `EventBudgetExhausted` always means "raising the budget would change the outcome".
- **D-X5 [choice]** A latched stop request that is consumed by the execution call which reports it
  (R6). This guarantees no stop request is silently dropped while still letting a later call resume.
- **D-X6 [choice]** Reentrant execution is rejected rather than made to work (R8). A callback that
  could run the queue would create a second, nested notion of "now" and of the termination reason.
- **D-X7 [choice]** Panic policy (R9): propagate unchanged, restore bookkeeping, stay usable. The
  sources read do not prescribe a policy for user-callback panics.

### Randomness

- **D-G1 [source]** `math/rand/v2`: "Package rand implements pseudo-random number generators
  suitable for tasks such as simulation". Its `NewPCG` doc: "NewPCG returns a new PCG seeded with
  the given values", and `PCG` "is a PCG generator with 128 bits of internal state". In go1.25.1 the
  constructor stores the two values as the state directly (`&PCG{seed1, seed2}`). The package
  documentation contains no promise that sequences are stable across Go versions — only test-file
  comments state that intent — hence G4.
- **D-G2 [choice]** Algorithm PCG, state initialized as `NewPCG(seed, seed)`, reached through
  `RNG`. PCG is fast with small state, which suits a simulator. A fixed, documented mapping from
  one 64-bit seed to the 128-bit state keeps replay simple.
- **D-G3 [source]** No shared generator: "Both types should be used by a single goroutine at a
  time", and only the package-level convenience functions are "safe for concurrent use". NetSim
  therefore never uses the package-level functions (G2) and gives each simulator its own `Rand`.
- **D-G4 [source]** Seeded replay is the point: "Starting from the same seed, RNGs always produce
  the same sequence of random numbers." (OMNeT++ Simulation Library §7.3).

### Tracing

- **D-S1 [source]** A hook that runs before each event is an established pattern: ns-3 documents
  `PreEventHook` for "any housekeeping actions before the next event actually executes".
  **[choice]** NetSim's tracer is a push callback invoked before each event's callback (T1), and the
  engine keeps no history (T3), so a long run cannot accumulate unbounded memory inside the engine.
- **D-S2 [choice]** The canonical encoding (T6) is the JSON form of `Event`. Integer nanoseconds
  avoid rounding and locale differences, and the record has no field that could carry a
  nondeterministic value.

## Testing Decisions

**What a good test is here.** It exercises a public operation and observes only public state: return
values, `Now`, `Pending`, `Executed`, `Cancelled`, what callbacks recorded, and tracer output.
Expected values are worked out by hand from the rules above, never recomputed the way the engine
computes them. No internal type, method or field is referenced, with one documented exception.

**Seams under test**

| Seam | What it catches | What it misses |
|------|-----------------|----------------|
| 1. Public API of `internal/sim` (primary) | Every rule C–T: ordering, cancellation, limits, panics, determinism, tracing | Heap-shape problems that do not change observed order (harmless by definition); ID exhaustion, which is unreachable through the public API |
| 2. Output of the demo command | Regressions in the demonstration and its canonical JSON | Flag parsing and exit codes of `main`, which is kept too thin to fail |
| White-box exception: ID exhaustion (E4) | Wraparound of the ID counter | — |

**Test layers**

1. Example-based behavior tests, written test-first, one rule at a time.
2. **Differential and property tests.** Random scripts of scheduling, cancellation, stop and
   execution operations are generated from recorded seeds and applied in lockstep to the engine and
   to a reference model: a plain slice kept sorted by timestamp with a *stable* sort so insertion
   order survives ties. The model shares no code, comparator or data structure with the engine.
   Checked after every operation: time never decreases; executed IDs are unique; cancelled events
   never execute; every executed event was scheduled; pending count, counters, clock and termination
   reason agree with the model. A second test replays identical workloads through `Step` alone and
   through `Run` alone and requires identical traces.
3. **Fuzz target.** A byte-string decoder maps input to a bounded sequence of operations (at most 64
   operations, budget at most 32 events per call, no self-reproducing callbacks), so fuzzing cannot
   build an unbounded simulation. It checks the same invariants plus that invalid inputs return
   errors instead of panicking. Any failing input the fuzzer finds is kept under `testdata/fuzz` as
   a regression case.
4. **Benchmarks** for scheduling and for running workloads of about 1,000, 10,000 and 100,000
   events, reporting time and allocations. No performance targets are assumed; results are measured
   and reported.

**Why these layers, from the sources.**

- The fuzz target is kept "fast and deterministic" and free of shared state, as the `testing`
  package requires of fuzz functions; its argument types are restricted to the ones fuzzing supports.
- Fuzzing is run with a `-fuzz` pattern, which "Only one such fuzz test must match", for a bounded
  `-fuzztime`. "Go fuzzing uses coverage guidance to intelligently walk through the code being
  fuzzed"; it requires "AMD64 and ARM64".
- Failing inputs are regression cases by construction: the engine writes them to `testdata/fuzz`,
  and a failing input "will now be run by default with `go test`, serving as a regression test once
  the bug has been fixed".
- Benchmarks use `b.Loop`, because the `testing` documentation says "New benchmarks should prefer
  using [B.Loop]". They are only executed when `-bench` is given, and report allocations through
  `ReportAllocs`, which "enables malloc statistics for this benchmark".

**Prior art.** None: this is the first code in the repository.

## Out of Scope

Network packets; hosts, routers, switches; links; Ethernet and IP; TCP and UDP; DNS and HTTP; real
network sockets; any frontend or HTTP API; databases; distributed simulation; parallel event
execution; a plugin architecture; placeholder packages for later phases.

Also not provided in Phase 1: concurrent use of one `Simulator` (it is single-goroutine, like
`rand.Rand`), wall-clock-paced "real time" execution, snapshot/restore of a run, message priorities.

## Further Notes

- **What the sources do not say.** None of the pages read defines a tie-break between competing
  termination reasons, a policy for panics in user callbacks, or what `Stop` means when no run is in
  progress. Rules R5, R6 and R9 are therefore NetSim's own decisions, documented above.
- **OMNeT++ as reference only.** Its model (messages, modules, gates, priorities) is not copied.
  NetSim borrows the concepts — Future Event Set, absolute and relative scheduling, cancellation,
  seeded RNGs — and nothing of its implementation.
- **Environment.** `go test -race` is unsupported on the development machine used for this phase
  (the race detector requires cgo and a C compiler, neither available). It is listed in the
  verification commands and must be reported as not run, not as passed.
- **Why a single-threaded kernel is enough.** Every event sees the fully completed effects of the
  previous one, which is what makes a trace reproducible. Packet transmission and retransmission
  timers later become ordinary scheduled events on this same queue.
