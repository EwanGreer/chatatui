package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/stretchr/testify/require"
)

func serveMembers(t *testing.T, h *hub.Hub, rooms RoomStore, roomID string) *httptest.ResponseRecorder {
	t.Helper()
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(profileUser, nil)
	router := NewHandler(h, users, nil, rooms, nil, nil, config.ServerConfig{}, nil).Routes()

	req := httptest.NewRequest(http.MethodGet, "/rooms/"+roomID+"/members", nil)
	req.Header.Set("Authorization", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestRooms_Members(t *testing.T) {
	roomID := uuid.New()
	joined := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	alice := repository.BaseModel{ID: uuid.New(), CreatedAt: joined}
	bob := repository.BaseModel{ID: uuid.New(), CreatedAt: joined}
	rooms := mocks.NewMockRoomStore(t)
	rooms.EXPECT().Members(roomID).Return([]repository.User{
		{BaseModel: alice, Name: "alice", APIKey: "hash", Profile: &repository.UserProfile{DisplayName: "Alice", Bio: "Writes Go"}},
		{BaseModel: bob, Name: "bob"},
	}, nil)
	// In another room: presence is not limited to the room that is listed.
	h := hub.NewHub()
	otherRoom := uuid.New()
	h.Join(otherRoom, hub.NewClient(nil, alice.ID, otherRoom, "alice"))

	w := serveMembers(t, h, rooms, roomID.String())

	assert.Equal(t, http.StatusOK, w.Code)
	// Only public fields: never the API key.
	assert.JSONEq(t, `[
		{"name":"alice","created_at":"2026-01-02T00:00:00Z","display_name":"Alice","pronouns":"","color":"","status_text":"","bio":"Writes Go","timezone":"","presence":"online"},
		{"name":"bob","created_at":"2026-01-02T00:00:00Z","display_name":"","pronouns":"","color":"","status_text":"","bio":"","timezone":"","presence":"offline"}
	]`, w.Body.String())
}

func TestRooms_MembersRejectsInvalidRoomID(t *testing.T) {
	// The store has no expectations, so a call to Members fails the test.
	w := serveMembers(t, hub.NewHub(), mocks.NewMockRoomStore(t), "general")

	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Equal(t, "INVALID_ROOM_ID", parseErrorResponse(t, w.Body.Bytes()).Code)
}

func TestRooms_PresenceStreamsChangesUntilShutdown(t *testing.T) {
	roomID, aliceID := uuid.New(), uuid.New()
	rooms := mocks.NewMockRoomStore(t)
	rooms.EXPECT().Members(roomID).Return([]repository.User{
		{BaseModel: repository.BaseModel{ID: aliceID}, Name: "alice"},
		{BaseModel: repository.BaseModel{ID: uuid.New()}, Name: "bob"},
	}, nil)
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(profileUser, nil)
	h := hub.NewHub()
	srv := httptest.NewServer(NewHandler(h, users, nil, rooms, nil, nil, config.ServerConfig{}, nil).Routes())
	defer srv.Close()

	// The timeout makes a stream that sends nothing, or never ends, fail the test and not hang it.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/rooms/"+roomID.String()+"/presence", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "key")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))

	lines := bufio.NewScanner(resp.Body)
	nextEvent := func() string {
		t.Helper()
		for lines.Scan() {
			if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
				return data
			}
		}
		require.FailNow(t, "the stream ended", "%v", lines.Err())
		return ""
	}

	assert.JSONEq(t, `{"alice":"offline","bob":"offline"}`, nextEvent())

	h.Join(roomID, hub.NewClient(nil, aliceID, roomID, "alice"))
	assert.JSONEq(t, `{"alice":"online"}`, nextEvent(), "only the change is sent")

	h.Shutdown()
	for lines.Scan() {
		assert.Empty(t, lines.Text())
	}
	assert.NoError(t, lines.Err(), "the server must end the stream itself, or its shutdown waits for this client")
}

func serveCreateRoom(t *testing.T, rooms RoomStore, name string) *httptest.ResponseRecorder {
	t.Helper()
	users := mwmocks.NewMockUserLookup(t)
	users.EXPECT().GetByAPIKey("key").Return(profileUser, nil)
	router := NewHandler(hub.NewHub(), users, nil, rooms, nil, nil, config.ServerConfig{}, nil).Routes()

	// json.Marshal escapes control characters; a raw one in the body would be invalid JSON.
	body, err := json.Marshal(createRoomRequest{Name: name})
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/rooms", bytes.NewReader(body))
	req.Header.Set("Authorization", "key")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestRooms_CreateValidatesName(t *testing.T) {
	tests := []struct {
		name   string
		status int
		code   string
	}{
		{"", http.StatusBadRequest, "NAME_REQUIRED"},
		{"   ", http.StatusBadRequest, "NAME_REQUIRED"},
		{"x\x1bc", http.StatusBadRequest, "INVALID_CHARACTERS"},
		{strings.Repeat("é", limits.MaxRoomNameLength+1), http.StatusBadRequest, "NAME_TOO_LONG"},
		// Thirty bytes, so a byte count would refuse it.
		{strings.Repeat("é", limits.MaxRoomNameLength), http.StatusCreated, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rooms := mocks.NewMockRoomStore(t)
			// Only an accepted name gets an expectation, so a refused name that reaches Create fails the test.
			if tt.status == http.StatusCreated {
				rooms.EXPECT().Create(&repository.Room{Name: tt.name}).Return(nil)
			}

			w := serveCreateRoom(t, rooms, tt.name)

			assert.Equal(t, tt.status, w.Code)
			if tt.code != "" {
				assert.Equal(t, tt.code, parseErrorResponse(t, w.Body.Bytes()).Code)
			}
		})
	}
}
