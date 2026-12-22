package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"

	"github.com/EwanGreer/chatatui/internal/service"
)

// docs/PRD.md R-09: names are handles, so no spaces.
var validName = regexp.MustCompile(`^[A-Za-z0-9_-]{3,24}$`)

type UserService interface {
	Register(name string) (apiKey string, err error)
}

type RegisterHandler struct {
	users UserService
}

func NewRegisterHandler(users UserService) *RegisterHandler {
	return &RegisterHandler{users: users}
}

type registerRequest struct {
	Name string `json:"name"`
}

type registerResponse struct {
	APIKey string `json:"api_key"`
}

func (h *RegisterHandler) Handle(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "invalid request body")
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "NAME_REQUIRED", "name is required")
		return
	}

	if !validName.MatchString(req.Name) {
		writeError(w, http.StatusBadRequest, "INVALID_NAME", "name must be 3-24 letters, digits, hyphens or underscores")
		return
	}

	apiKey, err := h.users.Register(req.Name)
	if errors.Is(err, service.ErrNameTaken) {
		writeError(w, http.StatusConflict, "NAME_TAKEN", fmt.Sprintf("name %q is already taken", req.Name))
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create user")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(registerResponse{APIKey: apiKey})
}
