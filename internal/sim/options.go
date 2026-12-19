package sim

import (
	"fmt"
	"math/rand/v2"
)

// DefaultMaxEvents is the event budget of a simulator created without
// WithMaxEvents. It is finite so that a runaway chain of events cannot run
// forever.
const DefaultMaxEvents = 1_000_000

// DefaultSeed seeds the random generator of a simulator created without
// WithSeed.
const DefaultSeed uint64 = 1

// Option configures a Simulator in New. An option that cannot be applied
// returns an error, which New passes on.
type Option func(*Simulator) error

// WithMaxEvents sets the event budget: the greatest number of events that one
// call to Run or RunUntil may execute. n must be positive.
func WithMaxEvents(n int) Option {
	return func(s *Simulator) error {
		if n < 1 {
			return fmt.Errorf("%w: got %d", ErrInvalidMaxEvents, n)
		}
		s.maxEvents = n
		return nil
	}
}

// WithTracer installs t as the simulator's tracer: it is called once for
// every executed event. t must not be nil.
func WithTracer(t Tracer) Option {
	return func(s *Simulator) error {
		if t == nil {
			return ErrNilTracer
		}
		s.tracer = t
		return nil
	}
}

// WithSeed seeds the simulator's random generator, which callbacks reach
// through RNG. The generator is math/rand/v2's PCG, with the seed used for
// both halves of its state. With the same Go toolchain version, the same seed
// always gives the same random numbers.
func WithSeed(seed uint64) Option {
	return func(s *Simulator) error {
		s.rng = rand.New(rand.NewPCG(seed, seed))
		return nil
	}
}
