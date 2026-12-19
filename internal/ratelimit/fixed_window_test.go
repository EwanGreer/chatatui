package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestFixedWindow(t *testing.T) {
	l := NewFixedWindow(3, time.Second)
	now := time.Now()

	for range 3 {
		assert.True(t, l.allow(now))
	}
	assert.False(t, l.allow(now), "call over the limit in the same window")
	assert.True(t, l.allow(now.Add(time.Second)), "first call in the next window")
}
