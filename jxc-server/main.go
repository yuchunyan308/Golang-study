package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed web/index.html
var indexHTML []byte

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", env("JXC_ADDR", ":8080"), "监听地址,如 :8080 或 127.0.0.1:9000")
	dbPath := flag.String("db", env("JXC_DB", "data/jxc.db"), "SQLite 数据库文件路径")
	corsOrigin := flag.String("cors", env("JXC_CORS", "*"), "允许跨域的来源,* 表示全部,多个用逗号分隔")
	demo := flag.Bool("demo", env("JXC_DEMO", "") == "1", "数据库为空时写入演示数据")
	flag.Parse()

	fresh, err := openDB(*dbPath)
	if err != nil {
		log.Fatalf("打开数据库失败: %v", err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	registerAll(mux) // 同时完成单据配置的默认值初始化,必须先于 seedDemo

	if fresh && *demo {
		if err := seedDemo(); err != nil {
			log.Fatalf("写入演示数据失败: %v", err)
		}
		log.Printf("已写入演示数据")
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           recoverMW(logMW(cors(*corsOrigin, authMW(mux)))),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		host := *addr
		if strings.HasPrefix(host, ":") {
			host = "localhost" + host
		}
		log.Printf("进销存系统已启动: http://%s  (默认账号 admin / admin123)  数据库: %s", host, *dbPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("正在关闭...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

func registerAll(mux *http.ServeMux) {
	registerAuth(mux)
	registerMaster(mux)
	registerStock(mux)
	registerPurchase(mux)
	registerSales(mux)
	registerInventory(mux)
	registerFinance(mux)
	registerPeriods(mux)
	registerReports(mux)

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(indexHTML)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]any{"code": 404, "message": fmt.Sprintf("接口不存在: %s %s", r.Method, r.URL.Path)})
	})
}

// ---------------------------------------------------------------- 中间件

func cors(origins string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := r.Header.Get("Origin")
		h := w.Header()
		if allowed["*"] {
			h.Set("Access-Control-Allow-Origin", "*")
		} else if o != "" && allowed[o] {
			h.Set("Access-Control-Allow-Origin", o)
			h.Add("Vary", "Origin")
		}
		h.Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		h.Set("Access-Control-Allow-Headers", "Authorization,Content-Type,X-Requested-With")
		h.Set("Access-Control-Max-Age", "86400")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

func logMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		sw := &statusWriter{ResponseWriter: w, code: 200}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Method != http.MethodOptions {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.code, time.Since(t).Round(time.Millisecond))
		}
	})
}

func recoverMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if e := recover(); e != nil {
				log.Printf("PANIC: %v", e)
				writeJSON(w, 500, map[string]any{"code": 500, "message": fmt.Sprintf("服务器内部错误: %v", e)})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
