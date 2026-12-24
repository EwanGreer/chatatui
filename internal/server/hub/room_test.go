package hub

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoom_BroadcastReachesEveryClientOnceExceptSender(t *testing.T) {
	msg := []byte("hi")
	// From 10 clients the room sends through its pool; the larger sizes split unevenly across its 10 workers.
	for _, n := range []int{1, 3, 10, 11, 25, 100} {
		for _, withSender := range []bool{true, false} {
			t.Run(fmt.Sprintf("clients=%d,sender=%t", n, withSender), func(t *testing.T) {
				room := NewRoom()
				clients := make([]*Client, n)
				for i := range clients {
					clients[i] = NewClient(nil, uuid.New(), room.ID, "u")
					room.Add(clients[i])
				}
				var sender *Client
				if withSender {
					sender = clients[0]
				}

				room.Broadcast(msg, sender)
				room.Shutdown() // waits for the pool's workers, so every send is done

				for _, c := range clients {
					if c == sender {
						assert.Empty(t, c.send)
						continue
					}
					require.Len(t, c.send, 1)
					assert.Equal(t, msg, <-c.send)
				}
			})
		}
	}
}

// A client that stops reading must not stall the room for everyone else.
func TestRoom_BroadcastDoesNotBlockOnFullClient(t *testing.T) {
	room := NewRoom()
	stuck := NewClient(nil, uuid.New(), room.ID, "stuck")
	other := NewClient(nil, uuid.New(), room.ID, "other")
	room.Add(stuck)
	room.Add(other)
	for range cap(stuck.send) {
		stuck.send <- []byte("old")
	}

	done := make(chan struct{})
	go func() {
		room.Broadcast([]byte("new"), nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Broadcast blocked on a client with a full send buffer")
	}

	require.Len(t, other.send, 1)
	assert.Equal(t, []byte("new"), <-other.send)
}

// A broadcast copies the client list before a client leaves, so it can still send to a removed client.
func TestRoom_SendAfterRemoveDoesNotPanic(t *testing.T) {
	room := NewRoom()
	c := NewClient(nil, uuid.New(), room.ID, "u")
	room.Add(c)
	room.Remove(c)

	assert.NotPanics(t, func() { c.SendRaw([]byte("late")) })
}
