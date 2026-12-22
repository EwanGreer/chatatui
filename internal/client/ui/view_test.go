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

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/require"
)

var updateGolden = flag.Bool("update", false, "rewrite testdata/view_*.golden from the current View output")

// chat joins a room with history, a typist and a draft. On each "bob" row a 界 crosses both edges of the create-room modal.
func chat(extra ...tea.Msg) []tea.Msg {
	msgs := []tea.Msg{
		roomsMsg{{ID: "r1", Name: "General"}, {ID: "r2", Name: "界 room"}},
		connectedMsg{roomID: "r1"},
		incomingMsg{wireMessage: wireMessage{
			ID: "00", Author: "ewan", Content: "👩‍💻 shipping it", Timestamp: time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local),
		}},
	}
	for i := 1; i <= 24; i++ {
		prefix := []string{"carl: ", "bob: "}[i%2]
		msgs = append(msgs, incomingMsg{wireMessage: wireMessage{ID: fmt.Sprintf("%02d", i)}, raw: prefix + strings.Repeat("界", 22)})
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
		"reconnecting": chat(errMsg(errors.New("connection reset"))),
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
