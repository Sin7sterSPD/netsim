package sim

import (
	"errors"
	"math"
	"testing"
)

// E4, E3: event IDs are issued up to the largest value and then run out.
// Scheduling fails with ErrIDsExhausted instead of wrapping around to 0, and
// the IDs already issued keep behaving normally.
//
// This is the one white-box test in the package: exhausting a 64-bit ID space
// cannot be reached through the public API, so the counter is set directly.
func TestEventIDsNeverWrapAround(t *testing.T) {
	// ScheduleAt increments the counter before assigning, so from two below
	// the maximum exactly two IDs are left.
	s := &Simulator{lastID: math.MaxUint64 - 2, pending: eventQueue{index: make(map[EventID]*entry)}}
	cb := func() {}

	penultimate, err := s.ScheduleAt("first", 0, cb)
	if err != nil {
		t.Fatalf("ScheduleAt(first) error = %v, want nil", err)
	}
	last, err := s.ScheduleAt("second", 0, cb)
	if err != nil {
		t.Fatalf("ScheduleAt(second) error = %v, want nil", err)
	}
	if penultimate.ID != math.MaxUint64-1 || last.ID != math.MaxUint64 {
		t.Errorf("IDs = %d and %d, want %d and %d", penultimate.ID, last.ID, uint64(math.MaxUint64-1), uint64(math.MaxUint64))
	}

	ev, err := s.ScheduleAt("third", 0, cb)
	if !errors.Is(err, ErrIDsExhausted) {
		t.Errorf("ScheduleAt(third) error = %v, want ErrIDsExhausted", err)
	}
	if ev != (Event{}) {
		t.Errorf("ScheduleAt(third) event = %+v, want the zero Event", ev)
	}
	if got := s.Pending(); got != 2 {
		t.Errorf("Pending() = %d, want 2: the rejected schedule must queue nothing", got)
	}

	// Events scheduled before exhaustion are ordinary events.
	if err := s.Cancel(last.ID); err != nil {
		t.Errorf("Cancel(last) error = %v, want nil", err)
	}
	if err := s.Cancel(last.ID); !errors.Is(err, ErrEventNotPending) {
		t.Errorf("second Cancel(last) error = %v, want ErrEventNotPending", err)
	}
	if err := s.Cancel(EventID(0)); !errors.Is(err, ErrEventNotFound) {
		t.Errorf("Cancel(0) error = %v, want ErrEventNotFound", err)
	}
}
