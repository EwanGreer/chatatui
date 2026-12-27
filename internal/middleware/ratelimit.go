package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

type RateLimiter struct {
	client     *redis.Client
	maxReqs    int64
	windowSecs int
}

func NewRateLimiter(redisURL string, maxReqs, windowSecs int) (*RateLimiter, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("invalid redis url: %w", err)
	}

	client := redis.NewClient(opts)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis connection failed: %w", err)
	}

	return &RateLimiter{
		client:     client,
		maxReqs:    int64(maxReqs),
		windowSecs: windowSecs,
	}, nil
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := UserFromContext(r.Context())
		if user == nil {
			next.ServeHTTP(w, r)
			return
		}

		key := "ratelimit:user:" + user.ID.String()

		allowed, err := rl.isAllowed(r.Context(), key)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "rate limit check failed")
			return
		}

		if !allowed {
			w.Header().Set("Retry-After", fmt.Sprintf("%d", rl.windowSecs))
			writeJSONError(w, http.StatusTooManyRequests, "RATE_LIMITED", "rate limit exceeded")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (rl *RateLimiter) isAllowed(ctx context.Context, key string) (bool, error) {
	// One transaction: a request that stops between two separate commands leaves a count that never ends and
	// blocks the user. NX keeps the end time of a running window, and repairs a count that has no end time.
	tx := rl.client.TxPipeline()
	count := tx.Incr(ctx, key)
	tx.ExpireNX(ctx, key, time.Duration(rl.windowSecs)*time.Second)
	if _, err := tx.Exec(ctx); err != nil {
		return false, err
	}

	return count.Val() <= rl.maxReqs, nil
}
