package hub

import (
	"log/slog"
	"sync"

	"github.com/google/uuid"
)

type Room struct {
	ID            uuid.UUID
	clients       map[*Client]bool
	mu            sync.RWMutex
	broadcastPool *BroadcastPool
	poolThreshold int
	workerCount   int
}

func NewRoom() *Room {
	return &Room{
		ID:            uuid.New(),
		clients:       make(map[*Client]bool),
		poolThreshold: 10,
		workerCount:   10,
	}
}

func (r *Room) Add(c *Client) {
	r.mu.Lock()
	r.clients[c] = true
	clientCount := len(r.clients)
	r.mu.Unlock()

	if clientCount >= r.poolThreshold && r.broadcastPool == nil {
		r.activatePool()
	}
}

func (r *Room) activatePool() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.broadcastPool != nil {
		return
	}

	r.broadcastPool = NewBroadcastPool(r.workerCount)
	r.broadcastPool.Start()
	slog.Info("activated broadcast pool", "room_id", r.ID, "workers", r.workerCount)
}

func (r *Room) Remove(c *Client) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	// c.send stays open: a broadcast that copied the client list before this can still send to c.
	delete(r.clients, c)

	return len(r.clients)
}

func (r *Room) Broadcast(msg []byte, sender *Client) {
	r.mu.RLock()
	pool := r.broadcastPool
	clientSnapshot := make([]*Client, 0, len(r.clients))
	for client := range r.clients {
		if client != sender {
			clientSnapshot = append(clientSnapshot, client)
		}
	}
	r.mu.RUnlock()

	if pool == nil {
		for _, client := range clientSnapshot {
			client.SendRaw(msg)
		}
		return
	}

	// Submit to worker pool (non-blocking)
	job := &broadcastJob{
		message: msg,
		clients: clientSnapshot,
	}
	pool.Submit(job)
}

// Shutdown gracefully shuts down the room and its worker pool
func (r *Room) Shutdown() {
	// Taking the pool out makes a second call a no-op: Hub.Shutdown and Hub.Leave can both reach
	// the same room, and closing the worker channels twice panics.
	r.mu.Lock()
	pool := r.broadcastPool
	r.broadcastPool = nil
	r.mu.Unlock()

	if pool != nil {
		pool.Shutdown()
	}
}
