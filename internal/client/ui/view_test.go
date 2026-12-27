package ui

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/view_*.golden from the current View output")

// chat joins a room with history, a typist and a draft. On each "bob" row a 界 crosses both edges of the create-room modal.
func chat(extra ...tea.Msg) []tea.Msg {
	msgs := []tea.Msg{
		roomsMsg{{ID: "r1", Name: "General"}, {ID: "r2", Name: "界 room"}},
		connectedMsg{dial: 1},
		incomingMsg{WireMessage: hub.WireMessage{
			ID: "00", Author: "ewan", Content: "👩‍💻 shipping it", Timestamp: time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local),
		}},
	}
	for i := 1; i <= 24; i++ {
		prefix := []string{"carl: ", "bob: "}[i%2]
		msgs = append(msgs, incomingMsg{WireMessage: hub.WireMessage{ID: fmt.Sprintf("%02d", i)}, raw: prefix + strings.Repeat("界", 22)})
	}
	return append(append(msgs, typingMsg("alice"), runes("hi")), extra...)
}

func TestView_Golden(t *testing.T) {
	tab := tea.KeyMsg{Type: tea.KeyTab}
	states := map[string][]tea.Msg{
		"empty":        nil,
		"error":        {errMsg(errors.New("connection refused"))},
		"chat":         chat(),
		"rooms_focus":  chat(tab),
		"reconnecting": chat(connMsg{dial: 1}),
		"create_room":  chat(tab, runes("n"), runes("界 room")),
		"profile": {tab, runes("p"), profileMsg{
			"name": "ewan", "display_name": "Ewan", "color": "#ff8800", "timezone": "Europe/London",
		}},
		// Only ewan is online. The third name is too wide for the list, so it is cut.
		"members": chat(tab, runes("m"), membersMsg{
			{"name": "ewan", "display_name": "Ewan", "color": "#ff8800", "presence": "online"},
			{
				"name": "bob", "created_at": "2026-03-04T12:00:00Z", "pronouns": "he/him", "status_text": "In a meeting",
				"bio": "Writes Go by day and Lisp by night. Keeps bees and a very old cat.", "timezone": "Europe/London",
			},
			{"name": "wide", "display_name": strings.Repeat("界", 16)},
		}, runes("j")),
	}
	for name, msgs := range states {
		t.Run(name, func(t *testing.T) {
			m := *NewModel(Config{APIKey: "key-0123456789"})
			m, _ = update(t, m, tea.WindowSizeMsg{Width: 100, Height: 40})
			for _, msg := range msgs {
				m, _ = update(t, m, msg)
			}
			// Escape codes depend on the terminal, so only the text and its layout are compared.
			got := ansi.Strip(m.View())

			path := filepath.Join("testdata", "view_"+name+".golden")
			if *updateGolden {
				require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
			}
			want, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, string(want), got)
		})
	}
}

func TestView_AnyWindowSize(t *testing.T) {
	tab := tea.KeyMsg{Type: tea.KeyTab}
	for name, open := range map[string][]tea.Msg{
		"main":     nil,
		"error":    {errMsg(errors.New("boom"))},
		"new room": {tab, runes("n")},
		"profile":  {tab, runes("p")},
		"members":  {tab, runes("m"), membersMsg{{"name": "ewan"}}},
	} {
		t.Run(name, func(t *testing.T) {
			m := *NewModel(Config{})
			for _, msg := range append([]tea.Msg{
				roomsMsg{{ID: "r1", Name: "General"}},
				incomingMsg{WireMessage: hub.WireMessage{Author: "ewan", Content: "hi"}},
			}, open...) {
				m, _ = update(t, m, msg)
			}
			// Sampled, because every size takes too long with the race detector.
			for width := 1; width <= 110; width += 5 {
				for height := 1; height <= 40; height += 3 {
					require.NotPanics(t, func() {
						m, _ = update(t, m, tea.WindowSizeMsg{Width: width, Height: height})
						m.View()
					}, "%dx%d", width, height)
				}
			}
		})
	}
}

// The parts are tested and not View, because lipgloss.Sprint removes every escape code when stdout is not a terminal.
func TestView_DropsControlCharactersFromServerText(t *testing.T) {
	// Write to the clipboard, clear the screen, reset the terminal, and the one-byte CSI.
	const bad = "a\x1b]52;c;\a\x1b[2J\x1bc\u009bz\n"
	profile := map[string]string{
		"name": bad, "display_name": bad, "pronouns": bad, "status_text": bad, "bio": bad, "timezone": bad,
	}
	m := *NewModel(Config{})
	for _, msg := range []tea.Msg{
		tea.WindowSizeMsg{Width: 100, Height: 40},
		roomsMsg{{ID: "r1", Name: bad}},
		connectedMsg{dial: 1},
		typingMsg(shownName(hub.WireMessage{Author: bad})),
		profileMsg(profile),
		membersMsg{profile},
		profileErrMsg{errors.New(bad)},
	} {
		m, _ = update(t, m, msg)
	}
	m.memberRoom = Room{Name: bad}
	m.err = errors.New(bad)

	for name, got := range map[string]string{
		"sidebar":       m.renderSidebar(),
		"main":          m.renderMain(),
		"members page":  m.renderMembersPage(),
		"profile page":  m.renderProfilePage(),
		"chat message":  m.formatMessage(incomingMsg{WireMessage: hub.WireMessage{DisplayName: bad, Content: bad}}),
		"error message": m.formatMessage(incomingMsg{WireMessage: hub.WireMessage{Type: "error", Content: bad}}),
		"raw frame":     m.formatMessage(incomingMsg{raw: bad}),
	} {
		for _, attack := range []string{"\x1b]52;", "\x1b[2J", "\x1bc", "\u009b"} {
			assert.NotContains(t, got, attack, name)
		}
		assert.Contains(t, ansi.Strip(got), "a]52;c;[2Jcz", "%s must still show the rest of the text", name)
	}

	forged := incomingMsg{WireMessage: hub.WireMessage{Author: "mallory", Content: "hi\n12:00 ewan: x"}}
	assert.NotContains(t, m.formatMessage(forged), "\n", "a message must not fake a second one")
}

func TestView_ErrorStaysAboveTheRoomList(t *testing.T) {
	var rooms roomsMsg
	for i := range 30 {
		rooms = append(rooms, Room{ID: fmt.Sprint(i), Name: fmt.Sprintf("room%02d", i)})
	}
	m := *NewModel(Config{})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = update(t, m, rooms)
	m, _ = update(t, m, errMsg(errors.New("boom")))

	assert.Regexp(t, `(?s)Error: boom.*> room00.*room01`, ansi.Strip(m.renderSidebar()))
	assert.Equal(t, 24, lipgloss.Height(m.View()), "a long list must not push the error off the screen")

	m, _ = update(t, m, rooms)
	assert.NotContains(t, ansi.Strip(m.renderSidebar()), "boom", "a refresh that works clears the error")
}

func TestView_WrappedErrorMessageKeepsItsColour(t *testing.T) {
	m := *NewModel(Config{})
	// So low that only the last line of the message is in view.
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 80, Height: 14})
	m, _ = update(t, m, incomingMsg{WireMessage: hub.WireMessage{Type: "error", Content: strings.Repeat("slow down ", 20)}})

	last := strings.Split(m.viewport.View(), "\n")[0]
	require.Contains(t, ansi.Strip(last), "slow down")
	assert.Contains(t, last, "38;5;196")
}
