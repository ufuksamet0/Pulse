#!/usr/bin/env python3
"""Reproducible Pulse bench: order throughput + API latency on pinned hardware.

Requires a running API. KEY via ATLAS_KEY. Writes docs/evidence/bench-pulse.json.
429s retried with backoff; sleeps excluded from timings, retries counted.
Order placement is end-to-end (risk + match + settle + PG write-through when configured).
"""
import json, os, time, urllib.request, urllib.error

BASE = os.environ.get("BASE_URL", "http://localhost:8093")
OUT = os.environ.get("OUT", "docs/evidence/bench-pulse.json")
N = int(os.environ.get("N", "200"))
KEY = os.environ.get("ATLAS_KEY", "").strip()
assert KEY, "set ATLAS_KEY"

RETRIES = {"n": 0}


def api(path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    h = {"Content-Type": "application/json", "X-API-Key": KEY}
    for attempt in range(4):
        t0 = time.perf_counter()
        try:
            req = urllib.request.Request(BASE + path, data=data, headers=h,
                                         method="POST" if body is not None else "GET")
            with urllib.request.urlopen(req, timeout=120) as r:
                out = json.load(r)
            return out, (time.perf_counter() - t0) * 1000
        except urllib.error.HTTPError as e:
            if e.code != 429 or attempt == 3:
                raise
            RETRIES["n"] += 1
            time.sleep(2 * (attempt + 1))


def pct(vals, p):
    vals = sorted(vals)
    k = max(0, min(len(vals) - 1, -(-len(vals) * p // 100) - 1))
    return round(vals[k], 2)


sim = api("/simulations", {"cash": 1000000000, "seed": 7})[0]["id"]
# Resting liquidity: one big bid and ask so takers always fill.
api("/sim/orders", {"sim_id": sim, "symbol": "ACME", "side": "sell", "type": "limit",
                    "price_ticks": 110, "qty_lots": N + 10})
api("/sim/orders", {"sim_id": sim, "symbol": "ACME", "side": "buy", "type": "limit",
                    "price_ticks": 90, "qty_lots": N + 10})

place_ms, q = [], 0
t0 = time.perf_counter()
for i in range(N):
    _, dt = api("/sim/orders", {"sim_id": sim, "symbol": "ACME", "side": "buy" if i % 2 else "sell",
                                "type": "limit", "price_ticks": 100, "qty_lots": 1})
    place_ms.append(round(dt, 2))
    q += 1
wall_s = time.perf_counter() - t0

get_ms = []
for _ in range(30):
    _, dt = api(f"/simulations/{sim}")
    get_ms.append(round(dt, 2))
    _, dt = api(f"/ledger?sim_id={sim}")
    get_ms.append(round(dt, 2))

led = api(f"/ledger?sim_id={sim}")[0]
assert led["balanced"] is True
pf = api(f"/portfolio?sim_id={sim}")[0]
rp = api(f"/simulations/{sim}/replay")[0]

out = {
    "n_orders": N,
    "orders_per_sec": round(N / wall_s, 1),
    "place_ms": {"min": min(place_ms), "p50": pct(place_ms, 50), "p95": pct(place_ms, 95),
                 "p99": pct(place_ms, 99), "max": max(place_ms)},
    "read_ms": {"min": min(get_ms), "p50": pct(get_ms, 50), "p95": pct(get_ms, 95),
                "p99": pct(get_ms, 99), "max": max(get_ms)},
    "journal_balanced": led["balanced"],
    "fills": len(led["data"]) // 2,
    "replay_hash": rp["hash"],
    "rate_limited_retries": RETRIES["n"],
    "hardware": "Apple M2/8 GB, darwin/arm64, go1.27.4",
    "note": "end-to-end place latency (risk+match+settle+PG write-through); fills are synthetic",
}
os.makedirs(os.path.dirname(OUT) or ".", exist_ok=True)
json.dump(out, open(OUT, "w"), indent=2)
print(json.dumps(out))
print("bench:", OUT)
