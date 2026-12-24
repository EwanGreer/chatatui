package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/EwanGreer/chatatui/internal/repository"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// shortcut: the presence stream polls the hub, so a change shows up to a second late and each open members page loops over its members every second; publish changes from Hub.Join and Hub.Leave when rooms get large.
const presencePollInterval = time.Second

type RoomStore interface {
	Create(room *repository.Room) error
	List(limit, offset int) ([]repository.Room, error)
	Members(roomID uuid.UUID) ([]repository.User, error)
}

type RoomsHandler struct {
	rooms     RoomStore
	hub       *hub.Hub
	listLimit int
}

func NewRoomsHandler(rooms RoomStore, h *hub.Hub, listLimit int) *RoomsHandler {
	return &RoomsHandler{rooms: rooms, hub: h, listLimit: listLimit}
}

type roomResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Presence is a string, not a bool: the client reads a member as map[string]string, and away (docs/PRD.md R-42) will be a third value.
type memberResponse struct {
	profileResponse
	Presence string `json:"presence"`
}

type createRoomRequest struct {
	Name string `json:"name"`
}

func (h *RoomsHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createRoomRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body")
		return
	}

	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "NAME_REQUIRED", "room name is required")
		return
	}

	if utf8.RuneCountInString(req.Name) > limits.MaxRoomNameLength {
		writeError(w, http.StatusBadRequest, "NAME_TOO_LONG", fmt.Sprintf("room name must be %d characters or fewer", limits.MaxRoomNameLength))
		return
	}

	// Other users see room names in their room list, where a control character can start a command.
	if strings.ContainsFunc(req.Name, unicode.IsControl) {
		writeError(w, http.StatusBadRequest, "INVALID_CHARACTERS", "room name must not contain control characters")
		return
	}

	room := &repository.Room{
		Name: req.Name,
	}

	if err := h.rooms.Create(room); err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create room")
		return
	}

	resp := roomResponse{
		ID:   room.ID.String(),
		Name: room.Name,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *RoomsHandler) List(w http.ResponseWriter, r *http.Request) {
	rooms, err := h.rooms.List(h.listLimit, 0)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list rooms")
		return
	}

	resp := make([]roomResponse, len(rooms))
	for i, room := range rooms {
		name := room.Name
		if name == "" {
			name = room.ID.String()[:8]
		}
		resp[i] = roomResponse{
			ID:   room.ID.String(),
			Name: name,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// Writes the error response itself, so the list and the stream reject a bad room in the same way.
func (h *RoomsHandler) roomMembers(w http.ResponseWriter, r *http.Request) (users []repository.User, ok bool) {
	roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ROOM_ID", "invalid room id")
		return nil, false
	}

	users, err = h.rooms.Members(roomID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list members")
		return nil, false
	}
	return users, true
}

func (h *RoomsHandler) presenceOf(userID uuid.UUID) string {
	if h.hub.Online(userID) {
		return "online"
	}
	return "offline"
}

func (h *RoomsHandler) Members(w http.ResponseWriter, r *http.Request) {
	users, ok := h.roomMembers(w, r)
	if !ok {
		return
	}

	// The same fields as GET /users/me, so the client shows a member's profile as it shows its own.
	resp := make([]memberResponse, len(users))
	for i, u := range users {
		resp[i].profileResponse = profileResponse{Name: u.Name, CreatedAt: u.CreatedAt}
		if u.Profile != nil {
			resp[i].profileBody = toProfileBody(u.Profile)
		}
		resp[i].Presence = h.presenceOf(u.ID)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *RoomsHandler) Presence(w http.ResponseWriter, r *http.Request) {
	users, ok := h.roomMembers(w, r)
	if !ok {
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	rc := http.NewResponseController(w)

	ticker := time.NewTicker(presencePollInterval)
	defer ticker.Stop()
	// Empty at first, so the first event has every member and the client does not depend on when it loaded its list.
	sent := map[string]string{}
	for {
		changed := map[string]string{}
		for _, u := range users {
			if p := h.presenceOf(u.ID); sent[u.Name] != p {
				sent[u.Name], changed[u.Name] = p, p
			}
		}
		if len(changed) > 0 {
			event, _ := json.Marshal(changed)
			_, _ = fmt.Fprintf(w, "data: %s\n\n", event)
		}
		// Each pass, so the headers reach the client even when the room has no members.
		if err := rc.Flush(); err != nil {
			return
		}

		select {
		case <-r.Context().Done():
			return
		case <-h.hub.Done():
			return
		case <-ticker.C:
		}
	}
}
