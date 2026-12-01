"use client";
import { useAccessKey } from "../_product/useAccessKey";

import { useEffect, useState } from "react";
import { api, fmtMoney } from "../../lib/api";
import { Badge, CommitField, Empty, ErrorPanel } from "../components/ui";

type Pos = { symbol: string; qty_lots: number; avg_ticks: number; last_ticks: number; value: number; unrealized_pnl: number };
type Pf = { cash: number; equity: number; realized_pnl: number; positions: Pos[]; note: string };

export default function PortfolioPage() {
  const [key, setKey] = useAccessKey();
  const [sim, setSim] = useState("");
  const [pf, setPf] = useState<Pf | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const r = await api<{ data: { id: string }[] }>("/simulations", k);
    if (r.error) { setError(r.error); return; }
    const ids = r.data?.data ?? [];
    if (ids.length > 0) {
      view(ids[ids.length - 1].id, k);
    }
  }

  async function view(sid: string, k: string) {
    setSim(sid);
    const r = await api<Pf>(`/portfolio?sim_id=${sid}`, k);
    if (r.error) { setError(r.error); setPf(null); return; }
    setPf(r.data);
  }

  return (
    <>
      <h1>Portfolio</h1>
      <p className="lede">Cash + positions valued at last trade. Unrealized PnL uses average cost. All figures are synthetic.</p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur. Loads the newest simulation." />
      {error && <ErrorPanel title="Portfolio unavailable" detail={error} />}
      {!key && <Empty>Enter an API key to load the portfolio.</Empty>}
      {pf && (
        <>
          <div className="cards">
            <div className="card"><span className="k">Cash</span><span className="v">{fmtMoney(pf.cash)}</span></div>
            <div className="card"><span className="k">Equity</span><span className="v">{fmtMoney(pf.equity)}</span></div>
            <div className="card"><span className="k">Realized PnL</span><span className="v">{fmtMoney(pf.realized_pnl)}</span></div>
          </div>
          <p className="hint mono">{pf.note} · {sim}</p>
          <h2>Positions</h2>
          {pf.positions.length === 0 ? <Empty>No positions — fills create them.</Empty> : (
            <table>
              <caption>Average cost basis; last = most recent trade price.</caption>
              <thead><tr><th scope="col">Symbol</th><th scope="col">Qty</th><th scope="col">Avg</th><th scope="col">Last</th><th scope="col">Value</th><th scope="col">Unrealized</th></tr></thead>
              <tbody>
                {pf.positions.map((p) => (
                  <tr key={p.symbol}>
                    <td>{p.symbol}</td>
                    <td className="mono">{p.qty_lots}</td>
                    <td className="mono">{p.avg_ticks}</td>
                    <td className="mono">{p.last_ticks}</td>
                    <td className="mono">{fmtMoney(p.value)}</td>
                    <td className="mono">{fmtMoney(p.unrealized_pnl)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}
    </>
  );
}
