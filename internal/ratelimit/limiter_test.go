package ratelimit

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestAllowWithinBurst(t *testing.T) {
	l, err := NewLimiter(1, 3)
	if err != nil {
		t.Fatalf("NewLimiter: %v", err)
	}
	for i := 1; i <= 3; i++ {
		if !l.Allow("client") {
			t.Fatalf("request %d denied, want allowed (burst 3)", i)
		}
	}
	if l.Allow("client") {
		t.Error("4th request allowed, want denied")
	}
}

func TestRefillOverTime(t *testing.T) {
	l, _ := NewLimiter(2, 2)
	base := time.Unix(0, 0)
	l.now = func() time.Time { return base }
	if !l.Allow("k") || !l.Allow("k") {
		t.Fatal("failed to drain bucket of capacity 2")
	}
	if l.Allow("k") {
		t.Error("request allowed immediately after draining, want denied")
	}
	base = base.Add(500 * time.Millisecond) // 2 rps * 0.5s = 1 token refilled
	if !l.Allow("k") {
		t.Error("request denied after refill interval, want allowed")
	}
}

func TestPerKeyIsolation(t *testing.T) {
	l, _ := NewLimiter(1, 1)
	if !l.Allow("a") {
		t.Fatal("first request for key a denied")
	}
	if l.Allow("a") {
		t.Error("second request for key a allowed, want denied")
	}
	if !l.Allow("b") {
		t.Error("request for key b denied, want allowed (independent bucket)")
	}
}

func TestPruneIdleBuckets(t *testing.T) {
	l, _ := NewLimiter(1, 1)
	base := time.Unix(0, 0)
	l.now = func() time.Time { return base }
	for i := 0; i < maxBuckets; i++ {
		l.Allow(fmt.Sprintf("old-%d", i))
	}
	if got := l.Len(); got != maxBuckets {
		t.Fatalf("Len = %d, want %d", got, maxBuckets)
	}
	base = base.Add(maxIdle + time.Second)
	l.Allow("new") // triggers pruning because the cap is reached
	if got := l.Len(); got != 1 {
		t.Errorf("Len = %d, want 1 (only the fresh bucket)", got)
	}
}

func TestNewLimiterRejectsInvalidParameters(t *testing.T) {
	for _, tc := range []struct {
		rate     float64
		capacity int
	}{
		{0, 1},
		{-1, 1},
		{1, 0},
		{1, -1},
	} {
		if _, err := NewLimiter(tc.rate, tc.capacity); err == nil {
			t.Errorf("NewLimiter(%v, %d) succeeded, want error", tc.rate, tc.capacity)
		}
	}
}

func TestConcurrentAllow(t *testing.T) {
	l, _ := NewLimiter(1000, 1000)
	const goroutines = 50
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 20; j++ {
				l.Allow("shared")
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := l.Len(); got != 1 {
		t.Errorf("Len = %d, want 1", got)
	}
}
