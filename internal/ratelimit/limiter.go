// Package ratelimit implements a per-client token bucket rate limiter.
package ratelimit

import (
	"fmt"
	"math"
	"sync"
	"time"
)

const (
	// maxBuckets caps the number of tracked clients. When the cap is hit,
	// buckets idle longer than maxIdle are pruned to bound memory usage.
	maxBuckets = 8192
	maxIdle    = 10 * time.Minute
)

// Limiter hands out tokens per client key using the token bucket algorithm.
// It is safe for concurrent use.
type Limiter struct {
	mu       sync.Mutex
	buckets  map[string]*bucket
	rate     float64 // tokens refilled per second
	capacity float64 // maximum tokens per bucket
	now      func() time.Time
}

type bucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

// NewLimiter creates a limiter that refills rate tokens per second with the
// given burst capacity. Both must be positive.
func NewLimiter(rate float64, capacity int) (*Limiter, error) {
	if rate <= 0 {
		return nil, fmt.Errorf("ratelimit: rate must be > 0, got %v", rate)
	}
	if capacity <= 0 {
		return nil, fmt.Errorf("ratelimit: capacity must be > 0, got %d", capacity)
	}
	return &Limiter{
		buckets:  make(map[string]*bucket),
		rate:     rate,
		capacity: float64(capacity),
		now:      time.Now,
	}, nil
}

// Allow consumes one token for key and reports whether the request fits.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= maxBuckets {
			l.pruneLocked(now)
		}
		b = &bucket{tokens: l.capacity, lastRefill: now, lastSeen: now}
		l.buckets[key] = b
	}
	b.refill(l.rate, l.capacity, now)
	b.lastSeen = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Len reports the number of tracked buckets.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

func (b *bucket) refill(rate, capacity float64, now time.Time) {
	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed <= 0 {
		return
	}
	b.tokens = math.Min(capacity, b.tokens+elapsed*rate)
	b.lastRefill = now
}

// pruneLocked removes buckets idle longer than maxIdle.
func (l *Limiter) pruneLocked(now time.Time) {
	for key, b := range l.buckets {
		if now.Sub(b.lastSeen) > maxIdle {
			delete(l.buckets, key)
		}
	}
}
