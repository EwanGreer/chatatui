package ui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tickMsg:
		now := time.Now()
		for user, t := range m.typingUsers {
			if now.Sub(t) >= typingUserTTL {
				delete(m.typingUsers, user)
			}
		}
		return m, tea.Batch(m.fetchRooms(), m.tickCmd())

	case roomsMsg:
		selectedID := ""
		if m.roomIndex < len(m.rooms) {
			selectedID = m.rooms[m.roomIndex].ID
		}
		m.setRooms(msg, selectedID)
		m.err = nil

		// Only auto-connect on first load (when not connected)
		if m.connectedTo == "" && len(m.rooms) > 0 {
			cmd := m.connectToRoom(m.rooms[0].ID)
			return m, cmd
		}
		return m, nil

	case roomCreatedMsg:
		m.setRooms(append(m.rooms, Room(msg)), msg.ID)
		m.setFocus(focusRooms)
		m.createRoomInput.Reset()
		cmd := m.connectToRoom(msg.ID)
		return m, cmd

	case connectedMsg:
		if msg.dial != m.dial {
			return m, func() tea.Msg { _ = msg.conn.CloseNow(); return nil }
		}
		m.conn = msg.conn
		m.state = connStateConnected
		m.reconnectDelay = time.Second
		m.err = nil
		m.messages = []incomingMsg{}
		m.updateViewportContent()
		return m, listen(msg.dial, msg.conn)

	case connMsg:
		if msg.dial != m.dial {
			return m, nil
		}
		if msg.msg == nil {
			delay := m.reconnectDelay
			m.reconnectDelay = min(delay*2, 30*time.Second)
			m.conn, m.state = nil, connStateConnecting
			if msg.err != nil {
				m.err = msg.err
			}
			return m, tea.Tick(delay, func(time.Time) tea.Msg { return reconnectMsg(msg.dial) })
		}
		next, cmd := m.Update(msg.msg)
		return next, tea.Batch(cmd, listen(msg.dial, m.conn))

	case incomingMsg:
		delete(m.typingUsers, shownName(msg.WireMessage))
		atBottom := m.viewport.AtBottom()
		m.addMessage(msg)
		m.updateViewportContent()
		if atBottom {
			m.viewport.GotoBottom()
		}
		return m, nil

	case typingMsg:
		if author := string(msg); author != "" {
			m.typingUsers[author] = time.Now()
		}
		return m, nil

	case reconnectMsg:
		if int(msg) != m.dial {
			return m, nil
		}
		cmd := m.connectToRoom(m.connectedTo)
		return m, cmd

	case profileMsg:
		m.setProfile(msg)
		for i, f := range profileFields {
			m.profileInputs[i].SetValue(msg[f.key])
		}
		return m, nil

	case profileSavedMsg:
		m.setProfile(msg)
		m.profileStatus = styleSuccess.Render("Saved")
		// The server reads the display name and color when a connection opens, so rejoin to send with the new ones.
		if m.connectedTo != "" {
			cmd := m.connectToRoom(m.connectedTo)
			return m, cmd
		}
		return m, nil

	case membersMsg:
		m.members = msg
		m.memberIndex = 0
		return m, nil

	case presenceMsg:
		maps.Copy(m.presence, msg.changed)
		return m, msg.next

	case profileErrMsg:
		m.profileStatus = styleError.Render(clean(msg.err.Error()))
		return m, nil

	case errMsg:
		m.err = msg
		return m, nil

	case tea.KeyMsg:
		if m.focus == focusProfile {
			return m.updateProfile(msg)
		}
		if m.focus == focusMembers {
			return m.updateMembers(msg)
		}
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q":
			if m.focus != focusInput && m.focus != focusCreateRoom {
				return m, tea.Quit
			}
		case "tab", "shift+tab":
			if m.focus != focusCreateRoom {
				if m.focus == focusRooms {
					m.setFocus(focusInput)
				} else {
					m.setFocus(focusRooms)
				}
				return m, nil
			}
		case "r":
			if m.focus == focusRooms {
				return m, m.fetchRooms()
			}
		case "n":
			if m.focus == focusRooms {
				m.setFocus(focusCreateRoom)
				return m, nil
			}
		case "p":
			if m.focus == focusRooms {
				m.profileStatus = ""
				m.setFocus(focusProfile)
				return m, m.fetchProfile()
			}
		case "m":
			if m.focus == focusRooms && m.roomIndex < len(m.rooms) {
				m.memberRoom = m.rooms[m.roomIndex]
				m.members, m.memberIndex = nil, 0
				m.presence = map[string]string{}
				m.profileStatus = ""
				m.setFocus(focusMembers)
				var ctx context.Context
				ctx, m.stopPresence = context.WithCancel(context.Background())
				return m, tea.Batch(m.fetchMembers(m.memberRoom.ID), m.watchPresence(ctx, m.memberRoom.ID))
			}
		case "esc":
			if m.focus == focusCreateRoom {
				m.setFocus(focusRooms)
				m.createRoomInput.Reset()
				return m, nil
			}
			if m.focus == focusInput {
				m.setFocus(focusRooms)
				return m, nil
			}
		case "right", "]":
			if m.focus == focusRooms {
				m.setFocus(focusInput)
				return m, nil
			}
		case "pgup", "pgdown":
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			return m, cmd
		case "enter":
			if m.focus == focusCreateRoom && m.createRoomInput.Value() != "" {
				roomName := m.createRoomInput.Value()
				return m, m.createRoom(roomName)
			}
			if m.focus == focusRooms && len(m.rooms) > 0 {
				roomID := m.rooms[m.roomIndex].ID
				m.setFocus(focusInput)
				cmd := m.connectToRoom(roomID)
				return m, cmd
			}
			if m.focus == focusInput && m.input.Value() != "" && m.conn != nil {
				text := m.input.Value()
				m.input.Reset()
				m.viewport.GotoBottom()
				return m, sendMessageCmd(m.conn, text)
			}
		case "up", "k":
			if m.focus == focusRooms {
				if m.roomIndex > 0 {
					m.roomIndex--
				}
				return m, nil
			}
		case "down", "j":
			if m.focus == focusRooms {
				if m.roomIndex < len(m.rooms)-1 {
					m.roomIndex++
				}
				return m, nil
			}
		default:
			// Send a typing event when the user is actively typing in the input
			// box. Debounced to at most once every 2 seconds.
			if m.shouldSendTyping() {
				m.lastTypingSent = time.Now()
				cmds = append(cmds, sendMessageCmd(m.conn, fmt.Sprintf(`{"type":%q}`, hub.MessageTypeTyping)))
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		// Account for outer border and help bar
		innerWidth := m.width - layoutOuterChrome
		innerHeight := m.height - layoutOuterChrome - layoutHelpBarHeight

		mainWidth := max(innerWidth-layoutSidebarWidth-layoutSidebarDivider, layoutInputPadding+1)
		viewportHeight := max(innerHeight-layoutHeaderHeight-layoutInputHeight-layoutTypingLine-layoutViewportBorder, 1)

		// Read before the resize: after it, a smaller area no longer counts as at the bottom.
		atBottom := m.viewport.AtBottom()
		if !m.ready {
			m.viewport = viewport.New(mainWidth, viewportHeight)
			m.ready = true
		} else {
			m.viewport.Width = mainWidth
			m.viewport.Height = viewportHeight
		}
		m.updateViewportContent()
		if atBottom {
			m.viewport.GotoBottom()
		}

		m.input.Width = mainWidth - layoutInputPadding
	}

	if m.focus == focusInput {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		cmds = append(cmds, cmd)
	}

	if m.focus == focusCreateRoom {
		var cmd tea.Cmd
		m.createRoomInput, cmd = m.createRoomInput.Update(msg)
		cmds = append(cmds, cmd)
	}

	return m, tea.Batch(cmds...)
}

// A room that left the list moves the selection to the first room, so that roomIndex stays inside the list.
func (m *Model) setRooms(rooms []Room, selectedID string) {
	slices.SortFunc(rooms, func(a, b Room) int { return cmp.Compare(a.Name, b.Name) })
	m.rooms = rooms
	m.roomIndex = max(slices.IndexFunc(rooms, func(r Room) bool { return r.ID == selectedID }), 0)
}

func (m *Model) shouldSendTyping() bool {
	if m.focus != focusInput {
		return false
	}
	if m.conn == nil {
		return false
	}
	if time.Since(m.lastTypingSent) <= 2*time.Second {
		return false
	}
	return m.input.Value() != ""
}

// The server can deliver chat messages out of order, and the history sent on join can repeat a live one,
// so they are placed by ID (UUIDv7, which sorts by creation time) and repeats are dropped.
func (m *Model) addMessage(msg incomingMsg) {
	i := len(m.messages)
	if msg.ID != "" {
		for i > 0 && m.messages[i-1].ID > msg.ID {
			i--
		}
		if i > 0 && m.messages[i-1].ID == msg.ID {
			return
		}
	}
	m.messages = slices.Insert(m.messages, i, msg)
}

func (m *Model) setProfile(p map[string]string) {
	m.profile = p
	m.location = time.Local
	// LoadLocation gives UTC for "", but a user who has set no timezone wants the terminal's own.
	if tz := p["timezone"]; tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			m.location = loc
		}
	}
	m.updateViewportContent()
}

func (m *Model) setFocus(f focus) {
	if m.focus == focusInput {
		m.input.Blur()
	}
	if m.focus == focusCreateRoom {
		m.createRoomInput.Blur()
	}
	if m.focus == focusProfile {
		m.profileInputs[m.profileIndex].Blur()
	}
	if m.focus == focusMembers {
		m.stopPresence()
	}
	m.focus = f
	if f == focusInput {
		m.input.Focus()
	}
	if f == focusCreateRoom {
		m.createRoomInput.Focus()
	}
	if f == focusProfile {
		m.profileInputs[m.profileIndex].Focus()
	}
}

// The profile page takes every key, so letters such as q and j go into the fields and do not run the main layout's shortcuts.
func (m Model) updateProfile(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.setFocus(focusRooms)
		return m, nil
	case "tab", "down":
		m.moveProfileFocus(1)
		return m, nil
	case "shift+tab", "up":
		m.moveProfileFocus(-1)
		return m, nil
	case "enter":
		if m.profile == nil { // not loaded: empty fields would erase the saved profile
			return m, nil
		}
		values := make(map[string]string, len(profileFields))
		for i, f := range profileFields {
			values[f.key] = m.profileInputs[i].Value()
		}
		m.profileStatus = styleMuted.Render("Saving...")
		return m, m.saveProfile(values)
	}

	m.profileStatus = ""
	var cmd tea.Cmd
	m.profileInputs[m.profileIndex], cmd = m.profileInputs[m.profileIndex].Update(msg)
	return m, cmd
}

func (m *Model) moveProfileFocus(step int) {
	n := len(m.profileInputs)
	m.profileInputs[m.profileIndex].Blur()
	m.profileIndex = (m.profileIndex + step + n) % n
	m.profileInputs[m.profileIndex].Focus()
}

// The members page takes every key, so keys such as tab and enter do not act on the main layout behind it.
func (m Model) updateMembers(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.setFocus(focusRooms)
	case "up", "k":
		if m.memberIndex > 0 {
			m.memberIndex--
		}
	case "down", "j":
		if m.memberIndex < len(m.members)-1 {
			m.memberIndex++
		}
	}
	return m, nil
}
