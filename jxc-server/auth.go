package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ctxKey struct{}

type session struct {
	uid int64
	exp time.Time
}

var (
	sessMu   sync.Mutex
	sessions = map[string]*session{}
)

const sessionTTL = 24 * time.Hour

// 密码:加盐后迭代 SHA-256。演示级方案,生产环境建议换成 bcrypt/argon2。
func stretch(salt []byte, pw string) string {
	h := sha256.Sum256(append(append([]byte{}, salt...), []byte(pw)...))
	for i := 0; i < 30000; i++ {
		h = sha256.Sum256(append(h[:], salt...))
	}
	return hex.EncodeToString(h[:])
}

func hashPw(pw string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	return hex.EncodeToString(salt) + "$" + stretch(salt, pw)
}

func checkPw(stored, pw string) bool {
	salt, hash, ok := strings.Cut(stored, "$")
	if !ok {
		return false
	}
	sb, err := hex.DecodeString(salt)
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(stretch(sb, pw)), []byte(hash)) == 1
}

func newToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func uidOf(r *http.Request) int64 {
	v, _ := r.Context().Value(ctxKey{}).(int64)
	return v
}

func authMW(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method == http.MethodOptions || !strings.HasPrefix(p, "/api/") || p == "/api/login" || p == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" {
			tok = r.URL.Query().Get("token")
		}
		sessMu.Lock()
		s := sessions[tok]
		if s != nil && time.Now().After(s.exp) {
			delete(sessions, tok)
			s = nil
		}
		if s != nil {
			s.exp = time.Now().Add(sessionTTL)
		}
		sessMu.Unlock()
		if s == nil {
			writeJSON(w, 401, map[string]any{"code": 401, "message": "未登录或登录已过期,请重新登录"})
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, s.uid)))
	})
}

func dropSessions(uid int64) {
	sessMu.Lock()
	defer sessMu.Unlock()
	for k, s := range sessions {
		if s.uid == uid {
			delete(sessions, k)
		}
	}
}

func registerAuth(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/login", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		u, err := queryRow(db, `SELECT id, username, real_name, dept, password_hash, status FROM sys_user WHERE username=?`, str(m["username"]))
		if err != nil {
			return nil, err
		}
		if u == nil || toInt(u["status"]) != 1 || str(u["password_hash"]) == "" || !checkPw(str(u["password_hash"]), str(m["password"])) {
			return nil, newErr(401, "用户名或密码错误,或账号已停用")
		}
		tok := newToken()
		sessMu.Lock()
		sessions[tok] = &session{uid: toInt(u["id"]), exp: time.Now().Add(sessionTTL)}
		sessMu.Unlock()
		delete(u, "password_hash")
		return Row{"token": tok, "user": u}, nil
	}))

	mux.HandleFunc("POST /api/logout", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		sessMu.Lock()
		delete(sessions, tok)
		sessMu.Unlock()
		return "ok", nil
	}))

	mux.HandleFunc("GET /api/me", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return queryRow(db, `SELECT id, username, real_name, dept, phone FROM sys_user WHERE id=?`, uidOf(r))
	}))

	mux.HandleFunc("POST /api/me/password", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		m, err := readBody(r)
		if err != nil {
			return nil, err
		}
		np := str(m["new_password"])
		if len(np) < 6 {
			return nil, bad("新密码至少 6 位")
		}
		u, _ := queryRow(db, `SELECT password_hash FROM sys_user WHERE id=?`, uidOf(r))
		if u == nil || !checkPw(str(u["password_hash"]), str(m["old_password"])) {
			return nil, bad("原密码不正确")
		}
		_, err = db.Exec(`UPDATE sys_user SET password_hash=?, updated_at=datetime('now','localtime') WHERE id=?`, hashPw(np), uidOf(r))
		return "ok", err
	}))

	mux.HandleFunc("GET /api/health", handle(func(w http.ResponseWriter, r *http.Request) (any, error) {
		return Row{"status": "ok", "time": nowStr()}, nil
	}))
}
