package ui

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/coder/websocket"
)

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, m.fetchRooms(), m.fetchProfile(), m.tickCmd())
}

func (m Model) fetchRooms() tea.Cmd {
	return func() tea.Msg {
		url := m.config.httpURL("/rooms")

		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			return errMsg(err)
		}
		req.Header.Set("Authorization", m.config.APIKey)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return errMsg(err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusOK {
			return errMsg(fmt.Errorf("server returned %d", resp.StatusCode))
		}

		var rooms []Room
		if err := json.NewDecoder(resp.Body).Decode(&rooms); err != nil {
			return errMsg(err)
		}

		return roomsMsg(rooms)
	}
}

func (m Model) createRoom(name string) tea.Cmd {
	return func() tea.Msg {
		url := m.config.httpURL("/rooms")

		payload := map[string]string{"name": name}
		body, err := json.Marshal(payload)
		if err != nil {
			return errMsg(err)
		}

		req, err := http.NewRequest("POST", url, bytes.NewBuffer(body))
		if err != nil {
			return errMsg(err)
		}
		req.Header.Set("Authorization", m.config.APIKey)
		req.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return errMsg(err)
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode != http.StatusCreated {
			return errMsg(fmt.Errorf("server returned %d", resp.StatusCode))
		}

		var room Room
		if err := json.NewDecoder(resp.Body).Decode(&room); err != nil {
			return errMsg(err)
		}

		return roomCreatedMsg(room)
	}
}

func (m Model) fetchProfile() tea.Cmd {
	return func() tea.Msg {
		var p map[string]string
		if err := m.apiRequest(http.MethodGet, "/users/me", nil, &p); err != nil {
			return profileErrMsg{err}
		}
		return profileMsg(p)
	}
}

func (m Model) saveProfile(p map[string]string) tea.Cmd {
	return func() tea.Msg {
		var saved map[string]string
		if err := m.apiRequest(http.MethodPut, "/users/me", p, &saved); err != nil {
			return profileErrMsg{err}
		}
		return profileSavedMsg(saved)
	}
}

func (m Model) fetchMembers(roomID string) tea.Cmd {
	return func() tea.Msg {
		var members []map[string]string
		if err := m.apiRequest(http.MethodGet, "/rooms/"+roomID+"/members", nil, &members); err != nil {
			return profileErrMsg{err}
		}
		return membersMsg(members)
	}
}

func (m Model) watchPresence(ctx context.Context, roomID string) tea.Cmd {
	return func() tea.Msg {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.config.httpURL("/rooms/"+roomID+"/presence"), nil)
		if err != nil {
			return presenceEnded(ctx, err)
		}
		req.Header.Set("Authorization", m.config.APIKey)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return presenceEnded(ctx, err)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return presenceEnded(ctx, fmt.Errorf("server returned %d", resp.StatusCode))
		}
		// Nothing closes the body here: cancelling ctx does, when the page closes.
		return nextPresence(ctx, bufio.NewScanner(resp.Body))()
	}
}

func nextPresence(ctx context.Context, lines *bufio.Scanner) tea.Cmd {
	return func() tea.Msg {
		for lines.Scan() {
			data, ok := strings.CutPrefix(lines.Text(), "data: ")
			if !ok {
				continue
			}
			msg := presenceMsg{next: nextPresence(ctx, lines)}
			if err := json.Unmarshal([]byte(data), &msg.changed); err != nil {
				return presenceEnded(ctx, err)
			}
			return msg
		}
		return presenceEnded(ctx, cmp.Or(lines.Err(), errors.New("the server closed the stream")))
	}
}

// Closing the page cancels ctx, and that is not an error to show.
func presenceEnded(ctx context.Context, err error) tea.Msg {
	if ctx.Err() != nil {
		return nil
	}
	return profileErrMsg{fmt.Errorf("live presence stopped: %w", err)}
}

func (m Model) apiRequest(method, path string, body, out any) error {
	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, m.config.httpURL(path), reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", m.config.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		// The server's message names the field that is wrong, so show it and not only the status code.
		var apiErr struct {
			Error string `json:"error"`
		}
		if json.NewDecoder(resp.Body).Decode(&apiErr) == nil && apiErr.Error != "" {
			return errors.New(apiErr.Error)
		}
		return fmt.Errorf("server returned %d", resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}

func (m Model) tickCmd() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

// It changes m, so keep the command in a variable: "return m, m.connectToRoom(id)" can copy m before the change.
func (m *Model) connectToRoom(roomID string) tea.Cmd {
	old := m.conn
	// The header names the new room from now on, also when the server does not answer.
	if roomID != m.connectedTo {
		m.messages, m.err = []incomingMsg{}, nil
		clear(m.typingUsers)
		m.updateViewportContent()
	}
	m.conn, m.connectedTo, m.state = nil, roomID, connStateConnecting
	m.dial++
	dial := m.dial
	return func() tea.Msg {
		if old != nil {
			_ = old.Close(websocket.StatusNormalClosure, "switching rooms")
		}

		url := m.config.wsURL("/ws/" + roomID)

		ctx := context.Background()
		conn, resp, err := websocket.Dial(ctx, url, &websocket.DialOptions{
			HTTPHeader: http.Header{
				"Authorization": []string{m.config.APIKey},
			},
		})
		if err != nil {
			// A network failure is not shown from here, because the room refresh reports it within 5 seconds.
			failed := connMsg{dial: dial}
			if resp != nil {
				failed.err = fmt.Errorf("server returned %d", resp.StatusCode)
			}
			return failed
		}

		return connectedMsg{dial: dial, conn: conn}
	}
}

func listen(dial int, conn *websocket.Conn) tea.Cmd {
	return func() tea.Msg {
		_, data, err := conn.Read(context.Background())
		if err != nil {
			return connMsg{dial: dial}
		}

		var wire wireMessage
		if err := json.Unmarshal(data, &wire); err == nil {
			if wire.Type == hub.MessageTypeTyping.String() {
				return connMsg{dial: dial, msg: typingMsg(wire.name())}
			}
			return connMsg{dial: dial, msg: incomingMsg{wireMessage: wire}}
		}

		return connMsg{dial: dial, msg: incomingMsg{raw: string(data)}}
	}
}

func sendMessageCmd(conn *websocket.Conn, text string) tea.Cmd {
	return func() tea.Msg {
		if err := conn.Write(context.Background(), websocket.MessageText, []byte(text)); err != nil {
			return errMsg(err)
		}
		return nil
	}
}

func sendTypingCmd(conn *websocket.Conn) tea.Cmd {
	return func() tea.Msg {
		msg := &hub.WireMessage{Type: hub.MessageTypeTyping}
		data, err := msg.Marshal()
		if err != nil {
			return errMsg(err)
		}
		if err := conn.Write(context.Background(), websocket.MessageText, data); err != nil {
			return errMsg(err)
		}
		return nil
	}
}
