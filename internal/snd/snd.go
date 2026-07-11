// Package snd is the sound-driver boundary between the game and the audio path.
//
// The game posts opaque command bytes (mirroring the arcade main CPU writing a
// byte to the sound-board latch, DESIGN.md §3/§7.5) through the Sink interface.
// Post must never block the game loop. During the game build thread the concrete
// Sink is Stub, a no-op recorder; the sound thread later swaps in the real
// dual-AY driver behind this identical interface, and no game code changes
// (DESIGN.md §8).
package snd

import "sync"

// Command is one opaque sound-board latch byte. Its meaning is defined entirely
// by the driver; the game only knows which trigger maps to which byte.
type Command byte

// Sink is the game-facing sound interface. Implementations MUST NOT block in
// Post: the 60 Hz game loop calls it inline and can never wait on audio.
type Sink interface {
	// Post enqueues a command byte for the driver. Non-blocking: on overflow the
	// implementation drops rather than waits (DESIGN.md §3).
	Post(cmd Command)
	// Close releases any resources. Safe to call once.
	Close() error
}

// Stub is the no-op Sink used throughout the game build thread. It records the
// most recent command bytes in a fixed ring buffer for the debug overlay and
// tracks a lifetime post count. It is safe for concurrent use.
type Stub struct {
	mu    sync.Mutex
	ring  []Command
	head  int    // index of the next write
	count int    // number of valid entries (<= len(ring))
	total uint64 // lifetime Post count (including dropped-from-view overwrites)
}

// NewStub builds a Stub whose ring retains the last size commands. size must be
// > 0; smaller values are clamped to 1.
func NewStub(size int) *Stub {
	if size < 1 {
		size = 1
	}
	return &Stub{ring: make([]Command, size)}
}

// Post records cmd in the ring, overwriting the oldest entry on overflow. Never
// blocks (DESIGN.md §3): the brief mutex only guards the ring, never the audio
// device.
func (s *Stub) Post(cmd Command) {
	s.mu.Lock()
	s.ring[s.head] = cmd
	s.head = (s.head + 1) % len(s.ring)
	if s.count < len(s.ring) {
		s.count++
	}
	s.total++
	s.mu.Unlock()
}

// Recent returns a snapshot of the retained commands, oldest first.
func (s *Stub) Recent() []Command {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Command, s.count)
	start := (s.head - s.count + len(s.ring)) % len(s.ring)
	for i := 0; i < s.count; i++ {
		out[i] = s.ring[(start+i)%len(s.ring)]
	}
	return out
}

// Total reports the lifetime number of posted commands.
func (s *Stub) Total() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

// Close is a no-op for the stub.
func (s *Stub) Close() error { return nil }

// Compile-time assertion that Stub satisfies the game-facing interface.
var _ Sink = (*Stub)(nil)
