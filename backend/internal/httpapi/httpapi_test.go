package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alexedwards/scs/v2"

	"kachim/backend/internal/fulfil"
	"kachim/backend/internal/pgtest"
	"kachim/backend/internal/ratelimit"
	"kachim/backend/internal/redisx"
	"kachim/backend/internal/staffauth"
)

func do(t *testing.T, h http.Handler, method, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s %s: body %q is not JSON: %v", method, path, rec.Body.String(), err)
	}
	return rec, body
}

func ok(context.Context) error { return nil }

func newPublic(checks []Check) http.Handler {
	return NewPublic(PublicDeps{Sessions: scs.New(), Checks: checks, Logger: slog.New(slog.DiscardHandler)})
}

func handlers(checks ...Check) map[string]http.Handler {
	return map[string]http.Handler{"public": newPublic(checks),
		"staff": NewStaff(StaffDeps{Sessions: scs.New(), Checks: checks, Logger: slog.New(slog.DiscardHandler)})}
}

func TestHealth(t *testing.T) {
	for name, h := range handlers() {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/health", nil))
			if rec.Code != http.StatusOK {
				t.Errorf("%s %s: status %d", name, method, rec.Code)
			}
		}
		_, body := do(t, h, http.MethodGet, "/api/v1/health")
		if body["status"] != "ok" {
			t.Errorf("%s: body %v", name, body)
		}
	}
	// Health probe must not touch the session store even when a cookie is sent.
	s := scs.New()
	s.Store = brokenStore{}
	h := NewPublic(PublicDeps{Sessions: s, Logger: slog.New(slog.DiscardHandler)})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.AddCookie(&http.Cookie{Name: s.Cookie.Name, Value: "stale"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health touched session store: %d", rec.Code)
	}
}

type brokenStore struct{ scs.Store }

func (brokenStore) Find(string) ([]byte, bool, error) { return nil, false, errors.New("db down") }

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	for name, h := range handlers() {
		for _, path := range []string{"/api/v1/health", "/api/v1/nope"} {
			rec, _ := do(t, h, http.MethodGet, path)
			for k, want := range map[string]string{
				"Cache-Control":          "no-store",
				"X-Content-Type-Options": "nosniff",
				"Content-Type":           "application/json; charset=utf-8",
			} {
				if got := rec.Header().Get(k); got != want {
					t.Errorf("%s %s: %s = %q, want %q", name, path, k, got, want)
				}
			}
		}
	}
}

func TestReadyWhenAllChecksPass(t *testing.T) {
	for name, h := range handlers(Check{"postgres", ok}, Check{"redis", ok}) {
		rec, body := do(t, h, http.MethodGet, "/api/v1/ready")
		if rec.Code != http.StatusOK || body["status"] != "ready" {
			t.Errorf("%s: %d %v", name, rec.Code, body)
		}
	}
}

func TestReadyNamesFailingChecksWithoutLeakingErrors(t *testing.T) {
	failing := func(context.Context) error { return errors.New("password authentication failed for user app") }
	for name, h := range handlers(Check{"postgres", ok}, Check{"redis", failing}) {
		rec, body := do(t, h, http.MethodGet, "/api/v1/ready")
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status %d", name, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "password") {
			t.Errorf("%s: response leaks error text: %s", name, rec.Body.String())
		}
		got, _ := body["failing"].([]any)
		if body["status"] != "unavailable" || len(got) != 1 || got[0] != "redis" {
			t.Errorf("%s: body %v", name, body)
		}
	}
}

func TestReadyBoundsEachCheck(t *testing.T) {
	var deadline time.Time
	check := func(ctx context.Context) error {
		deadline, _ = ctx.Deadline()
		return nil
	}
	start := time.Now()
	do(t, newPublic([]Check{{"slow", check}}), http.MethodGet, "/api/v1/ready")
	if deadline.IsZero() || deadline.Sub(start) > CheckTimeout+time.Second {
		t.Fatalf("check deadline %v not bounded by %v", deadline, CheckTimeout)
	}
}

func TestUnknownAPIPathIsJSONNotFound(t *testing.T) {
	for name, h := range handlers() {
		for _, path := range []string{"/api/v1/nope", "/", "/api/v2/health"} {
			rec, body := do(t, h, http.MethodGet, path)
			e, _ := body["error"].(map[string]any)
			if rec.Code != http.StatusNotFound || e["code"] != "not_found" {
				t.Errorf("%s %s: %d %v", name, path, rec.Code, body)
			}
		}
	}
}

func TestPublicListenerRejectsStaffRoutes(t *testing.T) {
	for _, path := range []string{"/api/v1/ops/orders", "/api/v1/admissions"} {
		rec, _ := do(t, newPublic(nil), http.MethodPost, path)
		if rec.Code != http.StatusNotFound {
			t.Errorf("public %s: status %d, want 404", path, rec.Code)
		}
	}
}

func TestWrongMethodIsJSON405(t *testing.T) {
	for name, h := range handlers() {
		for _, path := range []string{"/api/v1/health", "/api/v1/ready"} {
			rec, body := do(t, h, http.MethodPost, path)
			e, _ := body["error"].(map[string]any)
			if rec.Code != http.StatusMethodNotAllowed || e["code"] != "method_not_allowed" {
				t.Errorf("%s %s: %d %v", name, path, rec.Code, body)
			}
			if rec.Header().Get("Allow") != "GET, HEAD" {
				t.Errorf("%s %s: Allow = %q", name, path, rec.Header().Get("Allow"))
			}
		}
	}
}

func TestRequestBodiesAreLimited(t *testing.T) {
	var readErr error
	h := withDefaults(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
	}))
	big := strings.NewReader(strings.Repeat("x", MaxBodyBytes+1))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", big))
	var tooLarge *http.MaxBytesError
	if !errors.As(readErr, &tooLarge) {
		t.Fatalf("read error = %v, want MaxBytesError", readErr)
	}
}

func TestClientIPExtraction(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "198.51.100.10:54321"
	if got := clientIP(r); got != "198.51.100.10" {
		t.Fatalf("RemoteAddr with port = %q", got)
	}
	r.RemoteAddr = "198.51.100.11"
	if got := clientIP(r); got != "198.51.100.11" {
		t.Fatalf("RemoteAddr bare = %q", got)
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.5, 10.0.0.1")
	if got := clientIP(r); got != "203.0.113.5" {
		t.Fatalf("X-Forwarded-For = %q", got)
	}
}

func TestRateLimitEnforcementAndFailOpen(t *testing.T) {
	rdb, err := redisx.Open(os.Getenv("TEST_REDIS_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer rdb.Close()
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	lim := ratelimit.New(rdb, "httpapi-rl:"+hex.EncodeToString(b)+":")
	logger := slog.New(slog.DiscardHandler)

	// limitByIP blocks once limit is exceeded and sets Retry-After.
	h := limitByIP(lim, logger, "test", 1, time.Minute, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"ok": "1"})
	})
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("first call: %d", rec1.Code)
	}
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec2.Code != http.StatusTooManyRequests || rec2.Header().Get("Retry-After") == "" {
		t.Fatalf("second call: %d Retry-After=%q", rec2.Code, rec2.Header().Get("Retry-After"))
	}

	// Staff login enforces per-email rate limit (5 attempts per 15m).
	pool := pgtest.Pool(t)
	staffH := NewStaff(StaffDeps{
		DB:       pool,
		Sessions: scs.New(),
		Origin:   "https://gate.test",
		Auth:     staffauth.New(pool),
		Logger:   logger,
		Limiter:  lim,
	})
	sessRec := httptest.NewRecorder()
	staffH.ServeHTTP(sessRec, httptest.NewRequest(http.MethodGet, "/api/v1/session", nil))
	var sessBody map[string]string
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessBody)
	cookies := sessRec.Result().Cookies()

	postLogin := func(ip string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/staff/login", strings.NewReader(`{"email":"brute@example.org","password":"wrong password"}`))
		req.Header.Set("Origin", "https://gate.test")
		req.Header.Set("X-CSRF-Token", sessBody["csrf_token"])
		req.Header.Set("X-Forwarded-For", ip)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		staffH.ServeHTTP(rec, req)
		return rec
	}
	// Use distinct IPs so only the per-email cap (5) trips on attempt 6.
	for i := range 5 {
		if rec := postLogin("203.0.113." + string(rune('1'+i))); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := postLogin("203.0.113.99"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("6th email attempt: %d %s", rec.Code, rec.Body.String())
	}

	// Fail-open when Redis is unreachable.
	down, _ := redisx.Open("redis://127.0.0.1:1/0")
	defer down.Close()
	downLim := ratelimit.New(down, "down:")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	if !checkLimit(httptest.NewRecorder(), req, downLim, logger, "k", 1, time.Minute) {
		t.Fatal("expected fail-open when Redis is down")
	}
}

func TestOpAndCheckoutErrorMappings(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	s := &staffAPI{StaffDeps{Logger: logger}}
	rec := httptest.NewRecorder()
	s.opError(rec, httptest.NewRequest(http.MethodPost, "/", nil), fulfil.ErrNotPaid)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"not_paid"`) {
		t.Fatalf("opError(ErrNotPaid) = %d %s", rec.Code, rec.Body.String())
	}
}
