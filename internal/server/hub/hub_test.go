package hub

import (
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Ten clients is the room's pool threshold, so joining that many also starts its broadcast pool.
func joinClients(h *Hub, roomID uuid.UUID, n int) (*Room, []*Client) {
	var room *Room
	clients := make([]*Client, n)
	for i := range clients {
		clients[i] = NewClient(nil, uuid.New(), roomID, "u")
		room = h.Join(roomID, clients[i])
	}
	return room, clients
}

func TestHub_LastLeaveRemovesRoomAndStopsPool(t *testing.T) {
	h := NewHub()
	roomID := uuid.New()

	room, clients := joinClients(h, roomID, 10)
	require.NotNil(t, room.broadcastPool)

	for _, c := range clients {
		h.Leave(room, c)
	}

	assert.Empty(t, h.Rooms)
	assert.Nil(t, room.broadcastPool)
	assert.NotSame(t, room, h.Join(roomID, NewClient(nil, uuid.New(), roomID, "u")))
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

func TestHub_LeaveAfterShutdownDoesNotPanic(t *testing.T) {
	h := NewHub()
	room, clients := joinClients(h, uuid.New(), 10)

	h.Shutdown()

	assert.NotPanics(t, func() {
		for _, c := range clients {
			h.Leave(room, c)
		}
	})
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
