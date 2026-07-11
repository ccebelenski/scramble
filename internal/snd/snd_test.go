package snd

import (
	"sync"
	"testing"
	"time"
)

func TestStubRecordsInOrder(t *testing.T) {
	s := NewStub(8)
	for i := 0; i < 5; i++ {
		s.Post(Command(i))
	}
	got := s.Recent()
	if len(got) != 5 {
		t.Fatalf("Recent len = %d, want 5", len(got))
	}
	for i, c := range got {
		if byte(c) != byte(i) {
			t.Errorf("Recent[%d] = %d, want %d", i, c, i)
		}
	}
	if s.Total() != 5 {
		t.Errorf("Total = %d, want 5", s.Total())
	}
}

func TestStubRingOverflowDropsOldest(t *testing.T) {
	s := NewStub(4)
	for i := 0; i < 10; i++ {
		s.Post(Command(i))
	}
	got := s.Recent()
	if len(got) != 4 {
		t.Fatalf("Recent len = %d, want 4 (ring cap)", len(got))
	}
	// Should hold the last four commands, oldest first: 6,7,8,9.
	want := []byte{6, 7, 8, 9}
	for i, c := range got {
		if byte(c) != want[i] {
			t.Errorf("Recent[%d] = %d, want %d", i, c, want[i])
		}
	}
	if s.Total() != 10 {
		t.Errorf("Total = %d, want 10 (lifetime count)", s.Total())
	}
}

func TestStubClampsSize(t *testing.T) {
	s := NewStub(0)
	s.Post(Command(0xAB))
	if got := s.Recent(); len(got) != 1 || byte(got[0]) != 0xAB {
		t.Fatalf("clamped ring = %v, want [0xAB]", got)
	}
}

// TestStubPostNonBlocking asserts Post never blocks even under heavy overflow
// (DESIGN.md §3): the game loop must not wait on the sink.
func TestStubPostNonBlocking(t *testing.T) {
	s := NewStub(4)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 100000; i++ {
			s.Post(Command(i))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Post blocked / too slow under overflow")
	}
}

// TestStubConcurrent runs the race detector over concurrent Post/Recent.
func TestStubConcurrent(t *testing.T) {
	s := NewStub(16)
	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				s.Post(Command(base + i))
				_ = s.Recent()
			}
		}(w)
	}
	wg.Wait()
	if s.Total() != 4000 {
		t.Errorf("Total = %d, want 4000", s.Total())
	}
}

func TestStubSatisfiesSink(t *testing.T) {
	var _ Sink = NewStub(4) // compile-time; also exercised via var _ in snd.go
}
