// Command netsim runs scenarios on the NetSim discrete-event simulation
// kernel from the command line.
//
// Phase 1 provides one command:
//
//	go run ./cmd/netsim demo        trace and final state as text
//	go run ./cmd/netsim demo -json  the same as one JSON document
//
// The command uses only the simulation kernel. It performs no networking.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"netsim/internal/sim"
)

const usage = `netsim runs scenarios on the NetSim discrete-event simulation kernel.

Usage:
	netsim demo [-json]

Commands:
	demo   Run the Phase 1 demonstration and print its event trace.
	       With -json, print the trace and the final state as one JSON document.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "netsim:", err)
		var badCommand usageError
		if errors.As(err, &badCommand) {
			fmt.Fprintln(os.Stderr)
			fmt.Fprint(os.Stderr, usage)
		}
		os.Exit(1)
	}
}

// usageError reports a problem with the command line itself, as opposed to a
// problem while running a command. main prints the usage after it.
type usageError string

func (e usageError) Error() string { return string(e) }

// run carries out one command. It writes results to stdout and diagnostics to
// stderr, so it can be tested without a process.
func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return usageError("no command given")
	}
	switch args[0] {
	case "demo":
		return runDemo(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		return usageError(fmt.Sprintf("unknown command %q", args[0]))
	}
}

func runDemo(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	flags.SetOutput(stderr)
	asJSON := flags.Bool("json", false, "print the trace and the final state as one JSON document")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil // the flag package has already printed the options
		}
		return err
	}
	if flags.NArg() != 0 {
		return usageError(fmt.Sprintf("demo takes no arguments, got %q", flags.Arg(0)))
	}
	return demo(stdout, *asJSON)
}

// documentedTrace is the execution trace the demonstration must produce. IDs
// follow the scheduling order: A, B, C, D, E, then F from B's callback.
var documentedTrace = []sim.Event{
	{ID: 2, Name: "B", Time: 10 * time.Millisecond},
	{ID: 3, Name: "C", Time: 20 * time.Millisecond},
	{ID: 4, Name: "D", Time: 20 * time.Millisecond},
	{ID: 6, Name: "F", Time: 20 * time.Millisecond},
	{ID: 1, Name: "A", Time: 30 * time.Millisecond},
}

// The final state the demonstration must reach.
const (
	documentedExecuted  = 5
	documentedCancelled = 1
	documentedFinalTime = 30 * time.Millisecond
)

// demoReport is the outcome of the demonstration. Its JSON form is what
// `netsim demo -json` prints.
type demoReport struct {
	Trace     []sim.Event   `json:"trace"`
	Executed  int           `json:"executed"`
	Cancelled int           `json:"cancelled"`
	Pending   int           `json:"pending"`
	Time      time.Duration `json:"time_ns"`
}

// demo runs the demonstration, checks that it produced its documented
// outcome, and writes the report to w, as text or as JSON.
func demo(w io.Writer, asJSON bool) error {
	var trace []sim.Event
	s, err := sim.New(sim.WithTracer(func(ev sim.Event) { trace = append(trace, ev) }))
	if err != nil {
		return err
	}

	noop := sim.Callback(func() {})
	schedule := func(name string, at time.Duration, cb sim.Callback) error {
		_, err := s.ScheduleAt(name, at, cb)
		return err
	}
	var callbackErr error

	// Scheduled in this order.
	if err := schedule("A", 30*time.Millisecond, noop); err != nil {
		return err
	}
	// B's callback schedules F at 20 ms. C and D are already queued for that
	// time, so F runs after them.
	if err := schedule("B", 10*time.Millisecond, func() {
		callbackErr = schedule("F", 20*time.Millisecond, noop)
	}); err != nil {
		return err
	}
	if err := schedule("C", 20*time.Millisecond, noop); err != nil {
		return err
	}
	if err := schedule("D", 20*time.Millisecond, noop); err != nil {
		return err
	}
	e, err := s.ScheduleAt("E", 40*time.Millisecond, noop)
	if err != nil {
		return err
	}
	// E is cancelled before anything executes.
	if err := s.Cancel(e.ID); err != nil {
		return err
	}

	if _, err := s.Run(); err != nil {
		return err
	}
	if callbackErr != nil {
		return callbackErr
	}

	report := demoReport{
		Trace:     trace,
		Executed:  s.Executed(),
		Cancelled: s.Cancelled(),
		Pending:   s.Pending(),
		Time:      s.Now(),
	}
	documented := slices.Equal(trace, documentedTrace) &&
		report.Executed == documentedExecuted &&
		report.Cancelled == documentedCancelled &&
		report.Pending == 0 &&
		report.Time == documentedFinalTime
	if !documented {
		return fmt.Errorf("the demonstration did not produce its documented outcome:\n\n%s", report.text())
	}

	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	fmt.Fprint(w, report.text())
	return nil
}

// text is the human-readable form of the report.
func (r demoReport) text() string {
	var b strings.Builder
	fmt.Fprint(&b, `NetSim demo: a deterministic discrete-event simulation kernel

Scheduled, in this order: A at 30ms, B at 10ms, C at 20ms, D at 20ms, E at 40ms.
Cancelled before it could execute: E.
B's callback schedules F at 20ms while the simulation runs.

Execution trace (virtual time: event):
`)
	for _, ev := range r.Trace {
		fmt.Fprintf(&b, "  %v: %s\n", ev.Time, ev.Name)
	}
	fmt.Fprintf(&b, `
Final state:
  Executed events:    %d
  Cancelled events:   %d
  Pending events:     %d
  Final virtual time: %v
`, r.Executed, r.Cancelled, r.Pending, r.Time)
	return b.String()
}
