package ui

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/EwanGreer/chatatui/internal/server/hub"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func say(conn *websocket.Conn, text string) error {
	msg := hub.WireMessage{Type: hub.MessageTypeChat, ID: uuid.Must(uuid.NewV7()).String(), Content: text}
	data, err := msg.Marshal()
	if err != nil {
		return err
	}
	return conn.Write(context.Background(), websocket.MessageText, data)
}

// chatServer serves rooms that send one message of history on join and echo what they receive.
type chatServer struct {
	got    chan string // each message from the client, as "<room> <text>"
	closed chan string // the room of each connection that ended
}

type slowUplink struct {
	net.Listener
	delay time.Duration
}

type slowConn struct {
	net.Conn
	delay time.Duration
}

func (l slowUplink) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	return slowConn{conn, l.delay}, err
}

func (c slowConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	time.Sleep(c.delay)
	return n, err
}

// program runs a Model as Bubble Tea does: each command in its own goroutine, each result through Update.
type program struct {
	t    *testing.T
	m    Model
	msgs chan tea.Msg
}

// startChat returns a program that has joined r1, and the server's end of that connection.
// before, if not nil, runs ahead of each handshake: it can delay it, or refuse it with an HTTP status.
func startChat(t *testing.T, uplink time.Duration, before func(room string) int) (*program, chatServer, *websocket.Conn) {
	t.Helper()
	srv := chatServer{make(chan string, 100), make(chan string, 100)}
	conns := make(chan *websocket.Conn, 100)
	ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		room := strings.TrimPrefix(r.URL.Path, "/ws/")
		if before != nil {
			if status := before(room); status != 0 {
				w.WriteHeader(status)
				return
			}
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = conn.CloseNow() }()
		_ = say(conn, room+" history")
		conns <- conn
		for {
			_, data, err := conn.Read(t.Context())
			if err != nil {
				srv.closed <- room
				return
			}
			srv.got <- room + " " + string(data)
			_ = say(conn, room+" "+string(data))
		}
	}))
	ts.Listener = slowUplink{ts.Listener, uplink}
	ts.Start()
	t.Cleanup(ts.Close)

	p := &program{t: t, m: *NewModel(Config{ServerAddr: ts.URL}), msgs: make(chan tea.Msg)}
	p.send(
		tea.WindowSizeMsg{Width: 100, Height: 40},
		roomsMsg{{ID: "r1", Name: "room 1"}, {ID: "r2", Name: "room 2"}, {ID: "r3", Name: "room 3"}},
	)
	conn := await(p, conns)
	p.until(p.shows("r1 history"))
	return p, srv, conn
}

func (p *program) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil:
		case tea.BatchMsg:
			for _, cmd := range msg {
				p.run(cmd)
			}
		default:
			select {
			case p.msgs <- msg:
			case <-p.t.Context().Done():
			}
		}
	}()
}

func (p *program) send(msgs ...tea.Msg) {
	p.t.Helper()
	for _, msg := range msgs {
		var cmd tea.Cmd
		p.m, cmd = update(p.t, p.m, msg)
		p.run(cmd)
	}
}

// next takes one message from a command and does not give it to Update.
func (p *program) next(timeout <-chan time.Time) (msg tea.Msg) {
	p.t.Helper()
	select {
	case msg = <-p.msgs:
	case <-timeout:
		require.FailNow(p.t, "timed out", "room %q, state %d, error %v, messages %q", p.m.connectedTo, p.m.state, p.m.err, p.contents())
	}
	return msg
}

func (p *program) until(ok func() bool) {
	p.t.Helper()
	for timeout := time.After(5 * time.Second); !ok(); {
		p.send(p.next(timeout))
	}
}

// await runs the program until ch delivers.
func await[T any](p *program, ch <-chan T) (v T) {
	p.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case v = <-ch:
			return v
		case msg := <-p.msgs:
			p.send(msg)
		case <-timeout:
			require.FailNow(p.t, "timed out waiting for the server", "room %q, state %d, error %v", p.m.connectedTo, p.m.state, p.m.err)
		}
	}
}

func (p *program) contents() (contents []string) {
	for _, msg := range p.m.messages {
		contents = append(contents, msg.Content)
	}
	return contents
}

func (p *program) shows(content string) func() bool {
	return func() bool { return slices.Contains(p.contents(), content) }
}

func drain(ch <-chan string) (values []string) {
	for len(ch) > 0 {
		values = append(values, <-ch)
	}
	return values
}

func TestSwitchRoom_WhileTheOldRoomIsBusy(t *testing.T) {
	dialed := make(chan string, 100)
	// The slow uplink makes a close take long enough for more messages of r1 to arrive during it.
	p, srv, r1 := startChat(t, 20*time.Millisecond, func(room string) int {
		dialed <- room
		if room == "r2" {
			time.Sleep(50 * time.Millisecond)
		}
		return 0
	})
	// Makes a wrong reconnect happen at once, so that the test sees it.
	p.m.reconnectDelay = time.Millisecond
	go func() {
		for say(r1, "r1 busy") == nil {
			time.Sleep(time.Millisecond)
		}
	}()
	p.until(p.shows("r1 busy"))
	news := p.next(time.After(5 * time.Second)) // kept, to arrive once more when the user is in r2
	p.send(news)

	enter := tea.KeyMsg{Type: tea.KeyEnter}
	p.send(tea.KeyMsg{Type: tea.KeyEsc}, runes("j"), enter)
	p.until(p.shows("r2 history"))
	p.send(runes("hello"), enter)

	assert.Equal(t, "r2 hello", await(p, srv.got))
	p.until(p.shows("r2 hello"))
	assert.Equal(t, "r2", p.m.connectedTo)
	assert.Equal(t, connStateConnected, p.m.state)
	assert.Equal(t, []string{"r2 history", "r2 hello"}, p.contents())
	assert.Equal(t, []string{"r1", "r2"}, drain(dialed), "no reconnect")

	p.send(news)
	assert.Equal(t, []string{"r2 history", "r2 hello"}, p.contents(), "late news of r1 changes nothing")
}

func TestSwitchRoom_DropsALateConnection(t *testing.T) {
	asked, answer := make(chan struct{}, 1), make(chan struct{})
	p, srv, _ := startChat(t, 0, func(room string) int {
		if room == "r2" {
			asked <- struct{}{}
			select {
			case <-answer:
			case <-t.Context().Done():
			}
		}
		return 0
	})

	esc, enter := tea.KeyMsg{Type: tea.KeyEsc}, tea.KeyMsg{Type: tea.KeyEnter}
	p.send(esc, runes("j"), enter)
	await(p, asked)
	p.send(esc, runes("j"), enter)
	p.until(p.shows("r3 history"))
	close(answer)
	for await(p, srv.closed) != "r2" {
		// r1 closed first, when the user left it.
	}
	p.send(runes("hello"), enter)

	assert.Equal(t, "r3 hello", await(p, srv.got))
	p.until(p.shows("r3 hello"))
	assert.Equal(t, "r3", p.m.connectedTo)
	assert.Equal(t, []string{"r3 history", "r3 hello"}, p.contents())

	// Two saves on the profile page rejoin the room twice. The older connection opens first, and must not stay.
	m, first := update(t, p.m, profileSavedMsg{})
	m, second := update(t, m, profileSavedMsg{})
	p.m = m
	older, newer := first(), second()
	p.send(older, newer)
	assert.Same(t, newer.(connectedMsg).conn, p.m.conn)
	assert.Equal(t, "r3", await(p, srv.closed)) // the connection from before the saves
	assert.Equal(t, "r3", await(p, srv.closed)) // the older of the two new ones
}

func TestLostConnection_ReconnectsOnceAndKeepsTheDraft(t *testing.T) {
	p, srv, r1 := startChat(t, 0, nil)

	// A request that fails is not a lost connection.
	conn := p.m.conn
	m, cmd := update(t, p.m, errMsg(errors.New("boom")))
	p.m = m
	assert.Nil(t, cmd, "no reconnect")
	assert.Same(t, conn, p.m.conn)
	assert.Equal(t, connStateConnected, p.m.state)
	assert.Contains(t, ansi.Strip(p.m.View()), "boom")

	p.m.reconnectDelay = time.Millisecond
	require.NoError(t, r1.CloseNow())
	lost := p.next(time.After(5 * time.Second))
	m, tick := update(t, p.m, lost)
	p.m = m
	require.NotNil(t, tick)
	assert.Equal(t, connStateConnecting, p.m.state)

	enter := tea.KeyMsg{Type: tea.KeyEnter}
	p.send(runes("important"), enter)
	assert.Equal(t, "important", p.m.input.Value(), "with no connection the text stays in the box")

	retry := tick()
	addr := p.m.config.ServerAddr
	p.m.config.ServerAddr = "127.0.0.1:0" // a network failure: nothing can listen on port 0
	m, dial := update(t, p.m, retry)
	assert.Len(t, m.messages, 1, "the same room keeps its messages until the history is back")
	m, tick = update(t, m, dial())
	assert.EqualError(t, m.err, "boom", "the error of the room refresh stays")

	m.config.ServerAddr = addr
	m, dial = update(t, m, tick())
	p.m = m
	p.send(dial())
	assert.Equal(t, connStateConnected, p.m.state)
	assert.NoError(t, p.m.err)
	_, cmd = update(t, p.m, retry)
	assert.Nil(t, cmd, "a retry from an older dial does nothing")
	p.send(lost)
	require.Equal(t, connStateConnected, p.m.state, "an old loss leaves the new connection alone")

	p.send(enter)
	assert.Empty(t, p.m.input.Value())
	assert.Equal(t, "r1 important", await(p, srv.got))
}

func TestFailedDial_ShowsReasonAndRetriesTheNewRoom(t *testing.T) {
	dialed := make(chan string, 100)
	p, _, _ := startChat(t, 0, func(room string) int {
		dialed <- room
		if room == "r2" {
			return http.StatusNotFound
		}
		return 0
	})
	p.m.reconnectDelay = time.Millisecond
	p.m.err = errors.New("an error about r1")

	// From here the test runs each command itself.
	m, _ := update(t, p.m, typingMsg("alice"))
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	m, _ = update(t, m, runes("j"))
	m, dial := update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	assert.Equal(t, "r2", m.connectedTo)
	assert.NoError(t, m.err)
	assert.Empty(t, m.typingUsers)
	assert.NotContains(t, ansi.Strip(m.View()), "r1 history", "the old room's messages go before the new room answers")

	m, tick := update(t, m, dial())
	assert.EqualError(t, m.err, "server returned 404")
	assert.Contains(t, ansi.Strip(m.View()), "404")

	retry := tick()
	m, dial = update(t, m, retry)
	m, _ = update(t, m, dial())
	_, cmd := update(t, m, retry)
	assert.Nil(t, cmd, "a retry from an older dial does nothing")
	assert.Equal(t, []string{"r1", "r2", "r2"}, drain(dialed))
}
