package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EwanGreer/chatatui/internal/config"
	mwmocks "github.com/EwanGreer/chatatui/internal/middleware/_mocks"
	"github.com/EwanGreer/chatatui/internal/repository"
	mocks "github.com/EwanGreer/chatatui/internal/server/api/_mocks"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestRoutes_WithoutRateLimiter(t *testing.T) {
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(&repository.User{Name: "ewan"}, nil)
	rooms := mocks.NewMockRoomStore(t)
	rooms.EXPECT().List(mock.Anything, 0).Return(nil, nil)

	// serve passes a nil rate limiter when Redis is unreachable at startup.
	router := NewHandler(hub.NewHub(), users, nil, rooms, nil, nil, config.ServerConfig{}, nil).Routes()

	req := httptest.NewRequest(http.MethodGet, "/rooms", nil)
	req.Header.Set("Authorization", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestRoutes_ErrorsAreJSON(t *testing.T) {
	router := NewHandler(hub.NewHub(), nil, nil, nil, nil, nil, config.ServerConfig{}, nil).Routes()

	tests := []struct {
		method, path, body string
		status             int
		code               string
	}{
		{http.MethodPost, "/register", `{}`, http.StatusBadRequest, "NAME_REQUIRED"},
		{http.MethodPost, "/register", `{"name":"` + strings.Repeat("a", 16<<10) + `"}`, http.StatusBadRequest, "INVALID_BODY"},
		{http.MethodGet, "/nope", "", http.StatusNotFound, "NOT_FOUND"},
		{http.MethodDelete, "/rooms", "", http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))

			assert.Equal(t, tt.status, w.Code)
			assert.Equal(t, "application/json", w.Header().Get("Content-Type"))
			assert.Equal(t, tt.code, parseErrorResponse(t, w.Body.Bytes()).Code)
		})
	}
}
