package debounce

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestDebounce_TriggersOnce(t *testing.T) {
	d := NewDebouncer()

	var counter int32
	fn := func() {
		atomic.AddInt32(&counter, 1)
	}

	// Fire three times within the debounce window.
	d.Debounce("test", 100*time.Millisecond, fn)
	d.Debounce("test", 100*time.Millisecond, fn)
	d.Debounce("test", 100*time.Millisecond, fn)

	// Wait for the debounce window to pass.
	time.Sleep(200 * time.Millisecond)

	if got := atomic.LoadInt32(&counter); got != 1 {
		t.Errorf("counter = %d, want 1", got)
	}
}

func TestDebounce_MultipleKeys(t *testing.T) {
	d := NewDebouncer()

	var counterA, counterB int32
	fnA := func() { atomic.AddInt32(&counterA, 1) }
	fnB := func() { atomic.AddInt32(&counterB, 1) }

	d.Debounce("a", 50*time.Millisecond, fnA)
	d.Debounce("b", 50*time.Millisecond, fnB)

	time.Sleep(100 * time.Millisecond)

	if got := atomic.LoadInt32(&counterA); got != 1 {
		t.Errorf("counterA = %d, want 1", got)
	}
	if got := atomic.LoadInt32(&counterB); got != 1 {
		t.Errorf("counterB = %d, want 1", got)
	}
}

func TestDebounce_Cancel(t *testing.T) {
	d := NewDebouncer()

	var counter int32
	fn := func() {
		atomic.AddInt32(&counter, 1)
	}

	d.Debounce("test", 100*time.Millisecond, fn)
	d.Cancel("test")

	time.Sleep(200 * time.Millisecond)

	if got := atomic.LoadInt32(&counter); got != 0 {
		t.Errorf("counter = %d, want 0", got)
	}
}

func TestDebounce_ResetExtendsDelay(t *testing.T) {
	d := NewDebouncer()

	var counter int32
	fn := func() {
		atomic.AddInt32(&counter, 1)
	}

	d.Debounce("test", 100*time.Millisecond, fn)
	time.Sleep(50 * time.Millisecond)
	d.Debounce("test", 100*time.Millisecond, fn) // reset
	time.Sleep(50 * time.Millisecond)

	// Should not have fired yet because the debounce was reset.
	if got := atomic.LoadInt32(&counter); got != 0 {
		t.Errorf("counter = %d, want 0 (should not have fired yet)", got)
	}

	time.Sleep(100 * time.Millisecond)
	if got := atomic.LoadInt32(&counter); got != 1 {
		t.Errorf("counter = %d, want 1", got)
	}
}

func TestDebounce_HasPending(t *testing.T) {
	d := NewDebouncer()

	if d.HasPending("test") {
		t.Error("HasPending expected false before debounce")
	}

	d.Debounce("test", 100*time.Millisecond, func() {})
	if !d.HasPending("test") {
		t.Error("HasPending expected true after debounce")
	}

	time.Sleep(150 * time.Millisecond)
	if d.HasPending("test") {
		t.Error("HasPending expected false after debounce fires")
	}
}
