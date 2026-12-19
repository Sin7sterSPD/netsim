package sim

import "errors"

// Errors reported by the package. Each is a sentinel value: test for it with
// errors.Is. Where useful, the error message adds the offending values.
var (
	// ErrNilCallback is reported when an event is scheduled without a
	// callback.
	ErrNilCallback = errors.New("nil callback")

	// ErrNegativeTimestamp is reported when an event is scheduled at a time
	// below zero.
	ErrNegativeTimestamp = errors.New("negative schedule time")

	// ErrScheduleInPast is reported when an event is scheduled before the
	// current simulated time.
	ErrScheduleInPast = errors.New("schedule time is before the current simulation time")

	// ErrNegativeDelay is reported when an event is scheduled with a delay
	// below zero.
	ErrNegativeDelay = errors.New("negative scheduling delay")

	// ErrTimeOverflow is reported when a relative schedule would produce a
	// timestamp beyond the largest representable simulated time.
	ErrTimeOverflow = errors.New("schedule time overflow")

	// ErrIDsExhausted is reported once every event ID has been issued. IDs
	// are never reused or wrapped around.
	ErrIDsExhausted = errors.New("event IDs exhausted")

	// ErrEventNotFound is reported when cancelling an ID that the simulator
	// never issued.
	ErrEventNotFound = errors.New("unknown event")

	// ErrEventNotPending is reported when cancelling an event that has
	// already executed or already been cancelled.
	ErrEventNotPending = errors.New("event is not pending")

	// ErrBoundaryInPast is reported when RunUntil is given a boundary before
	// the current simulated time.
	ErrBoundaryInPast = errors.New("time boundary is before the current simulation time")

	// ErrReentrant is reported when Step, Run or RunUntil is called while an
	// execution call is already running, that is from inside a callback.
	ErrReentrant = errors.New("execution called from inside a callback")

	// ErrInvalidMaxEvents is reported when WithMaxEvents is given a value
	// below one.
	ErrInvalidMaxEvents = errors.New("event budget must be positive")

	// ErrNilTracer is reported when WithTracer is given a nil tracer.
	ErrNilTracer = errors.New("nil tracer")
)
