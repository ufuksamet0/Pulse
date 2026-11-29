package httpapi

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestModels covers registry CRUD, install allowlist, and backtest linkage.
func TestModels(t *testing.T) {
	s, c := newTC()
	_ = s
	// Unknown modality rejected.
	if w := c.h("POST", "/models", `{"name":"m","modality":"quantum"}`, c.key); w.Code != 422 {
		t.Fatalf("bad modality: %d", w.Code)
	}
	m := jbody(t, c.h("POST", "/models", `{"name":"demo","modality":"synthetic","license":"demo-test","vram_mb":2000}`, c.key), 201)
	if m["status"] != "available" {
		t.Fatalf("model: %v", m)
	}
	lst := jbody(t, c.h("GET", "/models", ``, c.key), 200)["data"].([]any)
	if len(lst) != 1 {
		t.Fatalf("models: %v", lst)
	}
	got := jbody(t, c.h("GET", "/models/"+m["id"].(string), ``, c.key), 200)
	if got["license"] != "demo-test" {
		t.Fatalf("get: %v", got)
	}
	if w := c.h("GET", "/models/mdl_nope", ``, c.key); w.Code != 404 {
		t.Fatalf("unknown model: %d", w.Code)
	}
	// Install: non-https rejected; non-allowlisted host rejected.
	if w := c.h("POST", "/models/"+m["id"].(string)+"/install", `{"source_url":"http://x/y.bin"}`, c.key); w.Code != 422 {
		t.Fatalf("http scheme: %d", w.Code)
	}
	if w := c.h("POST", "/models/"+m["id"].(string)+"/install", `{"source_url":"https://evil.example/w.bin"}`, c.key); w.Code != 422 {
		t.Fatalf("non-allowlisted: %d", w.Code)
	}
	if w := c.h("POST", "/models/mdl_nope/install", `{"source_url":"https://x.example/w.bin"}`, c.key); w.Code != 422 && w.Code != 404 {
		t.Fatalf("unknown model install: %d", w.Code)
	}
	// Real download path: TLS test server + allowlisted 127.0.0.1 + checksum match.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("model-bytes-fixture"))
	}))
	defer srv.Close()
	t.Setenv("MODEL_ALLOW_HOSTS", "127.0.0.1")
	oldClient := downloadClient
	downloadClient = srv.Client()
	defer func() { downloadClient = oldClient }()
	sum := "sha256:" + sha256Of("model-bytes-fixture")
	m2 := jbody(t, c.h("POST", "/models", fmt.Sprintf(`{"name":"dl","modality":"synthetic","checksum":%q}`, sum), c.key), 201)
	ok := c.h("POST", "/models/"+m2["id"].(string)+"/install", fmt.Sprintf(`{"source_url":%q}`, srv.URL+"/w.bin"), c.key)
	if ok.Code != 200 {
		t.Fatalf("allowlisted download: %d %s", ok.Code, ok.Body.String())
	}
	got2 := jbody(t, c.h("GET", "/models/"+m2["id"].(string), ``, c.key), 200)
	if got2["status"] != "installed" || got2["checksum"] != sum {
		t.Fatalf("installed: %v", got2)
	}
	// Wrong checksum recorded → mismatch 422 even though the host is allowed.
	m3 := jbody(t, c.h("POST", "/models", `{"name":"dl2","modality":"synthetic","checksum":"sha256:00"}`, c.key), 201)
	if w := c.h("POST", "/models/"+m3["id"].(string)+"/install", fmt.Sprintf(`{"source_url":%q}`, srv.URL+"/w.bin"), c.key); w.Code != 422 {
		t.Fatalf("checksum mismatch: %d", w.Code)
	}
	// Backtest with unknown model → 404.
	ds := jbody(t, c.h("POST", "/datasets", `{"name":"d","csv":"ts,symbol,price_ticks,qty_lots\n0,A,1,1"}`, c.key), 201)["id"].(string)
	st := jbody(t, c.h("POST", "/strategies", `{"name":"s","kind":"hold"}`, c.key), 201)["id"].(string)
	w := c.h("POST", "/backtests", fmt.Sprintf(`{"dataset_id":%q,"strategy_id":%q,"model_id":"mdl_nope","cash":100}`, ds, st), c.key)
	if w.Code != 404 {
		t.Fatalf("unknown model backtest: %d %s", w.Code, w.Body.String())
	}
	// Backtest with known model → runs, license surfaces in metrics.
	bt := jbody(t, c.h("POST", "/backtests", fmt.Sprintf(`{"dataset_id":%q,"strategy_id":%q,"model_id":%q,"cash":100000}`, ds, st, m["id"]), c.key), 201)
	met := jbody(t, c.h("GET", "/backtests/"+bt["id"].(string)+"/metrics", ``, c.key), 200)
	if met["model_license"] != "demo-test" {
		t.Fatalf("metrics license: %v", met)
	}
	if !strings.Contains(fmt.Sprint(met), "synthetic") {
		t.Fatal("liquidity disclaimer missing")
	}
}

func sha256Of(s string) string {
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}
