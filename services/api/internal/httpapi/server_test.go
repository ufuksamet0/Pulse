package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"pulse/api/internal/config"
	"pulse/api/internal/store"
)

func testServer() *Server {
	return New(config.Config{Addr: ":0", RateLimitRPM: 300, BodyLimitBytes: 4 << 20}, store.NewMemory())
}

func TestHealth(t *testing.T) {
	s := testServer()
	r := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "ok") {
		t.Fatalf("health: %d %s", w.Code, w.Body.String())
	}
	if w.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing X-Request-ID")
	}
}

func TestBootstrapAndRoles(t *testing.T) {
	s := testServer()
	h := s.Routes()
	do := func(method, path, body, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("X-API-Key", key)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := do("POST", "/keys", `{}`, "")
	if w.Code != 201 {
		t.Fatalf("bootstrap: %d %s", w.Code, w.Body.String())
	}
	var owner string
	for _, p := range strings.Split(w.Body.String(), `"`) {
		if strings.HasPrefix(p, "pu_") && len(p) > 12 {
			owner = p
			break
		}
	}
	if owner == "" {
		t.Fatalf("no reveal: %s", w.Body.String())
	}
	if w := do("POST", "/keys", `{}`, ""); w.Code != 401 {
		t.Fatalf("second bootstrap: %d", w.Code)
	}
	member := keyOf(t, do("POST", "/keys", `{"role":"member"}`, owner))
	viewer := keyOf(t, do("POST", "/keys", `{"role":"viewer"}`, owner))
	if w := do("POST", "/keys", `{}`, viewer); w.Code != 403 {
		t.Fatalf("viewer manage: %d", w.Code)
	}
	if w := do("POST", "/keys", `{"role":"root"}`, owner); w.Code != 422 {
		t.Fatalf("bad role: %d", w.Code)
	}
	if w := do("GET", "/metrics", ``, member); w.Code != 200 {
		t.Fatalf("member read: %d", w.Code)
	}
}

func keyOf(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	if w.Code != 201 {
		t.Fatalf("key create: %d %s", w.Code, w.Body.String())
	}
	for _, p := range strings.Split(w.Body.String(), `"`) {
		if strings.HasPrefix(p, "pu_") && len(p) > 12 {
			return p
		}
	}
	t.Fatalf("no key in %s", w.Body.String())
	return ""
}

func TestGuardrails(t *testing.T) {
	s := New(config.Config{Addr: ":0", RateLimitRPM: 2, BodyLimitBytes: 64}, store.NewMemory())
	h := s.Routes()
	codes := []int{}
	for i := 0; i < 4; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
		codes = append(codes, w.Code)
	}
	found := false
	for _, c := range codes {
		if c == 429 {
			found = true
		}
	}
	if !found {
		t.Fatalf("no 429 in %v", codes)
	}
}
