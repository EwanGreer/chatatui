package ui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	joined := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC).Local().Format("2 Jan 2006")
	assert.Contains(t, m.View(), "@ewan · joined "+joined+" · key key-…6789")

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

func TestCreateRoomModal_InputFillsModal(t *testing.T) {
	m := *NewModel(Config{})
	m.setFocus(focusCreateRoom)
	inner := styleModal.GetWidth() - styleModal.GetHorizontalPadding()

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
		m.addMessage(incomingMsg{id: ids[i], formatted: ids[i]})
	}
	m.addMessage(incomingMsg{formatted: "error"})

	var got []string
	for _, msg := range m.messages {
		got = append(got, msg.formatted)
	}
	assert.Equal(t, append(ids, "error"), got)
}
