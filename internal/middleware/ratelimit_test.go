package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EwanGreer/chatatui/internal/repository"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// fakeRedis answers a transaction without a network, and keeps the commands that it got.
type fakeRedis struct {
	count int64
	err   error
	got   [][]any
}

func (f *fakeRedis) DialHook(next redis.DialHook) redis.DialHook          { return next }
func (f *fakeRedis) ProcessHook(next redis.ProcessHook) redis.ProcessHook { return next }
func (f *fakeRedis) ProcessPipelineHook(redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(_ context.Context, cmds []redis.Cmder) error {
		for _, cmd := range cmds {
			f.got = append(f.got, cmd.Args())
			if incr, ok := cmd.(*redis.IntCmd); ok {
				incr.SetVal(f.count)
			}
		}
		return f.err
	}
}

func TestRateLimiter(t *testing.T) {
	user := &repository.User{BaseModel: repository.BaseModel{ID: uuid.New()}}
	key := "ratelimit:user:" + user.ID.String()
	// The end time must be in the same transaction as the count: a count without one blocks the user for good.
	transaction := [][]any{{"multi"}, {"incr", key}, {"expire", key, int64(60), "NX"}, {"exec"}}
	tests := []struct {
		name   string
		user   *repository.User
		redis  fakeRedis
		status int
		sent   [][]any
	}{
		{"no user", nil, fakeRedis{count: 11}, http.StatusNoContent, nil},
		{"at the limit", user, fakeRedis{count: 10}, http.StatusNoContent, transaction},
		{"over the limit", user, fakeRedis{count: 11}, http.StatusTooManyRequests, transaction},
		{"redis fails", user, fakeRedis{err: errors.New("redis unavailable")}, http.StatusInternalServerError, transaction},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rl := &RateLimiter{client: redis.NewClient(&redis.Options{}), maxReqs: 10, windowSecs: 60}
			rl.client.AddHook(&tt.redis)
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.user != nil {
				r = r.WithContext(context.WithValue(r.Context(), userContextKey, tt.user))
			}
			w := httptest.NewRecorder()

			rl.Middleware(next).ServeHTTP(w, r)

			assert.Equal(t, tt.status, w.Code)
			assert.Equal(t, tt.sent, tt.redis.got)
			if tt.status == http.StatusTooManyRequests {
				assert.Equal(t, "60", w.Header().Get("Retry-After"))
			}
		})
	}
}
