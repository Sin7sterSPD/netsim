# NetSim

NetSim is a network simulator written from scratch in Go.

**Phase 1 delivers the foundation only: a deterministic discrete-event simulation
kernel.** There are no packets, hosts, routers, links or protocols yet. The kernel answers one
question reliably — *what happens, and in what order?* — so that later networking models can be
tested against a reproducible base.

## Requirements

- Go 1.25.1 or newer. Phase 1 was developed and verified with go1.25.1 on windows/amd64.
- Nothing else: the Go standard library only.

## Try it

```sh
go run ./cmd/netsim demo
```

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

`go run ./cmd/netsim demo -json` prints the same result as one JSON document with integer
nanosecond timestamps, for automated comparison.

## Use the kernel

The engine lives in `internal/sim`, so only code inside this module can import it. This is the
scenario of `Example` in `internal/sim/example_test.go`, whose output the test runner checks
(error handling and imports omitted here):

```go
s, _ := sim.New()

// Scheduled out of order. C and D share a timestamp.
for _, e := range []struct {
	name string
	at   time.Duration
}{{"A", 30 * time.Millisecond}, {"B", 10 * time.Millisecond}, {"C", 20 * time.Millisecond}, {"D", 20 * time.Millisecond}} {
	s.ScheduleAt(e.name, e.at, func() { fmt.Printf("%v: %s\n", s.Now(), e.name) })
}

// A pending event is cancelled by its ID and never runs.
e, _ := s.ScheduleAt("E", 40*time.Millisecond, func() { fmt.Println("E ran") })
s.Cancel(e.ID)

res, _ := s.Run()
fmt.Println(res.Executed, "events executed:", res.Reason)
```

```text
10ms: B
20ms: C
20ms: D
30ms: A
4 events executed: queue exhausted
```

| Operation | What it does |
|-----------|--------------|
| `New(opts...)` | Creates a simulator. Options: `WithSeed`, `WithMaxEvents`, `WithTracer`. |
| `Now()` | The current simulated time, in nanoseconds. |
| `ScheduleAt(name, at, cb)` | Runs `cb` at an absolute simulated time. |
| `ScheduleAfter(name, delay, cb)` | Runs `cb` at a delay from the current simulated time. |
| `Cancel(id)` | Removes a pending event for good. |
| `Pending()`, `Executed()`, `Cancelled()` | Counters. |
| `Step()` | Executes the event that is due next. |
| `Run()` | Executes until the queue is empty, `Stop` is called or the event budget is used up. |
| `RunUntil(t)` | Executes the events due at or before `t`. |
| `Stop()` | Ends the running execution call once the current callback returns. |
| `RNG()` | The simulator's own seeded random generator. |

## What the kernel guarantees

- **The clock only moves when an event executes**, and it never moves backwards.
- **Events run in timestamp order.** Events with the same timestamp run in the order they were
  scheduled, including events that a callback schedules for "now".
- **A cancelled event never executes** and never moves the clock.
- **Every run is bounded and explained.** Each execution call has a finite event budget, and its
  `Result` says why it stopped: queue exhausted, time boundary reached, stop requested or event
  budget exhausted.
- **A scenario with a given seed replays exactly**, for the same Go toolchain version.
- **Nothing is swallowed.** Invalid input returns an error. A panic in a callback reaches the
  caller, and the simulator is usable afterwards.
- **A `Simulator` is used from one goroutine.** It is not safe for concurrent use.

The complete rules, with the primary sources behind each design decision, are in
[docs/specs/phase-01.md](docs/specs/phase-01.md).

## Layout

```text
go.mod                 module netsim, go 1.25.1
internal/sim/          the engine: event model, Future Event Set, execution, options, errors
cmd/netsim/            the demonstration command
docs/specs/            the Phase 1 behavioral specification
docs/learning/         the Phase 1 learning notes
docs/research/         findings from the primary sources, with quotations
```

## Verify

```sh
go version
go fmt ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...                         # needs cgo and a C compiler
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -bench=. -benchmem ./internal/sim
go test -run '^$' -fuzz '^FuzzScheduler$' -fuzztime 30s ./internal/sim
go run ./cmd/netsim demo
```

`internal/sim/testdata/fuzz/FuzzScheduler` holds inputs recorded by the fuzzing engine. `go test`
replays them on every run.

## Further reading

- [Learning notes for Phase 1](docs/learning/phase-01.md): what discrete-event simulation is, and
  why the kernel is built the way it is.
- [Phase 1 specification](docs/specs/phase-01.md).
- [Primary sources](docs/research/phase-01-sources.md): the ns-3 and OMNeT++ manuals, and the Go
  documentation for `container/heap`, `math/rand/v2`, `testing` and fuzzing.
