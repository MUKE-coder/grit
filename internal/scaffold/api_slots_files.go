package scaffold

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteSlotsPackage writes internal/slots under apiRoot.
//
// overwrite=false leaves an existing copy alone, for the generator on an older
// project; grit upgrade passes true. It must run before anything that imports
// it, which is internal/imports, internal/media and the mail and upload
// handlers.
func WriteSlotsPackage(apiRoot, module string, overwrite bool) error {
	files := map[string]string{
		filepath.Join(apiRoot, "internal", "slots", "slots.go"):      apiSlotsGo(),
		filepath.Join(apiRoot, "internal", "slots", "slots_test.go"): apiSlotsTestGo(),
	}
	for path, content := range files {
		if !overwrite {
			if _, err := os.Stat(path); err == nil {
				continue
			}
		}
		if err := writeFile(path, strings.ReplaceAll(content, "{{MODULE}}", module)); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
	}
	return nil
}

// APISlotsGo is exported so a repair can bring an older project's copy up to
// date without writing the test beside it.
func APISlotsGo() string { return apiSlotsGo() }

func apiSlotsGo() string {
	return `// Package slots caps how many goroutines may do one kind of work at once.
//
// Five places in this project used to write that cap by hand, as a buffered
// channel sent to on the way in and received from on the way out. One of them
// did the receive after the call instead of in a defer, so a panic in the work
// kept the slot. Lose as many as the cap and every later caller waits forever
// on a channel nobody will drain again: no error, no log line, and the rest of
// the API still serving traffic normally.
//
// So every form here hands the release back as a closure. The shape that
// forgets to give the slot up is not available to write, and releasing twice
// frees one slot rather than two.
package slots

import (
	"context"
	"sync"
)

// Slots is a fixed number of permits. The zero value is unusable: call New.
type Slots struct {
	// Holds one token per slot currently taken, so len is the number in use
	// and cap is the limit.
	taken chan struct{}
}

// New returns n slots.
//
// n below 1 becomes 1. A cap of zero blocks the first caller forever, which is
// never what a caller meant by it, and runtime.NumCPU has been seen to answer
// 0 inside a misconfigured container.
func New(n int) *Slots {
	if n < 1 {
		n = 1
	}
	return &Slots{taken: make(chan struct{}, n)}
}

// Hold waits for a slot and returns the function that gives it back:
//
//	release := s.Hold()
//	defer release()
//
// It cannot be interrupted, so prefer Acquire wherever a context is in hand.
func (s *Slots) Hold() (release func()) {
	s.taken <- struct{}{}
	return s.releaser()
}

// TryHold takes a slot only if one is free this instant.
//
// ok is false when none is, and release is then a no-op, so it is safe to
// defer without checking. Use it where there is a better answer than waiting,
// such as running the work inline.
func (s *Slots) TryHold() (release func(), ok bool) {
	select {
	case s.taken <- struct{}{}:
		return s.releaser(), true
	default:
		return noop, false
	}
}

// Acquire waits for a slot, or until ctx is done.
//
// On an error it holds no slot and release is a no-op. Work whose caller has
// already gone should not be queued in front of work whose caller is waiting.
func (s *Slots) Acquire(ctx context.Context) (release func(), err error) {
	// Tested before the slot, deliberately. A select over a ready channel and
	// a cancelled context picks between them at random, so the same abandoned
	// request would take a free slot on some runs and not others: correct on
	// average and impossible to read in a log.
	if err := ctx.Err(); err != nil {
		return noop, err
	}
	select {
	case s.taken <- struct{}{}:
		return s.releaser(), nil
	case <-ctx.Done():
		return noop, ctx.Err()
	}
}

// Free is how many slots are free. For tests and diagnostics: by the time a
// caller reads it, another goroutine may already have taken one.
func (s *Slots) Free() int { return cap(s.taken) - len(s.taken) }

// Cap is how many slots there are.
func (s *Slots) Cap() int { return cap(s.taken) }

// releaser returns a release that gives back exactly one slot however many
// times it is called. Two releases for one hold would let out a caller holding
// nothing, which is the same bug as never releasing, found further away.
func (s *Slots) releaser() func() {
	var once sync.Once
	return func() { once.Do(func() { <-s.taken }) }
}

func noop() {}
`
}

func apiSlotsTestGo() string {
	return `package slots

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNoMoreThanTheCapRunAtOnce(t *testing.T) {
	const limit = 3
	s := New(limit)

	var running, peak atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < limit+5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release := s.Hold()
			defer release()

			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
			running.Add(-1)
		}()
	}
	wg.Wait()

	if int(peak.Load()) > limit {
		t.Errorf("%d ran at once, over the cap of %d", peak.Load(), limit)
	}
	if s.Free() != limit {
		t.Errorf("%d of %d slots free at the end; every hold was released", s.Free(), limit)
	}
}

// The defect this package exists for. A slot used to be given back by a bare
// receive after the call rather than by a defer, so a panic kept it.
func TestAPanicGivesTheSlotBack(t *testing.T) {
	s := New(1)

	func() {
		defer func() { _ = recover() }()
		release := s.Hold()
		defer release()
		panic("the work blew up")
	}()

	if s.Free() != 1 {
		t.Fatal("the slot is still taken after a panic; the next caller would wait forever")
	}

	// Free() counts, this proves it can actually be taken again.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	release, err := s.Acquire(ctx)
	if err != nil {
		t.Fatalf("the only slot could not be taken again: %v", err)
	}
	release()
}

func TestACancelledCallerGetsNoSlot(t *testing.T) {
	s := New(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	release, err := s.Acquire(ctx)
	if err == nil {
		t.Fatal("a cancelled caller was given a slot")
	}
	// Must be a no-op: releasing here would free a slot nobody held.
	release()
	if s.Free() != 1 {
		t.Fatalf("%d of 1 slots free; the refused caller released one it never held", s.Free())
	}
}

func TestWaitingStopsWhenTheCallerGivesUp(t *testing.T) {
	s := New(1)
	held := s.Hold()
	defer held()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	start := time.Now()
	if _, err := s.Acquire(ctx); err == nil {
		t.Fatal("a second caller was given the one slot while it was held")
	}
	if waited := time.Since(start); waited > 2*time.Second {
		t.Errorf("waited %s, so the context being done did not end the wait", waited)
	}
}

func TestReleasingTwiceFreesOneSlot(t *testing.T) {
	s := New(2)
	release := s.Hold()
	release()
	release()
	if s.Free() != 2 {
		t.Fatalf("%d of 2 slots free after a double release", s.Free())
	}
}

func TestTryHoldRefusesWhenFull(t *testing.T) {
	s := New(1)

	first, ok := s.TryHold()
	if !ok {
		t.Fatal("the first caller could not take a free slot")
	}
	second, ok := s.TryHold()
	if ok {
		t.Fatal("two callers hold the one slot")
	}
	// The refused caller's release must do nothing.
	second()
	if s.Free() != 0 {
		t.Fatalf("%d slots free while one is held", s.Free())
	}

	first()
	if s.Free() != 1 {
		t.Fatal("the held slot was not given back")
	}
}

func TestACapBelowOneStillRuns(t *testing.T) {
	s := New(0)
	if s.Cap() != 1 {
		t.Fatalf("a cap of 0 became %d, not 1", s.Cap())
	}
	// Would block forever if the floor were not applied.
	release := s.Hold()
	release()
}
`
}
