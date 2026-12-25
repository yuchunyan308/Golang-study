package main

import (
	"flag"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	target := flag.String("url", "http://127.0.0.1:8080/api/v1/public/ping", "target url")
	apiKey := flag.String("apikey", "ak_live_987654321", "X-API-Key header")
	concurrency := flag.Int("c", 50, "concurrent workers")
	duration := flag.Duration("d", 10*time.Second, "test duration")
	flag.Parse()

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: *concurrency * 2,
		},
	}

	var (
		totalReq   atomic.Int64
		ok2xx      atomic.Int64
		rate429    atomic.Int64
		breaker503 atomic.Int64
		errCount   atomic.Int64
		latMu      sync.Mutex
		latencies  []float64
	)

	stopAt := time.Now().Add(*duration)
	var wg sync.WaitGroup
	start := time.Now()

	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for time.Now().Before(stopAt) {
				reqStart := time.Now()
				req, _ := http.NewRequest(http.MethodGet, *target, nil)
				if *apiKey != "" {
					req.Header.Set("X-API-Key", *apiKey)
				}
				resp, err := client.Do(req)
				elapsedMs := float64(time.Since(reqStart).Microseconds()) / 1000.0
				totalReq.Add(1)

				latMu.Lock()
				latencies = append(latencies, elapsedMs)
				latMu.Unlock()

				if err != nil {
					errCount.Add(1)
					continue
				}
				_ = resp.Body.Close()

				switch {
				case resp.StatusCode >= 200 && resp.StatusCode < 300:
					ok2xx.Add(1)
				case resp.StatusCode == http.StatusTooManyRequests:
					rate429.Add(1)
				case resp.StatusCode == http.StatusServiceUnavailable:
					breaker503.Add(1)
				}
			}
		}()
	}

	wg.Wait()
	actualSec := time.Since(start).Seconds()

	sort.Float64s(latencies)
	pct := func(p float64) float64 {
		if len(latencies) == 0 {
			return 0
		}
		idx := int(float64(len(latencies)-1) * p)
		return latencies[idx]
	}

	fmt.Printf("=== Load Test Result ===\n")
	fmt.Printf("Duration: %.2fs | Concurrency: %d | Total Requests: %d\n", actualSec, *concurrency, totalReq.Load())
	fmt.Printf("Throughput: %.2f req/s\n", float64(totalReq.Load())/actualSec)
	fmt.Printf("2xx OK: %d | 429 RateLimited: %d | 503 CircuitOpen: %d | Errors: %d\n",
		ok2xx.Load(), rate429.Load(), breaker503.Load(), errCount.Load())
	fmt.Printf("Latency (ms): P50=%.2f | P95=%.2f | P99=%.2f\n", pct(0.50), pct(0.95), pct(0.99))
}
