package hub

import (
	"context"
	"errors"
	"testing"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClient_UnsavedMessageIsReportedNotBroadcast(t *testing.T) {
	persister := persistFunc(func(content []byte) error {
		if string(content) == "unsaved" {
			return errors.New("database down")
		}
		return nil
	})
	conns := joinRoom(t, persister, 2)
	sender, receiver := conns[0], conns[1]

	ctx := context.Background()
	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte("unsaved")))
	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte("saved")))

	// Messages are handled in order, so "saved" arriving first proves "unsaved" was never sent.
	assert.Equal(t, "saved", readWire(t, receiver).Content)
	assert.Equal(t, MessageTypeError, readWire(t, sender).Type)
}

func TestClient_SenderReceivesOwnMessage(t *testing.T) {
	sender := joinRoom(t, persistFunc(func([]byte) error { return nil }), 1)[0]

	require.NoError(t, sender.Write(context.Background(), websocket.MessageText, []byte("hello")))

	msg := readWire(t, sender)
	assert.Equal(t, MessageTypeChat, msg.Type)
	assert.Equal(t, "user", msg.Author)
	assert.Equal(t, "hello", msg.Content)
}
