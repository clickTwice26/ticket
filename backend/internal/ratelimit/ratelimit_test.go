package ratelimit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"kachim/backend/internal/redisx"
)

func redisURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("TEST_REDIS_URL")
	if u == "" {
		t.Fatal("TEST_REDIS_URL is not set; run tests with `make go-test`")
	}
	return u
}

func uniquePrefix() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "rltest:" + hex.EncodeToString(b) + ":"
}

func TestAllowEnforcesWindowAndResets(t *testing.T) {
	ctx := context.Background()
	rdb, err := redisx.Open(redisURL(t))
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()

	// Nil limiter allows everything.
	var nilLimiter *Limiter
	if ok, _, err := nilLimiter.Allow(ctx, "k", 1, time.Second); !ok || err != nil {
		t.Fatalf("nil limiter: ok=%v err=%v", ok, err)
	}

	lim := New(rdb, uniquePrefix())
	for i := range 3 {
		ok, _, err := lim.Allow(ctx, "ip:1.2.3.4", 3, 200*time.Millisecond)
		if err != nil || !ok {
			t.Fatalf("hit %d: ok=%v err=%v", i+1, ok, err)
		}
	}
	ok, retryAfter, err := lim.Allow(ctx, "ip:1.2.3.4", 3, 200*time.Millisecond)
	if err != nil || ok || retryAfter < time.Second {
		t.Fatalf("4th hit: ok=%v retryAfter=%v err=%v", ok, retryAfter, err)
	}

	// Wait for the window to expire and verify the counter resets.
	time.Sleep(250 * time.Millisecond)
	if ok, _, err := lim.Allow(ctx, "ip:1.2.3.4", 3, 200*time.Millisecond); err != nil || !ok {
		t.Fatalf("after reset: ok=%v err=%v", ok, err)
	}
}

func TestAllowReturnsRedisErrorWhenUnavailable(t *testing.T) {
	rdb, err := redisx.Open("redis://127.0.0.1:1/0")
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	lim := New(rdb, uniquePrefix())
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if ok, _, err := lim.Allow(ctx, "k", 1, time.Second); ok || err == nil {
		t.Fatalf("expected error from unreachable redis: ok=%v err=%v", ok, err)
	}
}
