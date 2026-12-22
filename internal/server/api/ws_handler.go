package api

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/EwanGreer/chatatui/internal/middleware"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type WSHandler struct {
	hub                 *hub.Hub
	svc                 ChatService
	profiles            ProfileStore
	messageHistoryLimit int
	newLimiter          func() hub.MessageLimiter
}

func NewWSHandler(h *hub.Hub, svc ChatService, profiles ProfileStore, messageHistoryLimit int, newLimiter func() hub.MessageLimiter) *WSHandler {
	go func() {
		for {
			time.Sleep(time.Second * 5)
			slog.Debug("hub status", "room_count", len(h.Rooms))
		}
	}()

	return &WSHandler{
		hub:                 h,
		svc:                 svc,
		profiles:            profiles,
		messageHistoryLimit: messageHistoryLimit,
		newLimiter:          newLimiter,
	}
}

func (h *WSHandler) Handle(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "roomID")
	if roomID == "" {
		writeError(w, http.StatusBadRequest, "ROOM_REQUIRED", "room required")
		return
	}

	roomUUID, err := uuid.Parse(roomID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ROOM_ID", "invalid room id")
		return
	}

	roomInfo, err := h.svc.GetRoom(roomUUID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "ROOM_NOT_FOUND", "room not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to get room")
		return
	}

	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{})
	if err != nil {
		slog.Error("failed to accept websocket", "error", err)
		return
	}
	defer func() { _ = conn.CloseNow() }()

	user := middleware.UserFromContext(r.Context())
	if err := h.svc.AddRoomMember(roomInfo.ID, user.ID); err != nil {
		slog.Error("failed to add room member", "error", err, "room_id", roomInfo.ID, "user_id", user.ID)
	}

	client := hub.NewClient(conn, user.ID, roomUUID, user.Name)
	// shortcut: read once per connection, so a saved profile reaches the user's other open connections only when they rejoin; look it up per message if that matters.
	if p, err := h.profiles.GetProfile(user.ID); err != nil {
		slog.Error("failed to load profile", "error", err, "user_id", user.ID)
	} else {
		client.DisplayName, client.Color = p.DisplayName, p.Color
	}
	room := h.hub.Join(roomUUID, client)
	defer h.hub.Leave(room, client)

	h.sendHistory(client, roomInfo.ID)

	// shortcut: one limiter per connection, so a user with several connections gets several budgets; use a per-user limiter if that is abused.
	client.Run(room, h.svc, h.newLimiter())
}

func (h *WSHandler) sendHistory(client *hub.Client, roomID uuid.UUID) {
	messages, err := h.svc.GetMessageHistory(roomID, h.messageHistoryLimit, 0)
	if err != nil {
		slog.Error("failed to get message history", "error", err, "room_id", roomID)
		return
	}

	// Send messages in chronological order (oldest first)
	for i := len(messages) - 1; i >= 0; i-- {
		wire := &hub.WireMessage{
			Type:        hub.MessageTypeChat,
			ID:          messages[i].ID.String(),
			Author:      messages[i].Author,
			DisplayName: messages[i].DisplayName,
			Color:       messages[i].Color,
			Content:     messages[i].Content,
			Timestamp:   messages[i].CreatedAt,
		}
		wireBytes, err := wire.Marshal()
		if err != nil {
			slog.Error("failed to marshal history message", "error", err, "room_id", roomID)
			continue
		}
		client.SendRaw(wireBytes)
	}
}
