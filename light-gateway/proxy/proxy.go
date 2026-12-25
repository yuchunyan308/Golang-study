package proxy

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"light-gateway/balancer"
	"light-gateway/breaker"
	"light-gateway/config"
	"light-gateway/middleware"
	"light-gateway/ratelimit"
	"light-gateway/router"
)

type Gateway struct {
	cfgMgr      *config.Manager
	routerTable *router.Table
	ipLimiter   *ratelimit.KeyedLimiter
	userLimiter *ratelimit.KeyedLimiter
	lb          *balancer.WeightedRoundRobin

	mu       sync.Mutex
	breakers map[string]*breaker.CircuitBreaker
}

func NewGateway(cfgMgr *config.Manager) *Gateway {
	cfg := cfgMgr.Get()
	return &Gateway{
		cfgMgr:      cfgMgr,
		routerTable: router.NewTable(cfg.Routes),
		ipLimiter:   ratelimit.NewKeyedLimiter(cfg.RateLimit.IPRPS, cfg.RateLimit.IPBurst, 5*time.Minute),
		userLimiter: ratelimit.NewKeyedLimiter(cfg.RateLimit.UserRPS, cfg.RateLimit.UserBurst, 5*time.Minute),
		lb:          balancer.NewWeightedRoundRobin(),
		breakers:    make(map[string]*breaker.CircuitBreaker),
	}
}

func (g *Gateway) Reload() error {
	if err := g.cfgMgr.Reload(); err != nil {
		return err
	}
	cfg := g.cfgMgr.Get()
	g.routerTable.Update(cfg.Routes)
	g.ipLimiter.UpdateConfig(cfg.RateLimit.IPRPS, cfg.RateLimit.IPBurst)
	g.userLimiter.UpdateConfig(cfg.RateLimit.UserRPS, cfg.RateLimit.UserBurst)

	g.mu.Lock()
	for _, cb := range g.breakers {
		cb.UpdateConfig(cfg.CircuitBreaker)
	}
	g.mu.Unlock()
	return nil
}

func (g *Gateway) getBreaker(key string, cfg config.CircuitBreakerConfig) *breaker.CircuitBreaker {
	g.mu.Lock()
	defer g.mu.Unlock()
	cb, ok := g.breakers[key]
	if !ok {
		cb = breaker.New(cfg)
		g.breakers[key] = cb
	}
	return cb
}

func (g *Gateway) Handler() http.Handler {
	core := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg := g.cfgMgr.Get()

		// 1. IP 限流
		clientIP, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			clientIP = r.RemoteAddr
		}
		if !g.ipLimiter.Allow(clientIP) {
			http.Error(w, `{"error":"ip rate limit exceeded"}`, http.StatusTooManyRequests)
			return
		}

		// 2. 路由匹配
		route, matched := g.routerTable.Match(r.URL.Path)
		if !matched {
			http.Error(w, `{"error":"route not found"}`, http.StatusNotFound)
			return
		}

		// 3. 认证 + 用户级限流 + 熔断 + 超时 + 转发
		authMW := middleware.Authenticate(route.AuthMode, cfg.Auth)
		authMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, _ := r.Context().Value(middleware.UserIDKey).(string)
			if userID == "" {
				userID = "ip:" + clientIP
			}
			if !g.userLimiter.Allow(userID) {
				http.Error(w, `{"error":"user rate limit exceeded"}`, http.StatusTooManyRequests)
				return
			}

			backend, ok := g.lb.Pick(route.Backends)
			if !ok {
				http.Error(w, `{"error":"no healthy backend"}`, http.StatusBadGateway)
				return
			}

			cb := g.getBreaker(route.Path+"|"+backend.URL, cfg.CircuitBreaker)
			if err := cb.Allow(); err != nil {
				http.Error(w, `{"error":"service circuit open"}`, http.StatusServiceUnavailable)
				return
			}

			timeout := route.Timeout
			if timeout <= 0 {
				timeout = 5 * time.Second
			}
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()

			targetURL, err := url.Parse(backend.URL)
			if err != nil {
				cb.Record(false)
				http.Error(w, `{"error":"invalid backend url"}`, http.StatusBadGateway)
				return
			}

			rp := httputil.NewSingleHostReverseProxy(targetURL)
			origDirector := rp.Director
			rp.Director = func(req *http.Request) {
				origDirector(req)
				if route.StripPrefix != "" {
					req.URL.Path = strings.TrimPrefix(req.URL.Path, route.StripPrefix)
					if req.URL.Path == "" {
						req.URL.Path = "/"
					}
				}
				req.Host = targetURL.Host
				if tid, ok := ctx.Value(middleware.TraceIDKey).(string); ok {
					req.Header.Set("X-Trace-ID", tid)
				}
			}

			var rpErr error
			rp.ErrorHandler = func(rw http.ResponseWriter, req *http.Request, e error) {
				rpErr = e
				if errors.Is(e, context.DeadlineExceeded) {
					rw.WriteHeader(http.StatusGatewayTimeout)
					_, _ = rw.Write([]byte(`{"error":"upstream timeout"}`))
					return
				}
				rw.WriteHeader(http.StatusBadGateway)
				_, _ = rw.Write([]byte(`{"error":"bad gateway"}`))
			}

			rp.ServeHTTP(w, r.WithContext(ctx))
			cb.Record(rpErr == nil)
		})).ServeHTTP(w, r)
	})

	return middleware.TraceAndLog(core)
}
