"use client";
import { useAccessKey } from "../_product/useAccessKey";

import { useEffect, useState } from "react";
import { api } from "../../lib/api";
import { Badge, CommitField, Empty, ErrorPanel } from "../components/ui";

type Line = { account: string; amount: number; qty: number };
type Entry = { event_id: string; at: string; lines: Line[] };

export default function LedgerPage() {
  const [key, setKey] = useAccessKey();
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [balanced, setBalanced] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const s = await api<{ data: { id: string }[] }>("/simulations", k);
    if (s.error) { setError(s.error); return; }
    const ids = s.data?.data ?? [];
    if (ids.length === 0) { setEntries([]); return; }
    const sid = ids[ids.length - 1].id;
    const r = await api<{ data: Entry[]; balanced: boolean }>(`/ledger?sim_id=${sid}`, k);
    if (r.error) { setError(r.error); return; }
    setEntries(r.data?.data ?? []);
    setBalanced(!!r.data?.balanced);
  }

  return (
    <>
      <h1>Ledger</h1>
      <p className="lede">Double-entry journal: every fill posts balanced legs. Settlement is idempotent per event id — duplicates never settle twice. <Badge value={balanced ? "balanced" : "unchecked"} /></p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur. Loads the newest simulation." />
      {error && <ErrorPanel title="Ledger unavailable" detail={error} />}
      {!key && <Empty>Enter an API key to load the journal.</Empty>}
      {entries && entries.length === 0 && <Empty>No journal entries yet — fills create them.</Empty>}
      {entries && entries.length > 0 && (
        <table>
          <caption>Newest last (insertion order). Amounts in minor units, signed.</caption>
          <thead><tr><th scope="col">Event</th><th scope="col">At</th><th scope="col">Lines</th></tr></thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.event_id}>
                <td className="mono">{e.event_id}</td>
                <td className="mono">{e.at}</td>
                <td className="mono">{e.lines.map((l) => `${l.account} ${l.amount}`).join(" · ")}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}
