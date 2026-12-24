package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/coder/websocket"
	"github.com/google/uuid"
)

// MessagePersister abstracts message persistence so the hub package
// does not depend on the repository layer.
type MessagePersister interface {
	PersistMessage(content []byte, senderID, roomID uuid.UUID) (id uuid.UUID, createdAt time.Time, err error)
}

type MessageLimiter interface {
	Allow() bool
}

type Client struct {
	conn        *websocket.Conn
	send        chan []byte
	UserID      uuid.UUID
	RoomID      uuid.UUID
	Username    string
	DisplayName string
	Color       string
}

func NewClient(conn *websocket.Conn, userID, roomID uuid.UUID, username string) *Client {
	return &Client{
		conn:     conn,
		send:     make(chan []byte, 256),
		UserID:   userID,
		RoomID:   roomID,
		Username: username,
	}
}

func (c *Client) Run(room *Room, persister MessagePersister, limiter MessageLimiter) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go c.writePump(ctx)
	c.readPump(ctx, room, persister, limiter) // blocking
}

func (c *Client) readPump(ctx context.Context, room *Room, persister MessagePersister, limiter MessageLimiter) {
	defer func() { _ = c.conn.CloseNow() }()

	for {
		_, data, err := c.conn.Read(ctx)
		if err != nil {
			return
		}

		if !limiter.Allow() {
			c.sendError("rate limit exceeded, message not sent")
			continue
		}

		if utf8.RuneCount(data) > limits.MaxMessageLength {
			c.sendError(fmt.Sprintf("message too long (max %d characters)", limits.MaxMessageLength))
			continue
		}

		var peek WireMessage
		if json.Unmarshal(data, &peek) == nil && peek.Type == MessageTypeTyping {
			typingWire := &WireMessage{
				Type:        MessageTypeTyping,
				Author:      c.Username,
				DisplayName: c.DisplayName,
				Timestamp:   time.Now(),
			}
			typingBytes, err := typingWire.Marshal()
			if err != nil {
				slog.Error("failed to marshal typing event", "error", err, "user_id", c.UserID)
				continue
			}
			room.Broadcast(typingBytes, c)
			continue
		}

		// Other users see this text in their terminals, where a control character can start a command.
		if len(bytes.TrimSpace(data)) == 0 || bytes.ContainsFunc(data, unicode.IsControl) {
			c.sendError("message is empty or has control characters")
			continue
		}

		// Persist first so no client gets an unsaved message; with one server, a crash here closes every connection and the reconnect replays history.
		msgID, createdAt, err := persister.PersistMessage(data, c.UserID, c.RoomID)
		if err != nil {
			slog.Error("failed to persist message", "error", err, "room_id", c.RoomID, "user_id", c.UserID)
			c.sendError("failed to save message, message not sent")
			continue
		}

		wire := &WireMessage{
			Type:        MessageTypeChat,
			ID:          msgID.String(),
			Author:      c.Username,
			DisplayName: c.DisplayName,
			Color:       c.Color,
			Content:     string(data),
			Timestamp:   createdAt,
		}

		wireBytes, err := wire.Marshal()
		if err != nil {
			slog.Error("failed to marshal message", "error", err, "room_id", c.RoomID, "user_id", c.UserID)
			continue
		}

		// The sender gets its own message too: the client shows a message only from the server, so it looks the same live as in history.
		room.Broadcast(wireBytes, nil)
	}
}

func (c *Client) writePump(ctx context.Context) {
	for {
		select {
		case msg := <-c.send:
			if err := c.conn.Write(ctx, websocket.MessageText, msg); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (c *Client) Send(msg []byte) {
	select {
	case c.send <- msg:
		slog.Debug("message sent to client", "user_id", c.UserID, "room_id", c.RoomID)
	default:
	}
}

func (c *Client) SendRaw(msg []byte) {
	select {
	case c.send <- msg:
	default:
		slog.Warn("client send buffer full, dropping message", "user_id", c.UserID, "room_id", c.RoomID)
	}
}

func (c *Client) sendError(content string) {
	wire := &WireMessage{Type: MessageTypeError, Content: content, Timestamp: time.Now()}
	if b, err := wire.Marshal(); err == nil {
		c.Send(b)
	}
}
