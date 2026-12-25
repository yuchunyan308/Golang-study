package config

import (
	"os"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

type BackendConfig struct {
	URL    string `yaml:"url"`
	Weight int    `yaml:"weight"`
}

type RouteConfig struct {
	Path        string          `yaml:"path"`
	StripPrefix string          `yaml:"strip_prefix"`
	Timeout     time.Duration   `yaml:"timeout"`
	AuthMode    string          `yaml:"auth_mode"`
	LBStrategy  string          `yaml:"lb_strategy"`
	Backends    []BackendConfig `yaml:"backends"`
}

type ServerConfig struct {
	Addr            string        `yaml:"addr"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

type AuthConfig struct {
	JWTSecret string            `yaml:"jwt_secret"`
	APIKeys   map[string]string `yaml:"api_keys"`
}

type RateLimitConfig struct {
	IPRPS     float64 `yaml:"ip_rps"`
	IPBurst   int     `yaml:"ip_burst"`
	UserRPS   float64 `yaml:"user_rps"`
	UserBurst int     `yaml:"user_burst"`
}

type CircuitBreakerConfig struct {
	FailureThreshold int           `yaml:"failure_threshold"`
	OpenTimeout      time.Duration `yaml:"open_timeout"`
	HalfOpenMaxReq   int           `yaml:"half_open_max_req"`
}

type GatewayConfig struct {
	Server         ServerConfig         `yaml:"server"`
	Auth           AuthConfig           `yaml:"auth"`
	RateLimit      RateLimitConfig      `yaml:"rate_limit"`
	CircuitBreaker CircuitBreakerConfig `yaml:"circuit_breaker"`
	Routes         []RouteConfig        `yaml:"routes"`
}

type Manager struct {
	mu   sync.RWMutex
	path string
	cfg  *GatewayConfig
}

func NewManager(path string) (*Manager, error) {
	m := &Manager{path: path}
	if err := m.Reload(); err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) Reload() error {
	data, err := os.ReadFile(m.path)
	if err != nil {
		return err
	}
	var next GatewayConfig
	if err := yaml.Unmarshal(data, &next); err != nil {
		return err
	}
	if next.Server.Addr == "" {
		next.Server.Addr = ":8080"
	}
	if next.Server.ShutdownTimeout == 0 {
		next.Server.ShutdownTimeout = 10 * time.Second
	}

	m.mu.Lock()
	m.cfg = &next
	m.mu.Unlock()
	return nil
}

func (m *Manager) Get() *GatewayConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.cfg
}
