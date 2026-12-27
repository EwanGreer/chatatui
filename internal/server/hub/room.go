package hub

import (
	"sync"

	"github.com/google/uuid"
)

type Room struct {
	ID      uuid.UUID
	clients map[*Client]bool
	mu      sync.RWMutex
}

func NewRoom() *Room {
	return &Room{
		ID:      uuid.New(),
		clients: make(map[*Client]bool),
	}
}

func (r *Room) Add(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.clients[c] = true
}

func (r *Room) Remove(c *Client) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.clients, c)

	return len(r.clients)
}

// A plain loop, because a send only puts the message in the client's buffer and never waits.
func (r *Room) Broadcast(msg []byte, sender *Client) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for client := range r.clients {
		if client != sender {
			client.SendRaw(msg)
		}
	}
}
