package hub

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func roomWithClients(n int) (*Room, []*Client) {
	room := NewRoom()
	clients := make([]*Client, n)
	for i := range clients {
		clients[i] = NewClient(nil, uuid.New(), room.ID, "u")
		room.Add(clients[i])
	}
	return room, clients
}

func TestRoom_BroadcastReachesEveryClientOnceExceptSender(t *testing.T) {
	msg := []byte("hi")
	for _, withSender := range []bool{true, false} {
		t.Run(fmt.Sprintf("sender=%t", withSender), func(t *testing.T) {
			room, clients := roomWithClients(3)
			var sender *Client
			if withSender {
				sender = clients[0]
			}

			room.Broadcast(msg, sender)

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

func TestRoom_BroadcastDeliversABurstInOrder(t *testing.T) {
	room, clients := roomWithClients(20)
	want := make([]string, cap(clients[0].send))
	for i := range want {
		want[i] = strconv.Itoa(i)
		room.Broadcast([]byte(want[i]), nil)
	}

	for _, c := range clients {
		require.Len(t, c.send, len(want), "a client with room in its buffer must not lose a message")
		got := make([]string, len(want))
		for i := range got {
			got[i] = string(<-c.send)
		}
		assert.Equal(t, want, got)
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
