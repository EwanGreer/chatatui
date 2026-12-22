package ui

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/EwanGreer/chatatui/internal/server/hub"
	"github.com/charmbracelet/x/ansi"
)

// Bubble Tea v1 writes the view as it is, so lipgloss.Sprint fits the colours to the terminal and to NO_COLOR.
func (m Model) View() string {
	if !m.ready {
		return lipgloss.Sprint(styleMuted.Render("Loading..."))
	}

	sidebar := m.renderSidebar()
	main := m.renderMain()

	content := lipgloss.JoinHorizontal(lipgloss.Top, sidebar, main)

	help := m.renderHelp()

	appStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorMuted).
		Width(m.width).
		Height(m.height)

	view := appStyle.Render(lipgloss.JoinVertical(lipgloss.Left, content, help))

	// Show create room modal if in create mode
	if m.focus == focusCreateRoom {
		view = placeOver(view, m.renderCreateRoomModal())
	}
	if m.focus == focusProfile {
		view = m.renderProfilePage()
	}

	return lipgloss.Sprint(view)
}

func (m Model) renderSidebar() string {
	width := m.sidebarWidth()
	innerHeight := m.height - layoutOuterChrome - layoutHelpBarHeight

	style := lipgloss.NewStyle().
		Width(width+layoutSidebarDivider).
		Height(innerHeight).
		BorderStyle(lipgloss.RoundedBorder()).
		BorderRight(true).
		Padding(0, 1)

	if m.focus == focusRooms {
		style = style.BorderForeground(colorFocus)
	}

	header := styleBold.Render("Rooms")

	var roomList string
	for i, room := range m.rooms {
		name := room.Name
		if i == m.roomIndex {
			name = "> " + name
		} else {
			name = "  " + name
		}
		roomList += name + "\n"
	}

	if m.err != nil {
		roomList = styleError.Render("Error: " + m.err.Error())
	} else if len(m.rooms) == 0 {
		roomList = styleMuted.Render("(no rooms)")
	}

	if m.state == connStateConnecting && m.connectedTo != "" {
		roomList += styleWarning.Render("\nReconnecting...")
	}

	content := header + "\n\n" + roomList

	return style.Render(content)
}

func (m Model) renderMain() string {
	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Padding(0, 1)

	title := "chatatui"
	if m.connectedTo != "" {
		for _, room := range m.rooms {
			if room.ID == m.connectedTo {
				title = room.Name
				break
			}
		}
	}

	var stateIndicator string
	switch m.state {
	case connStateConnected:
		stateIndicator = styleStateConnected.Render(" ●")
	case connStateConnecting:
		stateIndicator = styleStateConnecting.Render(" ●")
	case connStateDisconnected:
		stateIndicator = styleStateDisconnected.Render(" ●")
	}
	header := headerStyle.Render(title + stateIndicator)

	viewportStyle := lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(colorMuted)
	if m.focus == focusMessages {
		viewportStyle = viewportStyle.BorderForeground(colorFocus)
	}

	inputStyle := lipgloss.NewStyle().
		Padding(0, 1)

	if m.focus == focusInput {
		inputStyle = inputStyle.BorderForeground(colorFocus)
	}

	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		viewportStyle.Render(m.viewport.View()),
		m.renderStatusLine(),
		inputStyle.Render(m.input.View()),
	)
}

func (m *Model) updateViewportContent() {
	var content strings.Builder
	for _, msg := range m.messages {
		content.WriteString(msg.formatted)
		content.WriteString("\n")
	}
	m.viewport.SetContent(content.String())
}

func (m Model) renderCreateRoomModal() string {
	return styleModal.Render(lipgloss.JoinVertical(
		lipgloss.Left,
		styleModalTitle.Render("Create New Room"),
		"",
		m.createRoomInput.View(),
		"",
		styleHelpKey.Render("enter")+styleHelpDesc.Render(" create • ")+
			styleHelpKey.Render("esc")+styleHelpDesc.Render(" cancel"),
	))
}

// placeOver draws fg in the centre of bg and dims the rest of bg, so the app stays in view behind a modal.
func placeOver(bg, fg string) string {
	rows := strings.Split(ansi.Strip(bg), "\n")
	fgRows := strings.Split(fg, "\n")
	w, h := lipgloss.Size(fg)
	x, y := max((lipgloss.Width(bg)-w)/2, 0), max((len(rows)-h)/2, 0)
	for i, row := range rows {
		if i < y || i >= y+h {
			rows[i] = styleMuted.Render(row)
			continue
		}
		// A wide rune across an edge of fg becomes a space, so the cells after it stay in their columns.
		left := ansi.Truncate(row, x, "")
		left += strings.Repeat(" ", x-ansi.StringWidth(left))
		right := ansi.TruncateLeft(row, x+w, "")
		if ansi.StringWidth(right) > max(ansi.StringWidth(row)-x-w, 0) {
			right = " " + ansi.TruncateLeft(row, x+w+1, "")
		}
		rows[i] = styleMuted.Render(left) + fgRows[i-y] + styleMuted.Render(right)
	}
	return strings.Join(rows, "\n")
}

func (m Model) renderProfilePage() string {
	rows := []string{styleModalTitle.Render("Your Profile"), m.profileSummary(), ""}
	for i, f := range profileFields {
		labelStyle := styleMuted
		if i == m.profileIndex {
			labelStyle = styleBold
		}
		row := labelStyle.Width(layoutProfileLabelWidth).Render(f.label) + m.profileInputs[i].View()
		if v := m.profileInputs[i].Value(); f.key == "color" && len(v) == len("#ff8800") {
			row += " " + lipgloss.NewStyle().Foreground(lipgloss.Color(v)).Render("██")
		}
		rows = append(rows, row)
	}
	rows = append(rows, "", m.profileStatus, styleModalHelp.Render("Tab/↑/↓ to move, Enter to save, Esc to go back"))

	page := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colorFocus).
		Padding(1, 2).
		Width(62).
		Render(lipgloss.JoinVertical(lipgloss.Left, rows...))

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, page)
}

// docs/TUI-PRD.md U-14 asks for these three items on the profile page.
func (m Model) profileSummary() string {
	if m.profile == nil {
		return styleMuted.Render("Loading...")
	}
	parts := []string{"@" + m.profile["name"]}
	if joined, err := time.Parse(time.RFC3339, m.profile["created_at"]); err == nil {
		parts = append(parts, "joined "+joined.Local().Format("2 Jan 2006"))
	}
	if key := m.config.APIKey; len(key) > 8 {
		parts = append(parts, "key "+key[:4]+"…"+key[len(key)-4:])
	}
	return styleMuted.Render(strings.Join(parts, " · "))
}

func (m Model) typingLine() string {
	var typers []string
	now := time.Now()
	for user, t := range m.typingUsers {
		if now.Sub(t) < typingUserTTL {
			typers = append(typers, user)
		}
	}
	sort.Strings(typers)

	switch len(typers) {
	case 0:
		return ""
	case 1:
		return typers[0] + " is typing..."
	case 2:
		return typers[0] + " and " + typers[1] + " are typing..."
	default:
		return "Several people are typing..."
	}
}

func (m Model) charCountIndicator() string {
	if m.focus != focusInput {
		return ""
	}
	count := len([]rune(m.input.Value()))
	if count == 0 {
		return ""
	}
	remaining := limits.MaxMessageLength - count
	text := fmt.Sprintf("%d/%d", count, limits.MaxMessageLength)
	switch {
	case remaining < 10:
		return styleError.Render(text)
	case remaining < 50:
		return styleWarning.Render(text)
	default:
		return styleMuted.Render(text)
	}
}

func (m Model) renderStatusLine() string {
	typingText := styleTyping.Render(m.typingLine())
	counter := m.charCountIndicator()
	if counter == "" {
		return typingText
	}
	gap := max(m.viewport.Width-lipgloss.Width(typingText)-lipgloss.Width(counter), 1)
	return typingText + strings.Repeat(" ", gap) + counter
}

func (m Model) renderHelp() string {
	// TODO: code smell
	keys := []struct{ key, desc string }{
		{"tab/←/→", "switch panel"},
		{"j/k", "navigate"},
		{"n", "new room"},
		{"p", "profile"},
		{"r", "refresh"},
		{"enter", "join/send"},
		{"q/ctrl+c", "quit"},
	}

	var items []string
	for _, k := range keys {
		items = append(items, styleHelpKey.Render(k.key)+" "+styleHelpDesc.Render(k.desc))
	}

	sep := styleHelpDesc.Render(" • ")

	var result strings.Builder
	for i, item := range items {
		if i > 0 {
			result.WriteString(sep)
		}
		result.WriteString(item)
	}

	return "  " + result.String()
}

func (m Model) sidebarWidth() int {
	return layoutSidebarWidth
}

func formatWireMessage(data []byte) string {
	var wire wireMessage
	if err := json.Unmarshal(data, &wire); err != nil {
		return string(data)
	}

	ts := wire.Timestamp.Local().Format("15:04")

	if wire.Type == hub.MessageTypeError.String() {
		return styleError.Italic(true).Render(fmt.Sprintf("%s ! %s", ts, wire.Content))
	}

	return fmt.Sprintf("%s %s: %s", ts, wire.Author, wire.Content)
}
