package breaker

import (
	"errors"
	"sync"
	"time"

	"light-gateway/config"
)

type State int

const (
	StateClosed State = iota
	StateOpen
	StateHalfOpen
)

var ErrCircuitOpen = errors.New("circuit breaker is open")

type CircuitBreaker struct {
	mu             sync.Mutex
	cfg            config.CircuitBreakerConfig
	state          State
	failures       int
	halfOpenInFlig int
	openedAt       time.Time
}

func New(cfg config.CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		cfg:   cfg,
		state: StateClosed,
	}
}

func (cb *CircuitBreaker) UpdateConfig(cfg config.CircuitBreakerConfig) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	cb.cfg = cfg
}

func (cb *CircuitBreaker) Allow() error {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return nil
	case StateOpen:
		if time.Since(cb.openedAt) >= cb.cfg.OpenTimeout {
			cb.state = StateHalfOpen
			cb.halfOpenInFlig = 1
			return nil
		}
		return ErrCircuitOpen
	case StateHalfOpen:
		maxReq := cb.cfg.HalfOpenMaxReq
		if maxReq <= 0 {
			maxReq = 1
		}
		if cb.halfOpenInFlig >= maxReq {
			return ErrCircuitOpen
		}
		cb.halfOpenInFlig++
		return nil
	default:
		return nil
	}
}

func (cb *CircuitBreaker) Record(success bool) {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	if success {
		cb.failures = 0
		if cb.state == StateHalfOpen {
			cb.state = StateClosed
			cb.halfOpenInFlig = 0
		}
		return
	}

	cb.failures++
	threshold := cb.cfg.FailureThreshold
	if threshold <= 0 {
		threshold = 5
	}
	if cb.state == StateHalfOpen || cb.failures >= threshold {
		cb.state = StateOpen
		cb.openedAt = time.Now()
		cb.halfOpenInFlig = 0
	}
}
