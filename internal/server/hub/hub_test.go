package hub

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHub_LastLeaveRemovesRoom(t *testing.T) {
	h := NewHub()
	roomID := uuid.New()
	first, last := NewClient(nil, uuid.New(), roomID, "u"), NewClient(nil, uuid.New(), roomID, "u")
	room := h.Join(roomID, first)
	h.Join(roomID, last)

	h.Leave(room, first)
	assert.Same(t, room, h.Rooms[roomID])

	h.Leave(room, last)
	assert.Empty(t, h.Rooms)
}

func TestHub_ConcurrentJoinLeaveNeverStrandsClient(t *testing.T) {
	h := NewHub()
	roomID := uuid.New()

	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 100 {
				c := NewClient(nil, uuid.New(), roomID, "u")
				room := h.Join(roomID, c)

				h.mu.RLock()
				mapped := h.Rooms[roomID]
				h.mu.RUnlock()
				assert.Same(t, room, mapped)

				h.Leave(room, c)
			}
		})
	}
	wg.Wait()

	assert.Empty(t, h.Rooms)
}

func TestHub_OnlineUntilLastConnectionLeaves(t *testing.T) {
	h := NewHub()
	userID := uuid.New()
	first := NewClient(nil, userID, uuid.New(), "u")
	second := NewClient(nil, userID, uuid.New(), "u")
	firstRoom := h.Join(first.RoomID, first)
	secondRoom := h.Join(second.RoomID, second)
	require.True(t, h.Online(userID))

	h.Leave(firstRoom, first)
	assert.True(t, h.Online(userID), "the second connection is still open")

	h.Leave(secondRoom, second)
	assert.False(t, h.Online(userID))
	assert.Empty(t, h.online, "a user who left must not keep an entry")
}
