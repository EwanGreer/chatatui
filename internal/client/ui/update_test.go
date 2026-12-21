package ui

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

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
