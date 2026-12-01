# 07-Pulse — eksik ve doğrulama envanteri

Bu kayıt uygulama sırasında güncellenir. Aşağıdaki metin eşleşmeleri tek başına hata kanıtı değildir; test veya demo profilinde bilinçli kullanılan örnekler de bulunabilir.

## İncelenen ürün eksikleri

- [ ] Tüm domain kayıtlarının bağımsız kalıcı snapshot profili
- [ ] Restart sonrası book sıra numarası
- [ ] Emir/defter/idempotency restart kanıtı
- [ ] Veri importu/backtest/stream uçtan uca doğrulaması

## Kaynakta incelenecek işaretler

- `scripts/bench.py:83` — `"note": "end-to-end place latency (risk+match+settle+PG write-through); fills are synthetic",`
- `apps/web/app/layout.tsx:9` — `description: "Integer-tick matching, balanced ledger, seeded replay. Synthetic fills, no live money.",`
- `apps/web/app/page.tsx:103` — `<p className="lede">Manual order ticket over a deterministic simulation. Every fill is synthetic — no live money paths exist. Prices are integer ticks.</p>`
- `apps/web/app/page.tsx:110` — `<p className="hint">Demo sims are created by scripts/demo.sh; paste one here.</p>`
- `apps/web/app/portfolio/page.tsx:39` — `<p className="lede">Cash + positions valued at last trade. Unrealized PnL uses average cost. All figures are synthetic.</p>`
- `services/api/internal/httpapi/models.go:24` — `"equity": true, "futures": true, "synthetic": true}`
- `services/api/internal/httpapi/models_test.go:20` — `m := jbody(t, c.h("POST", "/models", '{"name":"demo","modality":"synthetic","license":"demo-test","vram_mb":2000}', c.key), 201)`
- `services/api/internal/httpapi/models_test.go:29` — `if got["license"] != "demo-test" {`
- `services/api/internal/httpapi/models_test.go:55` — `m2 := jbody(t, c.h("POST", "/models", fmt.Sprintf('{"name":"dl","modality":"synthetic","checksum":%q}', sum), c.key), 201)`
- `services/api/internal/httpapi/models_test.go:65` — `m3 := jbody(t, c.h("POST", "/models", '{"name":"dl2","modality":"synthetic","checksum":"sha256:00"}', c.key), 201)`
- `services/api/internal/httpapi/models_test.go:79` — `if met["model_license"] != "demo-test" {`
- `services/api/internal/httpapi/models_test.go:82` — `if !strings.Contains(fmt.Sprint(met), "synthetic") {`
- `services/api/internal/httpapi/server.go:100` — `"engine": "go-int-matching (rust queued)"}, cid(rq))`
- `services/api/internal/httpapi/ledger.go:274` — `"note": "synthetic fills; no live money"}, c)`
- `services/api/internal/httpapi/roles_test.go:34` — `{"POST", "/models", '{"name":"m","modality":"synthetic"}'},`
- `services/api/internal/httpapi/phase3.go:195` — `"liquidity_model": "transient tick liquidity, slippage-adjusted — synthetic, not a live market",`
- `services/api/internal/backtest/backtest.go:3` — `// Liquidity model (documented synthetic): each dataset tick offers transient`
- `services/api/internal/backtest/backtest.go:4` — `// liquidity — a synthetic maker at the tick price (shifted by slippage`
- `services/api/internal/backtest/backtest.go:83` — `// Synthetic maker + strategy taker through the real engine.`
- `services/api/internal/backtest/backtest.go:161` — `}{{key, f.TakerBuy}, {"synthetic", !f.TakerBuy}}`
- `services/api/internal/strategy/strategy.go:27` — `// Builtins are labeled demo rules, not alpha.`
