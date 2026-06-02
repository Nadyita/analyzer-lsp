package debounce

import (
	"sync"
	"time"
)

// Debouncer manages per-key debounce timers.
type Debouncer struct {
	timers map[string]*time.Timer
	mu     sync.Mutex
}

// NewDebouncer creates a new Debouncer.
func NewDebouncer() *Debouncer {
	return &Debouncer{
		timers: make(map[string]*time.Timer),
	}
}

// Debounce schedules fn to be called after delay for the given key.
// If Debounce is called again for the same key before delay has elapsed,
// the previous timer is stopped and replaced with a new one.
func (d *Debouncer) Debounce(key string, delay time.Duration, fn func()) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if oldTimer, ok := d.timers[key]; ok {
		oldTimer.Stop()
	}

	d.timers[key] = time.AfterFunc(delay, func() {
		d.mu.Lock()
		delete(d.timers, key)
		d.mu.Unlock()
		fn()
	})
}

// Cancel stops any pending timer for the given key without executing it.
func (d *Debouncer) Cancel(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if oldTimer, ok := d.timers[key]; ok {
		oldTimer.Stop()
		delete(d.timers, key)
	}
}

// HasPending returns true if there is a pending timer for the given key.
func (d *Debouncer) HasPending(key string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.timers[key]
	return ok
}
