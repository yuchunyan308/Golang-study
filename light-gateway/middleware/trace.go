package middleware

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type ctxKey string

const (
	TraceIDKey ctxKey = "trace_id"
	UserIDKey  ctxKey = "user_id"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func TraceAndLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := r.Header.Get("X-Trace-ID")
		if traceID == "" {
			traceID = uuid.NewString()
		}
		w.Header().Set("X-Trace-ID", traceID)
		r.Header.Set("X-Trace-ID", traceID)

		ctx := context.WithValue(r.Context(), TraceIDKey, traceID)
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()

		next.ServeHTTP(sw, r.WithContext(ctx))

		userID, _ := ctx.Value(UserIDKey).(string)
		log.Printf(`{"trace_id":"%s","method":"%s","path":"%s","user":"%s","status":%d,"duration_ms":%d}`,
			traceID, r.Method, r.URL.Path, userID, sw.status, time.Since(start).Milliseconds())
	})
}
