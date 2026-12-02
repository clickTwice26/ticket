// Package httpapi builds the HTTP handlers behind the public (buyer) and
// staff (VPN-only) listeners. The two handlers are separate so a staff route
// can never be reached through the public listener, even when called directly.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"

	"kachim/backend/internal/ratelimit"
)

const (
	// MaxBodyBytes caps every request body until a route sets its own limit.
	MaxBodyBytes = 64 << 10
	// CheckTimeout bounds each readiness dependency check.
	CheckTimeout = 2 * time.Second
)

// Check is one readiness dependency, such as PostgreSQL or Redis.
type Check struct {
	Name string
	Fn   func(context.Context) error
}

func baseMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "No such API route.")
	})
	return mux
}

// withProbes mounts /api/v1/health and /api/v1/ready outside the session
// middleware so liveness and readiness probes never touch the session store.
func withProbes(checks []Check, sessions *scs.SessionManager, app http.Handler) http.Handler {
	outer := http.NewServeMux()
	get(outer, "/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	get(outer, "/api/v1/ready", ready(checks))
	outer.Handle("/", sessions.LoadAndSave(app))
	return withDefaults(outer)
}

// get registers a GET (and HEAD) route that answers other methods with a JSON 405.
func get(mux *http.ServeMux, path string, h http.HandlerFunc) { methods(mux, path, h, nil) }

// post registers a POST route that answers other methods with a JSON 405.
func post(mux *http.ServeMux, path string, h http.HandlerFunc) { methods(mux, path, nil, h) }

// methods registers GET and/or POST handlers for one path, with one JSON 405
// for every other method.
func methods(mux *http.ServeMux, path string, getH, postH http.HandlerFunc) {
	var allow []string
	if getH != nil {
		mux.HandleFunc("GET "+path, getH)
		allow = append(allow, "GET", "HEAD")
	}
	if postH != nil {
		mux.HandleFunc("POST "+path, postH)
		allow = append(allow, "POST")
	}
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	})
}

func ready(checks []Check) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		failing := []string{}
		for _, c := range checks {
			ctx, cancel := context.WithTimeout(r.Context(), CheckTimeout)
			if c.Fn(ctx) != nil {
				failing = append(failing, c.Name)
			}
			cancel()
		}
		if len(failing) > 0 {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "unavailable", "failing": failing})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	}
}

// withDefaults applies headers and limits every API response needs.
// API responses are never cacheable by browsers, NGINX or a CDN.
func withDefaults(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeErrorWith(w, status, code, message, nil)
}

// writeErrorWith adds machine-readable details (field errors, remaining
// places, an existing order reference) beside the code and message.
func writeErrorWith(w http.ResponseWriter, status int, code, message string, extra map[string]any) {
	e := map[string]any{"code": code, "message": message}
	for k, v := range extra {
		e[k] = v
	}
	writeJSON(w, status, map[string]any{"error": e})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip, _, _ := strings.Cut(xff, ",")
		if ip = strings.TrimSpace(ip); ip != "" {
			return ip
		}
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

func checkLimit(w http.ResponseWriter, r *http.Request, lim *ratelimit.Limiter, logger *slog.Logger, key string, limit int, window time.Duration) bool {
	ok, retryAfter, err := lim.Allow(r.Context(), key, limit, window)
	if err != nil {
		logger.Warn("rate limit unavailable", "err", err, "key", key)
		return true
	}
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Please wait a moment and try again.")
		return false
	}
	return true
}

func limitByIP(lim *ratelimit.Limiter, logger *slog.Logger, bucket string, limit int, window time.Duration, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !checkLimit(w, r, lim, logger, bucket+":ip:"+clientIP(r), limit, window) {
			return
		}
		next(w, r)
	}
}
