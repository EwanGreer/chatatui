package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/EwanGreer/chatatui/internal/config"
	"github.com/EwanGreer/chatatui/internal/limits"
	mwmocks "github.com/EwanGreer/chatatui/internal/middleware/_mocks"
	"github.com/EwanGreer/chatatui/internal/repository"
	mocks "github.com/EwanGreer/chatatui/internal/server/api/_mocks"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

var profileUser = &repository.User{
	BaseModel: repository.BaseModel{ID: uuid.New(), CreatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)},
	Name:      "ewan",
}

func serveProfile(t *testing.T, profiles ProfileStore, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(profileUser, nil)
	router := NewHandler(hub.NewHub(), users, nil, nil, profiles, nil, config.ServerConfig{}, nil).Routes()

	req := httptest.NewRequest(method, "/users/me", strings.NewReader(body))
	req.Header.Set("Authorization", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestProfile_Get(t *testing.T) {
	profiles := mocks.NewMockProfileStore(t)
	profiles.EXPECT().GetProfile(profileUser.ID).Return(&repository.UserProfile{UserID: profileUser.ID, DisplayName: "Ewan G", Timezone: "Europe/London"}, nil)

	w := serveProfile(t, profiles, http.MethodGet, "")

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"name":"ewan","created_at":"2026-01-02T00:00:00Z","display_name":"Ewan G","pronouns":"","color":"","status_text":"","bio":"","timezone":"Europe/London"}`, w.Body.String())
}

func TestProfile_Update(t *testing.T) {
	// At the limit in characters but over it in bytes, so the check must count characters.
	name := strings.Repeat("é", limits.MaxDisplayNameLength)
	profiles := mocks.NewMockProfileStore(t)
	profiles.EXPECT().SaveProfile(&repository.UserProfile{UserID: profileUser.ID, DisplayName: name, Color: "#ff8800", Timezone: "Europe/London"}).Return(nil)

	w := serveProfile(t, profiles, http.MethodPut, `{"display_name":"`+name+`","color":"#ff8800","timezone":"Europe/London"}`)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestProfile_UpdateRejectsInvalidFields(t *testing.T) {
	tests := []struct{ name, body, code string }{
		{"color", `{"color":"orange"}`, "INVALID_COLOR"},
		{"timezone", `{"timezone":"Mars/Olympus_Mons"}`, "INVALID_TIMEZONE"},
		{"too long", `{"display_name":"` + strings.Repeat("é", limits.MaxDisplayNameLength+1) + `"}`, "FIELD_TOO_LONG"},
		{"escape sequence", `{"bio":"\u001b[2J"}`, "INVALID_CHARACTERS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The store has no expectations, so a call to SaveProfile fails the test.
			w := serveProfile(t, mocks.NewMockProfileStore(t), http.MethodPut, tt.body)

			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Equal(t, tt.code, parseErrorResponse(t, w.Body.Bytes()).Code)
		})
	}
}
