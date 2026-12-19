package ratelimit

import "time"

// FixedWindow is not safe for concurrent use; give each goroutine its own.
type FixedWindow struct {
	limit       int
	window      time.Duration
	windowStart time.Time
	count       int
}

func NewFixedWindow(limit int, window time.Duration) *FixedWindow {
	return &FixedWindow{limit: limit, window: window}
}

func (f *FixedWindow) Allow() bool {
	return f.allow(time.Now())
}

func (f *FixedWindow) allow(now time.Time) bool {
	if now.Sub(f.windowStart) >= f.window {
		f.windowStart, f.count = now, 0
	}
	f.count++
	return f.count <= f.limit
}
