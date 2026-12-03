package ratelimit_test

import (
	"axiom/internal/ratelimit"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestConcurrentBudgetAndRefill(t *testing.T) {
	now := time.Now()
	lim := ratelimit.New(2, 5)
	var passed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if lim.Allow("peer", now) {
				passed.Add(1)
			}
		}()
	}
	wg.Wait()
	if passed.Load() != 5 {
		t.Fatalf("burst allowed %d", passed.Load())
	}
	if !lim.Allow("other", now) {
		t.Fatal("buckets shared across sources")
	}
	if lim.Allow("peer", now.Add(400*time.Millisecond)) || !lim.Allow("peer", now.Add(500*time.Millisecond)) {
		t.Fatal("wrong token refill")
	}
}
