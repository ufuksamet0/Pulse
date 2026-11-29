#!/bin/bash
# Pulse Phase 2 E2E (<3 min): dataset → sim → orders → fills → ledger → portfolio → replay → cancel.
set -euo pipefail
BASE="${BASE_URL:-http://localhost:8093}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
echo "== health =="; curl -sf "$BASE/healthz"; echo
KEY_JSON=$(curl -sf -X POST "$BASE/keys" -H 'Content-Type: application/json' -d '{"name":"demo-owner"}' || true)
KEY=$(echo "$KEY_JSON" | python3 -c "import sys,json;print(json.load(sys.stdin).get('api_key',''))" 2>/dev/null || true)
if [ -z "${KEY:-}" ]; then echo "(keys exist — set ATLAS_KEY)"; KEY="${ATLAS_KEY:?set ATLAS_KEY}"; fi
H=(-H "X-API-Key: $KEY" -H 'Content-Type: application/json')
echo "== dataset =="
CSV=$(python3 -c "import json;print(json.dumps(open('$ROOT/fixtures/acme.csv').read()))")
DS=$(curl -sf -X POST "$BASE/datasets" "${H[@]}" -d "{\"name\":\"acme\",\"csv\":$CSV}" | python3 -c "import sys,json;d=json.load(sys.stdin);print(d['id'])")
echo "dataset=$DS"
BAD=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE/datasets" "${H[@]}" -d '{"name":"bad","csv":"ts,symbol\n1,X"}')
[ "$BAD" = 422 ] || { echo "FAIL: bad csv accepted ($BAD)"; exit 1; }
echo "bad csv rejected ok"
echo "== sim + risk =="
SIM=$(curl -sf -X POST "$BASE/simulations" "${H[@]}" -d "{\"dataset_id\":\"$DS\",\"seed\":42,\"cash\":1000000,\"fee_bps\":10}" | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
echo "sim=$SIM"
curl -sf -X POST "$BASE/risk/policies" "${H[@]}" -d "{\"sim_id\":\"$SIM\",\"max_notional\":500000,\"max_pos_lots\":1000,\"max_order_lots\":500,\"max_exposure\":2000000}" >/dev/null
echo "policy ok"
echo "== orders + matching =="
A1=$(curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM\",\"symbol\":\"ACME\",\"side\":\"sell\",\"type\":\"limit\",\"price_ticks\":100,\"qty_lots\":100}" | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
A2=$(curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM\",\"symbol\":\"ACME\",\"side\":\"sell\",\"type\":\"limit\",\"price_ticks\":101,\"qty_lots\":50}" | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
echo "makers=$A1 $A2"
RICH=$(curl -s -o /dev/null -w "%{http_code}" -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM\",\"symbol\":\"ACME\",\"side\":\"buy\",\"type\":\"limit\",\"price_ticks\":100,\"qty_lots\":100000}")
[ "$RICH" = 422 ] || { echo "FAIL: over-cash accepted ($RICH)"; exit 1; }
echo "insufficient funds rejected ok"
TK=$(curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM\",\"symbol\":\"ACME\",\"side\":\"buy\",\"type\":\"limit\",\"price_ticks\":101,\"qty_lots\":120}")
echo "$TK" | grep -q '"status":"filled"' || { echo "FAIL: taker not filled: $TK"; exit 1; }
echo "taker filled"
echo "== ledger + portfolio =="
LED=$(curl -sf "$BASE/ledger?sim_id=$SIM" "${H[@]}")
echo "$LED" | grep -q '"balanced":true' || { echo "FAIL: journal unbalanced: $LED"; exit 1; }
echo "journal balanced"
PF=$(curl -sf "$BASE/portfolio?sim_id=$SIM" "${H[@]}"); echo "$PF" | head -c 300; echo
echo "$PF" | grep -q synthetic || { echo "FAIL: synthetic label missing"; exit 1; }
echo "== replay hash =="
H1=$(curl -sf "$BASE/simulations/$SIM/replay" "${H[@]}" | python3 -c "import sys,json;print(json.load(sys.stdin)['hash'])")
SIM2=$(curl -sf -X POST "$BASE/simulations" "${H[@]}" -d "{\"dataset_id\":\"$DS\",\"seed\":42,\"cash\":1000000,\"fee_bps\":10}" | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM2\",\"symbol\":\"ACME\",\"side\":\"sell\",\"type\":\"limit\",\"price_ticks\":100,\"qty_lots\":100}" >/dev/null
curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM2\",\"symbol\":\"ACME\",\"side\":\"sell\",\"type\":\"limit\",\"price_ticks\":101,\"qty_lots\":50}" >/dev/null
curl -sf -X POST "$BASE/sim/orders" "${H[@]}" -d "{\"sim_id\":\"$SIM2\",\"symbol\":\"ACME\",\"side\":\"buy\",\"type\":\"limit\",\"price_ticks\":101,\"qty_lots\":120}" >/dev/null
H2=$(curl -sf "$BASE/simulations/$SIM2/replay" "${H[@]}" | python3 -c "import sys,json;print(json.load(sys.stdin)['hash'])")
[ "$H1" = "$H2" ] || { echo "FAIL: replay hash differs: $H1 vs $H2"; exit 1; }
echo "replay hash deterministic: ${H1:0:19}..."
echo "== cancel =="
curl -sf -X DELETE "$BASE/sim/orders/$A2" "${H[@]}" | grep -q cancelled || { echo "FAIL: cancel"; exit 1; }
DUP=$(curl -s -o /dev/null -w "%{http_code}" -X DELETE "$BASE/sim/orders/$A2" "${H[@]}")
[ "$DUP" = 409 ] || { echo "FAIL: double cancel ($DUP)"; exit 1; }
echo "cancel ok, double-cancel 409"
echo "== strategies + backtest =="
ST=$(curl -sf -X POST "$BASE/strategies" "${H[@]}" -d '{"name":"twap5","kind":"twap","params":{"parent_qty":20,"window":5,"side":1}}' | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
MDL=$(curl -sf -X POST "$BASE/models" "${H[@]}" -d '{"name":"demo-m","modality":"synthetic","license":"demo","vram_mb":2000}' | python3 -c "import sys,json;print(json.load(sys.stdin)['id'])")
echo "model=$MDL"
BT=$(curl -sf -X POST "$BASE/backtests" "${H[@]}" -d "{\"dataset_id\":\"$DS\",\"strategy_id\":\"$ST\",\"model_id\":\"$MDL\",\"cash\":100000,\"seed\":7,\"fee_bps\":10,\"latency_events\":1,\"slippage_bps\":5}" | python3 -c "import sys,json;d=json.load(sys.stdin);print(d['id'])")
MET=$(curl -sf "$BASE/backtests/$BT/metrics" "${H[@]}"); echo "$MET" | head -c 300; echo
echo "$MET" | grep -q sharpe_252d || { echo "FAIL: metrics"; exit 1; }
SYM=$(echo "$MET" | python3 -c "import sys,json;d=json.load(sys.stdin);print(d['strategy_pnl'])")
echo "strategy_pnl=$SYM"
echo "== checkpoint + stream =="
BTSIM=$(curl -sf "$BASE/backtests/$BT" "${H[@]}" | python3 -c "import sys,json;print(json.load(sys.stdin)['sim_id'])")
curl -sf -X POST "$BASE/simulations/$BTSIM/checkpoints" "${H[@]}" -d '{}' | grep -q '"hash":"sha256:' || { echo "FAIL: checkpoint"; exit 1; }
SNAP=$(curl -sf "$BASE/stream/snapshot?sim_id=$BTSIM" "${H[@]}"); echo "$SNAP" | head -c 200; echo
echo "$SNAP" | grep -q '"type":"fill"' || { echo "FAIL: stream snapshot empty"; exit 1; }
echo "stream snapshot ok"
echo "DEMO_OK"
