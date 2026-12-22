package ui

import "charm.land/lipgloss/v2"

// Layout constants.
const (
	layoutSidebarWidth   = 20
	layoutOuterChrome    = 4 // outer rounded border (1 each side) + internal chrome
	layoutHelpBarHeight  = 1
	layoutSidebarDivider = 1 // vertical bar between sidebar and main
	layoutHeaderHeight   = 1 // room name header above the viewport
	layoutInputHeight    = 3 // input box: 1 text row + top/bottom border
	layoutInputPadding   = 2 // horizontal padding inside input
	layoutViewportBorder = 2 // viewport border top + bottom
	layoutTypingLine     = 1 // typing indicator row beneath viewport

	layoutProfileLabelWidth = 14 // label column on the profile page
	layoutProfileInputWidth = 36 // profile fields; a longer bio scrolls inside its field
	layoutMemberRows        = 15 // members listed at once, so the members page fits an 80×24 terminal
)

// Color palette.
var (
	colorFocus   = lipgloss.Color("62")  // active/focused element
	colorMuted   = lipgloss.Color("240") // inactive borders, muted text
	colorSuccess = lipgloss.Color("40")  // connected state
	colorWarning = lipgloss.Color("220") // reconnecting, warnings
	colorError   = lipgloss.Color("196") // errors
)

// Static styles — defined once, not recreated on every render.
var (
	styleError   = lipgloss.NewStyle().Foreground(colorError)
	styleWarning = lipgloss.NewStyle().Foreground(colorWarning)
	styleSuccess = lipgloss.NewStyle().Foreground(colorSuccess)
	styleMuted   = lipgloss.NewStyle().Foreground(colorMuted)
	styleBold    = lipgloss.NewStyle().Bold(true)

	styleTyping   = lipgloss.NewStyle().Foreground(colorMuted).Italic(true).PaddingLeft(1)
	styleHelpKey  = lipgloss.NewStyle().Foreground(colorFocus).Bold(true)
	styleHelpDesc = lipgloss.NewStyle().Foreground(colorMuted)

	styleStateConnected    = lipgloss.NewStyle().Foreground(colorSuccess)
	styleStateConnecting   = lipgloss.NewStyle().Foreground(colorWarning)
	styleStateDisconnected = lipgloss.NewStyle().Foreground(colorError)

	styleModal = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorMuted).
			Padding(1, 2).
			Width(42)
	styleModalTitle = lipgloss.NewStyle().Foreground(colorFocus).Bold(true)
	styleModalHelp  = lipgloss.NewStyle().Foreground(colorMuted)

	stylePage = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorFocus).
			Padding(1, 2)
)
