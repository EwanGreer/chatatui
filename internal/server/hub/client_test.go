package hub

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/EwanGreer/chatatui/internal/limits"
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

func TestClient_RefusesBlankOrControlCharacterText(t *testing.T) {
	persisted := make(chan string, 10)
	persister := persistFunc(func(content []byte) error {
		persisted <- string(content)
		return nil
	})
	conns := joinRoom(t, persister, 2)
	sender, receiver := conns[0], conns[1]

	ctx := context.Background()
	for _, text := range []string{"", "   ", "\x1b[2J", "hi\nthere", "\u009b31m"} {
		require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte(text)))
		assert.Equal(t, MessageTypeError, readWire(t, sender).Type, "text %q", text)
	}

	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte("ok")))
	assert.Equal(t, "ok", readWire(t, receiver).Content)
	// Messages are handled in order, so "ok" arriving proves that no refused text was saved.
	require.Len(t, persisted, 1)
	assert.Equal(t, "ok", <-persisted)
}

func TestClient_MessageLengthCountsCharacters(t *testing.T) {
	sender := joinRoom(t, persistFunc(func([]byte) error { return nil }), 1)[0]

	ctx := context.Background()
	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte(strings.Repeat("é", limits.MaxMessageLength))))
	assert.Equal(t, MessageTypeChat, readWire(t, sender).Type)

	require.NoError(t, sender.Write(ctx, websocket.MessageText, []byte(strings.Repeat("é", limits.MaxMessageLength+1))))
	refused := readWire(t, sender)
	assert.Equal(t, MessageTypeError, refused.Type)
	assert.Equal(t, "message too long (max 300 characters)", refused.Content)
}
