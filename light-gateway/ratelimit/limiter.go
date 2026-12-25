package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type entry struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

type KeyedLimiter struct {
	mu      sync.Mutex
	entries map[string]*entry
	rps     rate.Limit
	burst   int
	ttl     time.Duration
}

func NewKeyedLimiter(rps float64, burst int, ttl time.Duration) *KeyedLimiter {
	kl := &KeyedLimiter{
		entries: make(map[string]*entry),
		rps:     rate.Limit(rps),
		burst:   burst,
		ttl:     ttl,
	}
	go kl.cleanupLoop()
	return kl
}

func (kl *KeyedLimiter) UpdateConfig(rps float64, burst int) {
	kl.mu.Lock()
	defer kl.mu.Unlock()
	kl.rps = rate.Limit(rps)
	kl.burst = burst
	for _, e := range kl.entries {
		e.limiter.SetLimit(kl.rps)
		e.limiter.SetBurst(kl.burst)
	}
}

func (kl *KeyedLimiter) Allow(key string) bool {
	if kl.rps <= 0 {
		return true
	}
	kl.mu.Lock()
	e, ok := kl.entries[key]
	if !ok {
		e = &entry{
			limiter:  rate.NewLimiter(kl.rps, kl.burst),
			lastSeen: time.Now(),
		}
		kl.entries[key] = e
	} else {
		e.lastSeen = time.Now()
	}
	kl.mu.Unlock()
	return e.limiter.Allow()
}

func (kl *KeyedLimiter) cleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		kl.mu.Lock()
		for k, e := range kl.entries {
			if now.Sub(e.lastSeen) > kl.ttl {
				delete(kl.entries, k)
			}
		}
		kl.mu.Unlock()
	}
}
