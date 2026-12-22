package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/EwanGreer/chatatui/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type RoomStore interface {
	Create(room *repository.Room) error
	List(limit, offset int) ([]repository.Room, error)
	Members(roomID uuid.UUID) ([]repository.User, error)
}

type RoomsHandler struct {
	rooms     RoomStore
	listLimit int
}

func NewRoomsHandler(rooms RoomStore, listLimit int) *RoomsHandler {
	return &RoomsHandler{rooms: rooms, listLimit: listLimit}
}

type roomResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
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

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "NAME_REQUIRED", "room name is required")
		return
	}

	if len(req.Name) > limits.MaxRoomNameLength {
		writeError(w, http.StatusBadRequest, "NAME_TOO_LONG", fmt.Sprintf("room name must be %d characters or fewer", limits.MaxRoomNameLength))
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

func (h *RoomsHandler) Members(w http.ResponseWriter, r *http.Request) {
	roomID, err := uuid.Parse(chi.URLParam(r, "roomID"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_ROOM_ID", "invalid room id")
		return
	}

	users, err := h.rooms.Members(roomID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to list members")
		return
	}

	// The same fields as GET /users/me, so the client shows a member's profile as it shows its own.
	resp := make([]profileResponse, len(users))
	for i, u := range users {
		resp[i] = profileResponse{Name: u.Name, CreatedAt: u.CreatedAt}
		if u.Profile != nil {
			resp[i].profileBody = toProfileBody(u.Profile)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
