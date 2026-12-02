// Package ratelimit implements fixed-window request rate limiting backed by
// Redis. Every limit is enforced atomically via a Lua script so concurrent API
// instances share one counter per key.
package ratelimit

import (
	"context"
	"math"
	"time"

	"github.com/redis/go-redis/v9"
)

var allowScript = redis.NewScript(`
local n = redis.call('INCR', KEYS[1])
if n == 1 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
local ttl = redis.call('PTTL', KEYS[1])
if ttl < 0 then
	redis.call('PEXPIRE', KEYS[1], ARGV[1])
	ttl = tonumber(ARGV[1])
end
return {n, ttl}
`)

// Limiter tracks per-key request counts in Redis. A nil Limiter or nil Client
// allows every request.
type Limiter struct {
	Client *redis.Client
	Prefix string
}

// New returns a Limiter storing keys under prefix.
func New(client *redis.Client, prefix string) *Limiter {
	return &Limiter{Client: client, Prefix: prefix}
}

// Allow consumes one unit for key in a window of length window with cap limit.
// When allowed is false, retryAfter is the remaining window duration (at least
// 1 second).
func (l *Limiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, retryAfter time.Duration, err error) {
	if l == nil || l.Client == nil {
		return true, 0, nil
	}
	res, err := allowScript.Run(ctx, l.Client, []string{l.Prefix + key}, window.Milliseconds()).Int64Slice()
	if err != nil {
		return false, 0, err
	}
	ttl := time.Duration(math.Max(float64(res[1]), 1000)) * time.Millisecond
	return res[0] <= int64(limit), ttl, nil
}
