package ui

import (
	"cmp"
	"context"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/EwanGreer/chatatui/internal/limits"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	lipglossv1 "github.com/charmbracelet/lipgloss"
	"github.com/coder/websocket"
)

const typingUserTTL = 4 * time.Second

type focus int

const (
	focusRooms focus = iota
	focusInput
	focusCreateRoom
	focusProfile
	focusMembers
)

type connState int

const (
	connStateDisconnected connState = iota
	connStateConnecting
	connStateConnected
)

type Room struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Config struct {
	ServerAddr string
	APIKey     string
}

type Model struct {
	config          Config
	viewport        viewport.Model
	input           textinput.Model
	createRoomInput textinput.Model
	rooms           []Room
	messages        []incomingMsg
	focus           focus
	width           int
	height          int
	ready           bool
	roomIndex       int
	err             error
	conn            *websocket.Conn
	connectedTo     string
	dial            int // the number of the latest dial; Update drops what an older one reports
	state           connState
	reconnectDelay  time.Duration
	typingUsers     map[string]time.Time
	lastTypingSent  time.Time
	profile         map[string]string
	profileInputs   []textinput.Model
	profileIndex    int
	profileStatus   string
	members         []map[string]string // nil until the server answers
	memberIndex     int
	memberRoom      Room
	presence        map[string]string // by user name, from the members page's stream
	stopPresence    context.CancelFunc
	location        *time.Location
}

var profileFields = []struct {
	key, label, placeholder string
	limit                   int
}{
	{"display_name", "Display name", "", limits.MaxDisplayNameLength},
	{"pronouns", "Pronouns", "they/them", limits.MaxPronounsLength},
	{"color", "Name color", "#ff8800", len("#ff8800")},
	{"status_text", "Status", "In a meeting", limits.MaxStatusTextLength},
	{"bio", "Bio", "", limits.MaxBioLength},
	{"timezone", "Timezone", "Europe/London", limits.MaxTimezoneLength},
}

type (
	roomsMsg     []Room
	errMsg       error
	connectedMsg struct {
		dial int
		conn *websocket.Conn
	}
	// What one connection reports, so that Update can drop news from a room that the user has left.
	connMsg struct {
		dial int
		msg  tea.Msg // nil: the dial failed or the connection is lost
		err  error
	}
	roomCreatedMsg  Room
	tickMsg         time.Time
	reconnectMsg    int
	profileMsg      map[string]string
	profileSavedMsg map[string]string
	membersMsg      []map[string]string
	presenceMsg     struct {
		changed map[string]string
		next    tea.Cmd // waits for the next change on the same stream
	}
	// A struct, not an error type: the errMsg case in Update's type switch matches every error.
	profileErrMsg struct{ err error }
)

// Formatted when drawn, not when received, so a new timezone also changes the times already on screen.
type incomingMsg struct {
	wireMessage
	raw string // a frame that is not JSON, shown as it is
}

type typingMsg string // the name chat shows for the person who is typing

type wireMessage struct {
	Type        string    `json:"type"`
	ID          string    `json:"id"`
	Author      string    `json:"author"`
	DisplayName string    `json:"display_name"`
	Color       string    `json:"color"`
	Content     string    `json:"content"`
	Timestamp   time.Time `json:"timestamp"`
}

func (w wireMessage) name() string {
	return cmp.Or(clean(w.DisplayName), clean(w.Author))
}

func NewModel(cfg Config) *Model {
	ti := textinput.New()
	ti.Placeholder = "Type a message..."
	ti.CharLimit = limits.MaxMessageLength
	ti.Focus()

	createInput := textinput.New()
	createInput.Placeholder = "Enter room name..."
	createInput.CharLimit = limits.MaxRoomNameLength
	// Bubbles v0.21 takes a Lip Gloss v1 style here; use styleBold again when Bubbles moves to v2.
	createInput.PromptStyle = lipglossv1.NewStyle().Bold(true)
	// Fill the modal's inner width; the cursor takes one more cell after the text.
	createInput.Width = styleModal.GetWidth() - styleModal.GetHorizontalFrameSize() - lipgloss.Width(createInput.Prompt) - 1

	profileInputs := make([]textinput.Model, len(profileFields))
	for i, f := range profileFields {
		profileInputs[i] = textinput.New()
		profileInputs[i].Placeholder = f.placeholder
		profileInputs[i].CharLimit = f.limit
		profileInputs[i].Width = layoutProfileInputWidth
	}

	return &Model{
		config:          cfg,
		input:           ti,
		createRoomInput: createInput,
		profileInputs:   profileInputs,
		rooms:           []Room{},
		messages:        []incomingMsg{},
		focus:           focusInput,
		reconnectDelay:  time.Second,
		typingUsers:     make(map[string]time.Time),
		location:        time.Local,
	}
}

func (c Config) httpURL(path string) string {
	base := c.ServerAddr
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	return base + path
}

func (c Config) wsURL(path string) string {
	base := c.ServerAddr
	switch {
	case strings.HasPrefix(base, "https://"):
		base = "wss://" + strings.TrimPrefix(base, "https://")
	case strings.HasPrefix(base, "http://"):
		base = "ws://" + strings.TrimPrefix(base, "http://")
	default:
		base = "ws://" + base
	}
	return base + path
}
