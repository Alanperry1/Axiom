package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type bucket struct {
	limiter *rate.Limiter
	last    time.Time
}

type Limiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	nextSweep time.Time
	rate      rate.Limit
	burst     int
}

func New(r float64, b int) *Limiter {
	return &Limiter{buckets: make(map[string]*bucket), rate: rate.Limit(r), burst: b}
}

func (l *Limiter) Configure(r float64, b int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.rate == rate.Limit(r) && l.burst == b {
		return
	}
	l.rate = rate.Limit(r)
	l.burst = b
	now := time.Now()
	for _, v := range l.buckets {
		v.limiter.SetLimitAt(now, l.rate)
		v.limiter.SetBurstAt(now, b)
	}
}

func (l *Limiter) Allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.nextSweep) {
		for k, v := range l.buckets {
			if now.Sub(v.last) > 5*time.Minute && v.limiter.TokensAt(now) >= float64(l.burst) {
				delete(l.buckets, k)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}
	v := l.buckets[ip]
	if v == nil {
		v = &bucket{limiter: rate.NewLimiter(l.rate, l.burst)}
		l.buckets[ip] = v
	}
	v.last = now
	return v.limiter.AllowN(now, 1)
}
