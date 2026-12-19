package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"netsim/internal/sim"
)

// wantOutput is the text `netsim demo` must print, from the Phase 1
// requirements.
const wantOutput = `NetSim demo: a deterministic discrete-event simulation kernel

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
`

// Acceptance: the demonstration schedules A at 30 ms, B at 10 ms, C and D at
// 20 ms and E at 40 ms, cancels E, lets B's callback schedule F at 20 ms, and
// reports the documented trace and final state.
func TestDemoPrintsDocumentedTraceAndState(t *testing.T) {
	var out bytes.Buffer
	if err := demo(&out, false); err != nil {
		t.Fatalf("demo() error = %v, want nil", err)
	}
	if got := out.String(); got != wantOutput {
		t.Errorf("demo printed\n%s\nwant\n%s", got, wantOutput)
	}
}

// Acceptance: the JSON mode carries the same outcome, uses integer
// timestamps, and is identical from one run to the next.
func TestDemoJSONReportsDocumentedOutcome(t *testing.T) {
	var out bytes.Buffer
	if err := demo(&out, true); err != nil {
		t.Fatalf("demo() error = %v, want nil", err)
	}

	var report demoReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decoding the JSON output: %v", err)
	}
	wantTrace := []sim.Event{
		{ID: 2, Name: "B", Time: 10 * time.Millisecond},
		{ID: 3, Name: "C", Time: 20 * time.Millisecond},
		{ID: 4, Name: "D", Time: 20 * time.Millisecond},
		{ID: 6, Name: "F", Time: 20 * time.Millisecond},
		{ID: 1, Name: "A", Time: 30 * time.Millisecond},
	}
	if !slices.Equal(report.Trace, wantTrace) {
		t.Errorf("trace = %+v, want %+v", report.Trace, wantTrace)
	}
	if report.Executed != 5 || report.Cancelled != 1 || report.Pending != 0 || report.Time != 30*time.Millisecond {
		t.Errorf("final state = %+v, want 5 executed, 1 cancelled, 0 pending at 30ms", report)
	}
	for _, fragment := range []string{`"time_ns": 10000000`, `"time_ns": 20000000`, `"time_ns": 30000000`} {
		if !strings.Contains(out.String(), fragment) {
			t.Errorf("JSON output lacks %s, so timestamps are not integer nanoseconds", fragment)
		}
	}

	var again bytes.Buffer
	if err := demo(&again, true); err != nil {
		t.Fatalf("second demo() error = %v, want nil", err)
	}
	if !bytes.Equal(out.Bytes(), again.Bytes()) {
		t.Errorf("two JSON runs differ:\n%s\n---\n%s", out.Bytes(), again.Bytes())
	}
}

func TestRunHandlesItsCommandLine(t *testing.T) {
	t.Run("demo -json goes through run", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if err := run([]string{"demo", "-json"}, &out, &errOut); err != nil {
			t.Fatalf("run(demo -json) error = %v, want nil", err)
		}
		if !json.Valid(out.Bytes()) {
			t.Errorf("run(demo -json) printed %q, want JSON", out.String())
		}
	})
	// A problem with the command line itself is a usageError, which main
	// follows with the usage text.
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"demo with an extra argument", []string{"demo", "extra"}, `demo takes no arguments, got "extra"`},
		{"unknown command", []string{"simulate"}, `unknown command "simulate"`},
		{"no command", nil, "no command given"},
	} {
		t.Run(tc.name+" is a usage error", func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := run(tc.args, &out, &errOut)
			var badCommand usageError
			if !errors.As(err, &badCommand) {
				t.Fatalf("run(%q) error = %v, want a usageError", tc.args, err)
			}
			if got := badCommand.Error(); got != tc.want {
				t.Errorf("usageError.Error() = %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("help prints the usage", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if err := run([]string{"help"}, &out, &errOut); err != nil {
			t.Fatalf("run(help) error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "Usage:") {
			t.Errorf("run(help) printed %q, want the usage text", out.String())
		}
	})
	t.Run("demo -h prints the options and succeeds", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if err := run([]string{"demo", "-h"}, &out, &errOut); err != nil {
			t.Fatalf("run(demo -h) error = %v, want nil", err)
		}
		if !strings.Contains(errOut.String(), "-json") {
			t.Errorf("run(demo -h) printed %q to stderr, want the options", errOut.String())
		}
	})
	t.Run("an unknown flag is an error", func(t *testing.T) {
		var out, errOut bytes.Buffer
		if err := run([]string{"demo", "-nope"}, &out, &errOut); err == nil {
			t.Fatal("run(demo -nope) error = nil, want an error")
		}
	})
}
