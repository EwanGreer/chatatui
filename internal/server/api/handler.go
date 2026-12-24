package api

import (
	"net/http"
	"time"

	"github.com/EwanGreer/chatatui/internal/config"
	"github.com/EwanGreer/chatatui/internal/middleware"
	"github.com/EwanGreer/chatatui/internal/ratelimit"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/EwanGreer/chatatui/internal/service"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
)

type ChatService interface {
	GetRoom(id uuid.UUID) (*service.RoomInfo, error)
	AddRoomMember(roomID, userID uuid.UUID) error
	GetMessageHistory(roomID uuid.UUID, limit, offset int) ([]service.MessageInfo, error)
	PersistMessage(content []byte, senderID, roomID uuid.UUID) (uuid.UUID, time.Time, error)
}

type Handler struct {
	Router          chi.Router
	Hub             *hub.Hub
	ChatService     ChatService
	Config          config.ServerConfig
	RateLimiter     *middleware.RateLimiter
	userLookup      middleware.UserLookup
	wsHandler       *WSHandler
	registerHandler *RegisterHandler
	roomsHandler    *RoomsHandler
	profileHandler  *ProfileHandler
}

func NewHandler(h *hub.Hub, users middleware.UserLookup, userService UserService, roomStore RoomStore, profileStore ProfileStore, svc ChatService, cfg config.ServerConfig, rl *middleware.RateLimiter) *Handler {
	r := chi.NewRouter()
	r.Use(chimw.Logger)
	r.Use(chimw.Recoverer)
	r.Use(chimw.Heartbeat("/up"))
	// /register needs no API key, so without a limit anyone can make the JSON decoder hold a body of any size in memory.
	r.Use(chimw.RequestSize(16 << 10))

	newLimiter := func() hub.MessageLimiter {
		return ratelimit.NewFixedWindow(cfg.MessageRateLimit, time.Duration(cfg.MessageRateWindowSecs)*time.Second)
	}

	return &Handler{
		Router:          r,
		Hub:             h,
		ChatService:     svc,
		Config:          cfg,
		RateLimiter:     rl,
		userLookup:      users,
		wsHandler:       NewWSHandler(h, svc, profileStore, cfg.MessageHistoryLimit, newLimiter),
		registerHandler: NewRegisterHandler(userService),
		roomsHandler:    NewRoomsHandler(roomStore, h, cfg.RoomListLimit),
		profileHandler:  NewProfileHandler(profileStore),
	}
}

func (h *Handler) Routes() chi.Router {
	h.Router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "not found")
	})
	h.Router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "method not allowed")
	})

	h.Router.Post("/register", h.registerHandler.Handle)

	h.Router.Group(func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(h.userLookup))
		// nil when Redis was unreachable at startup: serve runs without rate limits.
		if h.RateLimiter != nil {
			r.Use(h.RateLimiter.Middleware)
		}

		r.Get("/rooms", h.roomsHandler.List)
		r.Post("/rooms", h.roomsHandler.Create)
		r.Get("/rooms/{roomID}/members", h.roomsHandler.Members)
		r.Get("/rooms/{roomID}/presence", h.roomsHandler.Presence)
		r.Get("/ws/{roomID}", h.wsHandler.Handle)
		r.Get("/users/me", h.profileHandler.Get)
		r.Put("/users/me", h.profileHandler.Update)
	})

	return h.Router
}
