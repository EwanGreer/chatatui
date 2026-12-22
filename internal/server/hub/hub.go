package hub

import (
	"sync"

	"github.com/google/uuid"
)

type Hub struct {
	Rooms map[uuid.UUID]*Room // TODO: this should be redis
	// A count, not a set: a user can have several connections open, such as two terminals or a room switch whose old connection is still closing.
	// shortcut: in memory like Rooms, so each server instance sees only its own connections; move it to Redis with Rooms when serve runs on more than one instance.
	online map[uuid.UUID]int
	done   chan struct{}
	mu     sync.RWMutex
}

func NewHub() *Hub {
	return &Hub{
		Rooms:  make(map[uuid.UUID]*Room),
		online: make(map[uuid.UUID]int),
		done:   make(chan struct{}),
	}
}

// Join and Leave change room membership and the room map under one hub lock,
// so a new client cannot join a room that the last leaver is unmapping.
func (h *Hub) Join(roomID uuid.UUID, c *Client) *Room {
	h.mu.Lock()
	defer h.mu.Unlock()

	room, ok := h.Rooms[roomID]
	if !ok {
		room = NewRoom()
		room.ID = roomID
		h.Rooms[roomID] = room
	}

	room.Add(c)
	h.online[c.UserID]++

	return room
}

func (h *Hub) Leave(room *Room, c *Client) {
	h.mu.Lock()
	empty := room.Remove(c) == 0
	if empty {
		delete(h.Rooms, room.ID)
	}
	h.online[c.UserID]--
	if h.online[c.UserID] == 0 {
		delete(h.online, c.UserID)
	}
	h.mu.Unlock()

	if empty {
		room.Shutdown()
	}
}

// Any room counts, because presence belongs to the user and not to one room (docs/PRD.md R-40).
func (h *Hub) Online(userID uuid.UUID) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()

	return h.online[userID] > 0
}

// http.Server.Shutdown waits for open responses, so a handler that streams must end when the hub shuts down.
func (h *Hub) Done() <-chan struct{} {
	return h.done
}

func (h *Hub) Broadcast(msg []byte, sender *Client) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for _, room := range h.Rooms {
		room.Broadcast(msg, sender)
	}
}

// Shutdown gracefully shuts down all rooms and their worker pools
func (h *Hub) Shutdown() {
	h.mu.Lock()
	defer h.mu.Unlock()

	close(h.done)
	for _, room := range h.Rooms {
		room.Shutdown()
	}
}
