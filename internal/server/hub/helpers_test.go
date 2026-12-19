package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type persistFunc func(content []byte) error

func (f persistFunc) PersistMessage(content []byte, _, _ uuid.UUID) (uuid.UUID, time.Time, error) {
	if err := f(content); err != nil {
		return uuid.Nil, time.Time{}, err
	}
	return uuid.New(), time.Now(), nil
}

type allowAll struct{}

func (allowAll) Allow() bool { return true }

// joinRoom serves one room over WebSocket and returns n connections that are
// all registered in the room, so a broadcast reaches every one of them.
func joinRoom(t *testing.T, persister MessagePersister, n int) []*websocket.Conn {
	t.Helper()
	room := NewRoom()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		c := NewClient(conn, uuid.New(), room.ID, "user")
		room.Add(c)
		defer room.Remove(c)
		c.Run(room, persister, allowAll{})
	}))
	t.Cleanup(srv.Close)

	conns := make([]*websocket.Conn, n)
	for i := range conns {
		conn, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.CloseNow() })
		conns[i] = conn
	}
	require.Eventually(t, func() bool {
		room.mu.RLock()
		defer room.mu.RUnlock()
		return len(room.clients) == n
	}, time.Second, 5*time.Millisecond)
	return conns
}

func readWire(t *testing.T, conn *websocket.Conn) WireMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	var msg WireMessage
	require.NoError(t, json.Unmarshal(data, &msg))
	return msg
}
