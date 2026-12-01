"use client";
import { useAccessKey } from "../_product/useAccessKey";
import { apiFetch } from "../_product/client";

import { useEffect, useState } from "react";
import { API_BASE, api } from "../../lib/api";
import { CommitField, Empty, ErrorPanel } from "../components/ui";

type Policy = { id: string; sim_id: string; max_notional: number; max_pos_lots: number; max_order_lots: number; max_exposure: number; cash_floor: number };

export default function RiskPage() {
  const [key, setKey] = useAccessKey();
  const [list, setList] = useState<Policy[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [sim, setSim] = useState("");
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const r = await api<{ data: Policy[] }>("/risk/policies", k);
    if (r.error) { setError(r.error); setList(null); return; }
    setList(r.data?.data ?? []);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setNotice(null);
    const res = await apiFetch(`${API_BASE}/risk/policies`, {
      method: "POST",
      headers: { "X-API-Key": key, "Content-Type": "application/json" },
      body: JSON.stringify({ sim_id: sim, max_notional: 500000, max_pos_lots: 1000, max_order_lots: 500, max_exposure: 2000000, cash_floor: 0 }),
    });
    const body = await res.json().catch(() => ({}));
    setNotice(res.ok ? `Policy ${body.id} saved for ${sim}.` : `Rejected (${res.status}): ${body.detail || ""}`);
    if (res.ok) load(key);
  }

  return (
    <>
      <h1>Risk</h1>
      <p className="lede">Pre-trade caps enforced before matching. Cash coverage is a hard invariant even without a policy; everything else is explicit per simulation.</p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur." />
      {error && <ErrorPanel title="Risk unavailable" detail={error} />}
      {!key && <Empty>Enter an API key to list risk policies.</Empty>}
      {list && list.length === 0 && <Empty>No policies yet — cash coverage still enforced. Add one per simulation below.</Empty>}
      {list && list.length > 0 && (
        <table>
          <caption>Caps in minor units / lots. 0 = unset.</caption>
          <thead><tr><th scope="col">Policy</th><th scope="col">Sim</th><th scope="col">Notional</th><th scope="col">Pos</th><th scope="col">Order</th><th scope="col">Exposure</th></tr></thead>
          <tbody>
            {list.map((p) => (
              <tr key={p.id}>
                <td className="mono">{p.id}</td>
                <td className="mono">{p.sim_id}</td>
                <td className="mono">{p.max_notional}</td>
                <td className="mono">{p.max_pos_lots}</td>
                <td className="mono">{p.max_order_lots}</td>
                <td className="mono">{p.max_exposure}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {key && (
        <form className="panel" style={{ marginTop: 16 }} onSubmit={save} aria-labelledby="risk-h">
          <h2 id="risk-h" style={{ marginTop: 0 }}>New policy (sane defaults)</h2>
          <div className="field">
            <label htmlFor="sim">Simulation id</label>
            <input id="sim" value={sim} onChange={(e) => setSim(e.target.value.trim())} placeholder="sim_…" required />
          </div>
          <button className="btn primary" type="submit">Save policy</button>
          {notice && <p role="status" className="hint">{notice}</p>}
        </form>
      )}
    </>
  );
}
