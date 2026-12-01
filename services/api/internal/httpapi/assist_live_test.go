package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Stub-safety: unreachable AI base -> fast 503, never places orders.
func TestResearchAssistUnavailable(t *testing.T) {
	t.Setenv("AI_BASE_URL", "http://127.0.0.1:9")
	t.Setenv("AI_API_KEY", "test-only")
	t.Setenv("AI_MODEL", "Muse Spark 1.2 Contributor")
	s := testServer()
	h := s.Routes()
	br := httptest.NewRequest("POST", "/keys", strings.NewReader(`{}`))
	bw := httptest.NewRecorder()
	h.ServeHTTP(bw, br)
	if bw.Code != 201 {
		t.Fatalf("bootstrap %d", bw.Code)
	}
	owner := ""
	for _, part := range strings.Split(bw.Body.String(), `"`) {
		if strings.HasPrefix(part, "pu_") && len(part) > 12 {
			owner = part
			break
		}
	}
	if owner == "" {
		t.Fatalf("no reveal: %s", bw.Body.String())
	}
	r := httptest.NewRequest("POST", "/research/assist", strings.NewReader(`{"prompt":"summarize backtest"}`))
	r.Header.Set("X-API-Key", owner)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 503 {
		t.Fatalf("expected 503, got %d %s", w.Code, w.Body.String()[:120])
	}
}
