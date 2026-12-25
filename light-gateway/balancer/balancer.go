package balancer

import (
	"sync"

	"light-gateway/config"
)

type WeightedRoundRobin struct {
	mu    sync.Mutex
	index int
	cw    int
}

func NewWeightedRoundRobin() *WeightedRoundRobin {
	return &WeightedRoundRobin{}
}

func (w *WeightedRoundRobin) Pick(backends []config.BackendConfig) (config.BackendConfig, bool) {
	if len(backends) == 0 {
		return config.BackendConfig{}, false
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	maxWeight := 0
	gcdWeight := 0
	for _, b := range backends {
		wt := b.Weight
		if wt <= 0 {
			wt = 1
		}
		if wt > maxWeight {
			maxWeight = wt
		}
		gcdWeight = gcd(gcdWeight, wt)
	}
	if gcdWeight == 0 {
		gcdWeight = 1
	}

	n := len(backends)
	for {
		w.index = (w.index + 1) % n
		if w.index == 0 {
			w.cw -= gcdWeight
			if w.cw <= 0 {
				w.cw = maxWeight
			}
		}
		wt := backends[w.index].Weight
		if wt <= 0 {
			wt = 1
		}
		if wt >= w.cw {
			return backends[w.index], true
		}
	}
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
