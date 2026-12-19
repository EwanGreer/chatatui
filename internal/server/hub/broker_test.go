package hub

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestRedisBroker_SlowSubscriberLosesNoMessages(t *testing.T) {
	ctx := context.Background()
	ctr, err := testcontainers.Run(ctx, "redis:7-alpine",
		testcontainers.WithExposedPorts("6379/tcp"),
		testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err)
	addr, err := ctr.Endpoint(ctx, "")
	require.NoError(t, err)

	client := redis.NewClient(&redis.Options{Addr: addr})
	t.Cleanup(func() { _ = client.Close() })
	broker := NewRedisBroker(client)

	roomID := uuid.New()
	ch, unsubscribe, err := broker.Subscribe(ctx, roomID)
	require.NoError(t, err)
	t.Cleanup(unsubscribe)

	const total = 150 // more than the subscriber channel holds
	for i := range total {
		require.NoError(t, broker.Publish(ctx, roomID, []byte(fmt.Sprint(i))))
	}
	require.Eventually(t, func() bool { return len(ch) == cap(ch) }, 2*time.Second, 10*time.Millisecond)

	for i := range total {
		select {
		case msg := <-ch:
			require.Equal(t, fmt.Sprint(i), string(msg))
		case <-time.After(2 * time.Second):
			t.Fatalf("received %d of %d messages", i, total)
		}
	}
}
