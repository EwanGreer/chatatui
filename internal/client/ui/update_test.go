package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestProfilePage_EditAndSave(t *testing.T) {
	var saved map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/users/me", r.URL.Path)
		assert.Equal(t, "key-0123456789", r.Header.Get("Authorization"))
		if r.Method == http.MethodPut {
			assert.NoError(t, json.NewDecoder(r.Body).Decode(&saved))
		}
		_, _ = io.WriteString(w, `{"name":"ewan","created_at":"2026-01-02T12:00:00Z","display_name":"Ewan","timezone":"Europe/London"}`)
	}))
	defer srv.Close()

	m := *NewModel(Config{ServerAddr: srv.URL, APIKey: "key-0123456789"})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
	m.setFocus(focusRooms)

	m, cmd := update(t, m, runes("p"))
	require.Equal(t, focusProfile, m.focus)
	m, _ = update(t, m, cmd())
	assert.Equal(t, "Ewan", m.profileInputs[0].Value())
	assert.Contains(t, m.View(), "@ewan · joined 2 Jan 2026 · key key-…6789")

	// On the rooms panel q quits; on the profile page it must go into the field.
	m, _ = update(t, m, runes("q"))
	m, cmd = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = update(t, m, cmd())

	assert.Equal(t, map[string]string{
		"display_name": "Ewanq", "pronouns": "", "color": "", "status_text": "", "bio": "", "timezone": "Europe/London",
	}, saved)
	assert.Contains(t, m.profileStatus, "Saved")

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	assert.Equal(t, focusRooms, m.focus)
}

func TestProfilePage_ShowsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"color must be a hex code like #ff8800","code":"INVALID_COLOR"}`)
	}))
	defer srv.Close()

	m := *NewModel(Config{ServerAddr: srv.URL})
	m, _ = update(t, m, m.saveProfile(map[string]string{"color": "orange"})())

	assert.Contains(t, m.profileStatus, "color must be a hex code like #ff8800")
}

func openMembers(t *testing.T, server http.HandlerFunc) (m Model, load, watch tea.Cmd) {
	t.Helper()
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	// Runs before Close, which would wait for a stream that a failed test left open.
	t.Cleanup(srv.CloseClientConnections)

	m = *NewModel(Config{ServerAddr: srv.URL, APIKey: "key"})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
	m, _ = update(t, m, roomsMsg{{ID: "r1", Name: "General"}})
	m.setFocus(focusRooms)

	m, cmd := update(t, m, runes("m"))
	require.Equal(t, focusMembers, m.focus)
	batch := cmd().(tea.BatchMsg)
	require.Len(t, batch, 2)
	return m, batch[0], batch[1]
}

func TestMembersPage_ScrollsToTheChosenMember(t *testing.T) {
	var members []map[string]string
	for i := range 20 {
		members = append(members, map[string]string{"name": fmt.Sprintf("user%02d", i)})
	}
	m, load, _ := openMembers(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/rooms/r1/members", r.URL.Path)
		assert.Equal(t, "key", r.Header.Get("Authorization"))
		assert.NoError(t, json.NewEncoder(w).Encode(members))
	})
	m, _ = update(t, m, load())
	// One j more than it takes to reach the last member, which must stay chosen.
	for range members {
		m, _ = update(t, m, runes("j"))
	}

	view := ansi.Strip(m.View())
	assert.Contains(t, view, "> ○ user19")
	assert.Contains(t, view, "@user19")
	assert.NotContains(t, view, "user00", "the list must scroll to keep the chosen member in view")

	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	assert.Equal(t, focusRooms, m.focus)

	// Opened again, the page must not keep the old place while the new list loads.
	m, _ = update(t, m, runes("m"))
	assert.Contains(t, ansi.Strip(m.View()), "Loading...")
}

func TestCreateRoomModal_InputFillsModal(t *testing.T) {
	m := *NewModel(Config{})
	m.setFocus(focusCreateRoom)
	inner := styleModal.GetWidth() - styleModal.GetHorizontalFrameSize()

	assert.Equal(t, inner, lipgloss.Width(m.createRoomInput.View()), "placeholder")
	m, _ = update(t, m, runes("general"))
	assert.Equal(t, inner, lipgloss.Width(m.createRoomInput.View()), "typed name")
}

func TestPlaceOver_KeepsColumnsAroundWideRunes(t *testing.T) {
	// 界 is two cells wide: on row 1 it crosses the left edge of the XY block, on row 2 the right edge.
	got := placeOver("......\na界bcd\nabc界d\n......", "XY\nXY")
	assert.Equal(t, "......\na XYcd\nabXY d\n......", ansi.Strip(got))
}

func TestAddMessage_OrdersByIDAndDropsRepeats(t *testing.T) {
	ids := make([]string, 5)
	for i := range ids {
		ids[i] = uuid.Must(uuid.NewV7()).String()
	}

	m := NewModel(Config{})
	// ids[2] arrives live before the history that repeats it, and ids[4] overtakes ids[3].
	for _, i := range []int{2, 0, 1, 2, 4, 3} {
		m.addMessage(incomingMsg{wireMessage: wireMessage{ID: ids[i]}, raw: ids[i]})
	}
	m.addMessage(incomingMsg{raw: "error"})

	var got []string
	for _, msg := range m.messages {
		got = append(got, msg.raw)
	}
	assert.Equal(t, append(ids, "error"), got)
}

func TestMessages_ShowAuthorProfileInViewerTimezone(t *testing.T) {
	m := *NewModel(Config{})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
	m, _ = update(t, m, incomingMsg{wireMessage: wireMessage{
		Type: "chat", ID: "01", Author: "ewan", DisplayName: "Ewan G", Color: "#ff8800",
		Content: "hi", Timestamp: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC),
	}})
	// The profile can arrive after the history, so it must change the times already on screen.
	m, _ = update(t, m, profileMsg{"timezone": "Asia/Tokyo"})

	assert.Contains(t, ansi.Strip(m.viewport.View()), "21:00 Ewan G: hi")
	orange := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff8800"))
	assert.Equal(t, "21:00 "+orange.Render("Ewan G")+": hi", m.formatMessage(m.messages[0]))
}

func TestMembersPage_ShowsPresenceChangesUntilClosed(t *testing.T) {
	closed := make(chan struct{})
	m, load, watch := openMembers(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "key", r.Header.Get("Authorization"))
		if r.URL.Path == "/rooms/r1/members" {
			_, _ = io.WriteString(w, `[{"name":"bob","presence":"offline"}]`)
			return
		}
		assert.Equal(t, "/rooms/r1/presence", r.URL.Path)
		_, _ = io.WriteString(w, "data: {\"bob\":\"online\"}\n\ndata: {\"bob\":\"offline\"}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(closed)
	})

	// The stream can answer before the list, and the older list must not undo it.
	m, next := update(t, m, watch())
	m, _ = update(t, m, load())
	assert.Contains(t, ansi.Strip(m.View()), "● bob")

	m, next = update(t, m, next())
	assert.Contains(t, ansi.Strip(m.View()), "○ bob")

	_, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	assert.Nil(t, next(), "a stream that ends because the page closed is not an error")
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the page must close its stream")
	}
}

func TestMembersPage_ReportsLostPresenceStream(t *testing.T) {
	m, _, watch := openMembers(t, http.NotFound)

	m, _ = update(t, m, watch())

	assert.Contains(t, m.profileStatus, "live presence stopped: server returned 404")
}
