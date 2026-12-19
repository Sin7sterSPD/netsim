package sim

import "time"

// EventID uniquely and stably identifies an event within the Simulator that
// issued it. IDs are issued sequentially from 1. The zero value means "no
// event" and is never issued. An ID stays valid after its event has executed
// or been cancelled, but then only refers to a finished event.
type EventID uint64

// Callback is the behavior of an event. It runs synchronously, on the
// goroutine running the simulation, when the event executes.
//
// A callback may read the clock, schedule events and cancel events. It must
// not call Step, Run or RunUntil: an execution call made from a callback fails
// with [ErrReentrant]. A panic in a callback is not caught. It reaches the
// caller of the execution call, and the simulator stays usable.
type Callback func()

// Event describes a scheduled event: its identifier, its human-readable name
// and the simulated time at which it is due, in nanoseconds.
//
// It is the handle returned by ScheduleAt and ScheduleAfter, and the record
// passed to a Tracer. It is a plain value and never changes.
//
// Lifecycle: an event is pending from the moment it is scheduled until it
// either executes or is cancelled. Both are final.
//
// Its JSON form, such as {"id":2,"name":"B","time_ns":10000000}, is the
// canonical machine-readable trace record. One object per executed event, in
// execution order, makes a canonical trace.
type Event struct {
	ID   EventID       `json:"id"`
	Name string        `json:"name"`
	Time time.Duration `json:"time_ns"`
}

// Tracer observes executed events. If a simulator has one, it is called once
// per executed event, before that event's callback, with the clock already at
// the event's time.
//
// A tracer must observe only. Calling Step, Run or RunUntil from a tracer
// fails with [ErrReentrant]. Scheduling or cancelling events, calling Stop or
// drawing random numbers from a tracer is a contract violation that the
// kernel does not detect.
type Tracer func(Event)
