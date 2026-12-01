"use client";
import { useAccessKey } from "./_product/useAccessKey";
import { apiFetch } from "./_product/client";

import { useEffect, useRef, useState } from "react";
import { createChart, type IChartApi, type ISeriesApi } from "lightweight-charts";
import { API_BASE, api } from "../lib/api";
import { Badge, CommitField, Empty, ErrorPanel } from "./components/ui";

type Order = { id: string; symbol: string; side: string; type: string; price_ticks: number; qty_lots: number; filled: number; status: string };
type FillTick = { price: number; qty: number };

export default function TerminalPage() {
  const [key, setKey] = useAccessKey();
  const [sim, setSim] = useState("");
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [ticks, setTicks] = useState<FillTick[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [side, setSide] = useState("buy");
  const [price, setPrice] = useState("101");
  const [qty, setQty] = useState("10");
  const [notice, setNotice] = useState<string | null>(null);
  const chartRef = useRef<HTMLDivElement>(null);
  const seriesRef = useRef<ISeriesApi<"Line"> | null>(null);
  const chartRef2 = useRef<IChartApi | null>(null);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const r = await api<{ data: { id: string }[] }>("/simulations", k);
    if (r.error) { setError(r.error); return; }
    const ids = r.data?.data ?? [];
    if (ids.length > 0) {
      inspect(ids[ids.length - 1].id, k);
    } else {
      setOrders([]);
    }
  }

  async function inspect(sid: string, kk?: string) {
    const k = kk ?? key;
    setSim(sid);
    if (!sid || !k) return;
    const o = await api<{ data: Order[] }>(`/sim/orders?sim_id=${sid}&limit=50`, k);
    if (o.error) { setError(o.error); return; }
    setOrders(o.data?.data ?? []);
    // Reconstruct a price line from fills via ledger events is out of scope;
    // use order prices as the visible tape (labeled).
    const pts = (o.data?.data ?? [])
      .filter((x) => x.status === "filled" || x.status === "partial")
      .map((x, i) => ({ time: (i + 1) as unknown as string, value: x.price_ticks }));
    setTicks(pts.map((p) => ({ price: p.value as number, qty: 0 })));
    void pts;
  }

  useEffect(() => {
    if (!chartRef.current || chartRef2.current) return;
    const chart = createChart(chartRef.current, { autoSize: true, height: 220, layout: { textColor: "#64748B" } });
    seriesRef.current = chart.addLineSeries();
    chartRef2.current = chart;
    return () => { chart.remove(); chartRef2.current = null; };
  }, []);

  useEffect(() => {
    if (seriesRef.current && ticks.length > 0) {
      try {
        seriesRef.current.setData(ticks.map((t, i) => ({ time: (i + 1) as unknown as string, value: t.price })));
      } catch { /* empty */ }
    }
  }, [ticks]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setNotice(null);
    const res = await apiFetch(`${API_BASE}/sim/orders`, {
      method: "POST",
      headers: { "X-API-Key": key, "Content-Type": "application/json" },
      body: JSON.stringify({ sim_id: sim, symbol: "ACME", side, type: "limit", price_ticks: Number(price), qty_lots: Number(qty) }),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
      setNotice(`Rejected (${res.status}): ${body.detail || res.statusText}`);
      return;
    }
    setNotice(`Order ${body.id} → ${body.status} (filled ${body.filled}/${body.qty_lots}).`);
    await inspect(sim, key);
  }

  async function cancel(id: string) {
    if (!confirm(`Cancel order ${id}?`)) return;
    const res = await apiFetch(`${API_BASE}/sim/orders/${id}`, {
      method: "DELETE", headers: { "X-API-Key": key },
    });
    const body = await res.json().catch(() => ({}));
    setNotice(res.ok ? `Order ${id} cancelled.` : `Cancel failed (${res.status}): ${body.detail || ""}`);
    await inspect(sim, key);
  }

  return (
    <>
      <h1>Terminal</h1>
      <p className="lede">Manual order ticket over a deterministic simulation. Every fill is synthetic — no live money paths exist. Prices are integer ticks.</p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur." />
      {error && <ErrorPanel title="Terminal unavailable" detail={error} />}
      <div className="field">
        <label htmlFor="sim">Simulation id</label>
        <input id="sim" value={sim} onChange={(e) => { setSim(e.target.value.trim()); }} onBlur={(e) => inspect(e.target.value.trim(), key)} placeholder="sim_…" />
        <p className="hint">Demo sims are created by scripts/demo.sh; paste one here.</p>
      </div>
      <h2>Tape (filled order prices, integer ticks)</h2>
      <div ref={chartRef} role="img" aria-label={ticks.length ? `Price tape with ${ticks.length} fills` : "Price tape is empty"} />
      <div className="grid2">
        <div>
          <h2>Orders</h2>
          {!orders && <Empty>Inspect a simulation to list its orders.</Empty>}
          {orders && orders.length === 0 && <Empty>No orders yet — submit the ticket.</Empty>}
          {orders && orders.length > 0 && (
            <table>
              <caption>Orders for the inspected simulation. Cancel is safe before fill.</caption>
              <thead><tr><th scope="col">Order</th><th scope="col">Side</th><th scope="col">Price</th><th scope="col">Fill</th><th scope="col">Status</th><th scope="col"><span className="sr">Actions</span></th></tr></thead>
              <tbody>
                {orders.map((o) => (
                  <tr key={o.id}>
                    <td className="mono">{o.id}</td>
                    <td>{o.side}</td>
                    <td className="mono">{o.price_ticks}</td>
                    <td className="mono">{o.filled}/{o.qty_lots}</td>
                    <td><Badge value={o.status} /></td>
                    <td>{["open", "partial"].includes(o.status) && <button className="btn" onClick={() => cancel(o.id)}>Cancel</button>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
        <div>
          <h2>Ticket</h2>
          <form className="panel" onSubmit={submit} aria-labelledby="ticket-h">
            <h3 id="ticket-h" style={{ marginTop: 0 }}>Limit order · ACME</h3>
            <div className="field">
              <label htmlFor="side">Side</label>
              <select id="side" value={side} onChange={(e) => setSide(e.target.value)}>
                <option value="buy">buy</option>
                <option value="sell">sell</option>
              </select>
            </div>
            <div className="field">
              <label htmlFor="price">Price (ticks)</label>
              <input id="price" value={price} onChange={(e) => setPrice(e.target.value.replace(/[^0-9]/g, ""))} required />
            </div>
            <div className="field">
              <label htmlFor="qty">Qty (lots)</label>
              <input id="qty" value={qty} onChange={(e) => setQty(e.target.value.replace(/[^0-9]/g, ""))} required />
            </div>
            <button className="btn primary" type="submit" disabled={!key || !sim}>Submit</button>
            {notice && <p role="status" className="hint">{notice}</p>}
          </form>
        </div>
      </div>
    </>
  );
}
