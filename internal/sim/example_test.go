package sim_test

import (
	"fmt"
	"time"

	"netsim/internal/sim"
)

// Events are scheduled with ScheduleAt, cancelled with Cancel and executed in
// time order by Run.
func Example() {
	s, err := sim.New()
	if err != nil {
		fmt.Println(err)
		return
	}

	// Scheduled out of order; C and D share a timestamp.
	scheduled := []scheduled{{"A", 30 * time.Millisecond}, {"B", 10 * time.Millisecond}, {"C", 20 * time.Millisecond}, {"D", 20 * time.Millisecond}}
	for _, e := range scheduled {
		if _, err := s.ScheduleAt(e.name, e.at, func() { fmt.Printf("%v: %s\n", s.Now(), e.name) }); err != nil {
			fmt.Println(err)
			return
		}
	}

	// A pending event is cancelled by its ID and never runs.
	e, err := s.ScheduleAt("E", 40*time.Millisecond, func() { fmt.Println("E ran") })
	if err != nil {
		fmt.Println(err)
		return
	}
	if err := s.Cancel(e.ID); err != nil {
		fmt.Println(err)
		return
	}

	res, err := s.Run()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("%d events executed, %d cancelled: %v\n", res.Executed, s.Cancelled(), res.Reason)
	// Output:
	// 10ms: B
	// 20ms: C
	// 20ms: D
	// 30ms: A
	// 4 events executed, 1 cancelled: queue exhausted
}
