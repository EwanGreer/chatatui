package ui

import (
	"cmp"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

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
	if m.focus == focusMembers {
		view = m.renderMembersPage()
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
		name := clean(room.Name)
		if i == m.roomIndex {
			name = "> " + name
		} else {
			name = "  " + name
		}
		roomList += name + "\n"
	}

	if m.err != nil {
		// A long list under the error would push the top of the screen, and the error with it, out of view.
		style = style.MaxHeight(innerHeight)
		roomList = styleError.Render("Error: "+clean(m.err.Error())) + "\n\n" + roomList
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
				title = clean(room.Name)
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
		content.WriteString(lipgloss.Wrap(m.formatMessage(msg), m.viewport.Width, ""))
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
	bgW, bgH := lipgloss.Size(bg)
	w, h := lipgloss.Size(fg)
	return lipgloss.NewCanvas(bgW, bgH).Compose(lipgloss.NewCompositor(
		lipgloss.NewLayer(styleMuted.Render(ansi.Strip(bg))),
		lipgloss.NewLayer(fg).X(max((bgW-w)/2, 0)).Y(max((bgH-h)/2, 0)).Z(1),
	)).Render()
}

func (m Model) renderProfilePage() string {
	rows := []string{styleModalTitle.Render("Your Profile"), m.profileSummary(m.profile, m.config.APIKey), ""}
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

	page := stylePage.Width(62).Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, page)
}

// docs/TUI-PRD.md U-14 asks for these three items on the profile page. Give no key for another user's profile.
func (m Model) profileSummary(p map[string]string, key string) string {
	if p == nil {
		return styleMuted.Render("Loading...")
	}
	parts := []string{"@" + clean(p["name"])}
	if joined, err := time.Parse(time.RFC3339, p["created_at"]); err == nil {
		parts = append(parts, "joined "+joined.In(m.location).Format("2 Jan 2006"))
	}
	if len(key) > 8 {
		parts = append(parts, "key "+key[:4]+"…"+key[len(key)-4:])
	}
	return styleMuted.Render(strings.Join(parts, " · "))
}

func (m Model) renderMembersPage() string {
	var list []string
	switch {
	case m.members == nil:
		list = append(list, styleMuted.Render("Loading..."))
	case len(m.members) == 0:
		list = append(list, styleMuted.Render("(no members)"))
	}
	// Scroll the list only as far as it takes to keep the chosen member in view.
	start := max(m.memberIndex-layoutMemberRows+1, 0)
	for i, p := range m.members[start:min(start+layoutMemberRows, len(m.members))] {
		prefix := "  "
		if start+i == m.memberIndex {
			prefix = "> "
		}
		// The dot changes shape and not only colour, so presence also shows with NO_COLOR and to colour-blind users.
		// The list has presence from when it was loaded; the stream keeps it current.
		if cmp.Or(m.presence[p["name"]], p["presence"]) == "online" {
			prefix += styleSuccess.Render("●") + " "
		} else {
			prefix += styleMuted.Render("○") + " "
		}
		name := ansi.Truncate(cmp.Or(clean(p["display_name"]), clean(p["name"])), layoutSidebarWidth-lipgloss.Width(prefix), "…")
		list = append(list, prefix+lipgloss.NewStyle().Foreground(lipgloss.Color(p["color"])).Render(name))
	}

	var detail []string
	if m.memberIndex < len(m.members) {
		p := m.members[m.memberIndex]
		detail = append(detail, m.profileSummary(p, ""), "")
		for _, f := range profileFields {
			detail = append(detail, lipgloss.JoinHorizontal(lipgloss.Top,
				styleMuted.Width(layoutProfileLabelWidth).Render(f.label),
				lipgloss.NewStyle().Width(layoutProfileInputWidth).Render(clean(p[f.key])),
			))
		}
	}

	// Both columns have a fixed width, so the page does not change size when the list loads or the choice moves.
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(layoutSidebarWidth).MarginRight(2).Render(strings.Join(list, "\n")),
		lipgloss.NewStyle().Width(layoutProfileLabelWidth+layoutProfileInputWidth).Render(strings.Join(detail, "\n")),
	)
	page := stylePage.Render(lipgloss.JoinVertical(lipgloss.Left,
		styleModalTitle.Render("Members of "+clean(m.memberRoom.Name)), "", body, "",
		m.profileStatus, styleModalHelp.Render("↑/↓ to choose, Esc to go back"),
	))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, page)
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
		{"tab", "switch panel"},
		{"pgup/pgdn", "scroll"},
		{"j/k", "navigate"},
		{"n", "new room"},
		{"p", "profile"},
		{"m", "members"},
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

// Server text can hold control characters, which command the terminal or fake a second message.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func (m Model) sidebarWidth() int {
	return layoutSidebarWidth
}

func (m Model) formatMessage(msg incomingMsg) string {
	if msg.raw != "" {
		return clean(msg.raw)
	}

	ts := msg.Timestamp.In(m.location).Format("15:04")

	if msg.Type == hub.MessageTypeError.String() {
		return styleError.Italic(true).Render(fmt.Sprintf("%s ! %s", ts, clean(msg.Content)))
	}

	name := lipgloss.NewStyle().Foreground(lipgloss.Color(msg.Color)).Render(msg.name())
	return fmt.Sprintf("%s %s: %s", ts, name, clean(msg.Content))
}
