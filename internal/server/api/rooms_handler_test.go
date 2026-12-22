package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/EwanGreer/chatatui/internal/config"
	mwmocks "github.com/EwanGreer/chatatui/internal/middleware/_mocks"
	"github.com/EwanGreer/chatatui/internal/repository"
	mocks "github.com/EwanGreer/chatatui/internal/server/api/_mocks"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func serveMembers(t *testing.T, rooms RoomStore, roomID string) *httptest.ResponseRecorder {
	t.Helper()
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(profileUser, nil)
	router := NewHandler(hub.NewHub(), users, nil, rooms, nil, nil, config.ServerConfig{}, nil).Routes()

	req := httptest.NewRequest(http.MethodGet, "/rooms/"+roomID+"/members", nil)
	req.Header.Set("Authorization", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestRooms_Members(t *testing.T) {
	roomID := uuid.New()
	joined := repository.BaseModel{CreatedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)}
	rooms := mocks.NewMockRoomStore(t)
	rooms.EXPECT().Members(roomID).Return([]repository.User{
		{BaseModel: joined, Name: "alice", APIKey: "hash", Profile: &repository.UserProfile{DisplayName: "Alice", Bio: "Writes Go"}},
		{BaseModel: joined, Name: "bob"},
	}, nil)

	w := serveMembers(t, rooms, roomID.String())

	assert.Equal(t, http.StatusOK, w.Code)
	// Only public fields: never the API key.
	assert.JSONEq(t, `[
		{"name":"alice","created_at":"2026-01-02T00:00:00Z","display_name":"Alice","pronouns":"","color":"","status_text":"","bio":"Writes Go","timezone":""},
		{"name":"bob","created_at":"2026-01-02T00:00:00Z","display_name":"","pronouns":"","color":"","status_text":"","bio":"","timezone":""}
	]`, w.Body.String())
}

func TestRooms_MembersRejectsInvalidRoomID(t *testing.T) {
	// The store has no expectations, so a call to Members fails the test.
	w := serveMembers(t, mocks.NewMockRoomStore(t), "general")

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_ROOM_ID", parseErrorResponse(t, w.Body.Bytes()).Code)
}
