package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResearchAssistValidation(t *testing.T) {
	s := testServer()
	h := s.Routes()
	// bootstrap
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
	do := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/research/assist", strings.NewReader(body))
		r.Header.Set("X-API-Key", owner)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do(`{}`); w.Code != 422 {
		t.Fatalf("empty prompt should 422, got %d %s", w.Code, w.Body.String())
	}
	long := strings.Repeat("x", 4001)
	if w := do(`{"prompt":"` + long + `"}`); w.Code != 422 {
		t.Fatalf("oversized prompt should 422, got %d", w.Code)
	}
}
