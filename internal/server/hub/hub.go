package hub

import (
	"sync"

	"github.com/google/uuid"
)

type Hub struct {
	Rooms map[uuid.UUID]*Room // TODO: this should be redis
	mu    sync.RWMutex
}

func NewHub() *Hub {
	return &Hub{
		Rooms: make(map[uuid.UUID]*Room),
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

	return room
}

func (h *Hub) Leave(room *Room, c *Client) {
	h.mu.Lock()
	empty := room.Remove(c) == 0
	if empty {
		delete(h.Rooms, room.ID)
	}
	h.mu.Unlock()

	if empty {
		room.Shutdown()
	}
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

	for _, room := range h.Rooms {
		room.Shutdown()
	}
}
