package sim

import "fmt"

// Result reports what one call to Step, Run or RunUntil did. When the call
// returns an error, Result is the zero value and must be ignored.
type Result struct {
	// Reason explains why the call stopped executing events.
	Reason Reason
	// Executed is the number of events the call executed. Cancelled events
	// are never counted.
	Executed int
}

// Reason explains why a call to Step, Run or RunUntil stopped executing
// events.
//
// When several conditions hold at once, StopRequested wins over the others,
// and EventBudgetExhausted is reported only if an event was left waiting.
type Reason uint8

const (
	// QueueExhausted means no pending event remains.
	QueueExhausted Reason = iota + 1

	// TimeBoundaryReached means events are still pending, but none is due by
	// the time boundary that was given.
	TimeBoundaryReached

	// StopRequested means Stop was called.
	StopRequested

	// EventBudgetExhausted means an event was still due, but the call had
	// already executed as many events as its budget allows.
	EventBudgetExhausted
)

// String returns the reason's name.
func (r Reason) String() string {
	switch r {
	case QueueExhausted:
		return "queue exhausted"
	case TimeBoundaryReached:
		return "time boundary reached"
	case StopRequested:
		return "stop requested"
	case EventBudgetExhausted:
		return "event budget exhausted"
	}
	return fmt.Sprintf("unknown reason (%d)", uint8(r))
}
