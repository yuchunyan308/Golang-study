package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"light-gateway/config"
	"light-gateway/proxy"
)

func main() {
	cfgPath := "config.yaml"
	if p := os.Getenv("GATEWAY_CONFIG"); p != "" {
		cfgPath = p
	}

	cfgMgr, err := config.NewManager(cfgPath)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	gw := proxy.NewGateway(cfgMgr)
	cfg := cfgMgr.Get()

	mux := http.NewServeMux()
	mux.Handle("/", gw.Handler())
	mux.HandleFunc("/admin/reload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := gw.Reload(); err != nil {
			http.Error(w, `{"error":"reload failed"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "reloaded"})
	})

	srv := &http.Server{
		Addr:         cfg.Server.Addr,
		Handler:      mux,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	go func() {
		log.Printf("Gateway listening on %s", cfg.Server.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	for sig := range sigCh {
		if sig == syscall.SIGHUP {
			if err := gw.Reload(); err != nil {
				log.Printf("SIGHUP reload error: %v", err)
			} else {
				log.Printf("Config reloaded via SIGHUP")
			}
			continue
		}

		log.Printf("Received %s, shutting down gracefully...", sig)
		shutCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		if err := srv.Shutdown(shutCtx); err != nil {
			log.Printf("Graceful shutdown error: %v", err)
		}
		cancel()
		log.Println("Gateway stopped.")
		return
	}
}
