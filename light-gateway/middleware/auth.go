package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"light-gateway/config"
)

func Authenticate(mode string, authCfg config.AuthConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if mode == "" || mode == "none" {
				next.ServeHTTP(w, r)
				return
			}

			// 1. 尝试 API Key
			apiKey := r.Header.Get("X-API-Key")
			if (mode == "apikey" || mode == "any") && apiKey != "" {
				if clientName, ok := authCfg.APIKeys[apiKey]; ok {
					ctx := context.WithValue(r.Context(), UserIDKey, "apikey:"+clientName)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				http.Error(w, `{"error":"invalid api key"}`, http.StatusUnauthorized)
				return
			}

			// 2. 尝试 JWT
			authHeader := r.Header.Get("Authorization")
			if (mode == "jwt" || mode == "any") && strings.HasPrefix(authHeader, "Bearer ") {
				tokenStr := strings.TrimPrefix(authHeader, "Bearer ")
				token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
					if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
						return nil, jwt.ErrSignatureInvalid
					}
					return []byte(authCfg.JWTSecret), nil
				})
				if err == nil && token.Valid {
					sub, _ := token.Claims.GetSubject()
					if sub == "" {
						sub = "jwt-user"
					}
					ctx := context.WithValue(r.Context(), UserIDKey, "user:"+sub)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
				http.Error(w, `{"error":"invalid or expired jwt"}`, http.StatusUnauthorized)
				return
			}

			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		})
	}
}
