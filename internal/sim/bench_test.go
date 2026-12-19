package sim_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"netsim/internal/sim"
)

// benchSizes are the workload sizes every benchmark family runs.
var benchSizes = []int{1_000, 10_000, 100_000}

// noop is one shared callback for all benchmark events, so that the
// allocations a benchmark reports are the engine's, not closures'.
var noop sim.Callback = func() {}

// benchTimes returns n pseudo-random timestamps. They are generated from a
// fixed seed, so every run of a benchmark schedules the same workload. Many
// timestamps coincide, as they would in a real model.
func benchTimes(n int) []time.Duration {
	rnd := rand.New(rand.NewPCG(uint64(n), 1))
	times := make([]time.Duration, n)
	for i := range times {
		times[i] = time.Duration(rnd.Int64N(int64(n))) * time.Microsecond
	}
	return times
}

// queuedSim returns a simulator with one event scheduled at each timestamp.
func queuedSim(b *testing.B, times []time.Duration) *sim.Simulator {
	b.Helper()
	s, err := sim.New()
	if err != nil {
		b.Fatal(err)
	}
	for _, at := range times {
		if _, err := s.ScheduleAt("bench", at, noop); err != nil {
			b.Fatal(err)
		}
	}
	return s
}

// BenchmarkSchedule measures scheduling n events into an empty simulator.
func BenchmarkSchedule(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("events=%d", n), func(b *testing.B) {
			times := benchTimes(n)
			b.ReportAllocs()
			for b.Loop() {
				s, err := sim.New()
				if err != nil {
					b.Fatal(err)
				}
				for _, at := range times {
					if _, err := s.ScheduleAt("bench", at, noop); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

// BenchmarkRun measures executing n scheduled events to completion, starting
// from a full queue.
//
// The scheduling is done outside the timed region. It is done in batches,
// because each timer stop reads the runtime's memory statistics, and that
// cost must not dominate a short measurement. This benchmark therefore uses
// the b.N loop style: b.Loop does not allow the timer to be stopped inside
// the loop.
func BenchmarkRun(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("events=%d", n), func(b *testing.B) {
			times := benchTimes(n)
			batch := max(1, 200_000/n)
			var ready []*sim.Simulator
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if len(ready) == 0 {
					b.StopTimer()
					ready = make([]*sim.Simulator, batch)
					for j := range ready {
						ready[j] = queuedSim(b, times)
					}
					b.StartTimer()
				}
				s := ready[len(ready)-1]
				ready = ready[:len(ready)-1]
				res, err := s.Run()
				if err != nil {
					b.Fatal(err)
				}
				if res.Executed != n {
					b.Fatalf("Run() executed %d events, want %d", res.Executed, n)
				}
			}
		})
	}
}

// BenchmarkChain measures n events in which each callback schedules the next
// one at the current time. The queue never holds more than one event, so
// this is the cost of the execution loop itself, without heap depth.
func BenchmarkChain(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("events=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s, err := sim.New()
				if err != nil {
					b.Fatal(err)
				}
				// n events in all: the first one, then n-1 links.
				left := n - 1
				var link func()
				link = func() {
					if left == 0 {
						return
					}
					left--
					if _, err := s.ScheduleAfter("link", 0, link); err != nil {
						b.Fatal(err)
					}
				}
				if _, err := s.ScheduleAt("link", 0, link); err != nil {
					b.Fatal(err)
				}
				res, err := s.Run()
				if err != nil {
					b.Fatal(err)
				}
				if res.Reason != sim.QueueExhausted || res.Executed != n {
					b.Fatalf("Run() = %v after %d events, want queue exhausted after %d", res.Reason, res.Executed, n)
				}
			}
		})
	}
}
