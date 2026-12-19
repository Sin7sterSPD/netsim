package sim_test

import (
	"testing"

	"netsim/internal/sim"
)

// R5: each termination reason prints as the name the specification uses.
func TestReasonString(t *testing.T) {
	for reason, want := range map[sim.Reason]string{
		sim.QueueExhausted:       "queue exhausted",
		sim.TimeBoundaryReached:  "time boundary reached",
		sim.StopRequested:        "stop requested",
		sim.EventBudgetExhausted: "event budget exhausted",
	} {
		if got := reason.String(); got != want {
			t.Errorf("Reason(%d).String() = %q, want %q", reason, got, want)
		}
	}
}

// A Reason that is not one of the four named values still prints its number.
func TestUnknownReasonString(t *testing.T) {
	for reason, want := range map[sim.Reason]string{
		0:  "unknown reason (0)",
		99: "unknown reason (99)",
	} {
		if got := reason.String(); got != want {
			t.Errorf("Reason(%d).String() = %q, want %q", reason, got, want)
		}
	}
}
