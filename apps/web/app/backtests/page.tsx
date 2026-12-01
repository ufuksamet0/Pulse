"use client";
import { useAccessKey } from "../_product/useAccessKey";
import { apiFetch } from "../_product/client";

import { useEffect, useState } from "react";
import { API_BASE, api, fmtMoney } from "../../lib/api";
import { Badge, CommitField, Empty, ErrorPanel } from "../components/ui";

type DS = { id: string; name: string; rows: number };
type ST = { id: string; name: string; kind: string };
type Metrics = { sharpe_252d: number; max_drawdown: number; turnover: number; fees: number; strategy_pnl: number; baseline_bnh_pnl: number; annualization: string; liquidity_model: string };

export default function BacktestsPage() {
  const [key, setKey] = useAccessKey();
  const [dss, setDss] = useState<DS[]>([]);
  const [sts, setSts] = useState<ST[]>([]);
  const [ds, setDs] = useState("");
  const [st, setSt] = useState("");
  const [m, setM] = useState<Metrics | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const [d, s] = await Promise.all([api<{ data: DS[] }>("/datasets", k), api<{ data: ST[] }>("/strategies", k)]);
    if (d.error) { setError(d.error); return; }
    if (s.error) { setError(s.error); return; }
    setDss(d.data?.data ?? []);
    setSts(s.data?.data ?? []);
    if (d.data && d.data.data.length > 0) setDs(d.data.data[0].id);
    if (s.data && s.data.data.length > 0) setSt(s.data.data[0].id);
  }

  async function run(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError(null); setM(null);
    try {
      const res = await apiFetch(`${API_BASE}/backtests`, {
        method: "POST",
        headers: { "X-API-Key": key, "Content-Type": "application/json" },
        body: JSON.stringify({ dataset_id: ds, strategy_id: st, cash: 100000, seed: 7, fee_bps: 10, latency_events: 1, slippage_bps: 5 }),
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) { setError(`${res.status}: ${body.detail || res.statusText}`); return; }
      const mr = await api<Metrics>(`/backtests/${body.id}/metrics`, key);
      if (mr.error) { setError(mr.error); return; }
      setM(mr.data);
    } catch (err) { setError(String(err)); }
    finally { setBusy(false); }
  }

  return (
    <>
      <h1>Backtests</h1>
      <p className="lede">Dataset × rule strategy over transient tick liquidity. Fills settle through the real engine and ledger; metrics state their assumptions explicitly.</p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur." />
      {error && <ErrorPanel title="Backtests unavailable" detail={error} />}
      {!key && <Empty>Enter an API key to list datasets and strategies.</Empty>}
      {key && dss.length === 0 && <Empty>No datasets yet. POST /datasets with the CSV fixture, then create a strategy.</Empty>}
      {key && ds && st && (
        <form onSubmit={run}>
          <div className="row">
            <div className="field"><label htmlFor="ds">Dataset</label>
              <select id="ds" value={ds} onChange={(e) => setDs(e.target.value)}>
                {dss.map((d) => <option key={d.id} value={d.id}>{d.name} ({d.rows} rows)</option>)}
              </select>
            </div>
            <div className="field"><label htmlFor="st">Strategy</label>
              <select id="st" value={st} onChange={(e) => setSt(e.target.value)}>
                {sts.map((s) => <option key={s.id} value={s.id}>{s.name} · {s.kind}</option>)}
              </select>
            </div>
          </div>
          <button className="btn primary" type="submit" disabled={busy}>{busy ? "Running…" : "Run backtest"}</button>
        </form>
      )}
      {m && (
        <div style={{ marginTop: 16 }} role="status" aria-live="polite">
          <div className="cards">
            <div className="card"><span className="k">Strategy PnL</span><span className="v">{fmtMoney(m.strategy_pnl)}</span></div>
            <div className="card"><span className="k">Baseline B&H</span><span className="v">{fmtMoney(m.baseline_bnh_pnl)}</span></div>
            <div className="card"><span className="k">Sharpe (252d)</span><span className="v">{m.sharpe_252d.toFixed(3)}</span></div>
            <div className="card"><span className="k">Max DD</span><span className="v">{(m.max_drawdown * 100).toFixed(2)}%</span></div>
            <div className="card"><span className="k">Turnover</span><span className="v">{m.turnover.toFixed(3)}</span></div>
            <div className="card"><span className="k">Fees</span><span className="v">{fmtMoney(m.fees)}</span></div>
          </div>
          <p className="hint mono">{m.annualization}</p>
          <p className="hint mono">{m.liquidity_model}</p>
        </div>
      )}
    </>
  );
}
