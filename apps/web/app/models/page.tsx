"use client";
import { useAccessKey } from "../_product/useAccessKey";

import { useEffect, useState } from "react";
import { api } from "../../lib/api";
import { Badge, CommitField, Empty, ErrorPanel } from "../components/ui";

type Model = { id: string; name: string; modality: string; license: string; vram_mb: number; status: string; checksum: string };

export default function ModelsPage() {
  const [key, setKey] = useAccessKey();
  const [list, setList] = useState<Model[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => { if (key) void load(key); }, [key]);

  async function load(k: string) {
    setKey(k);
    if (!k) return;
    setError(null);
    const r = await api<{ data: Model[] }>("/models", k);
    if (r.error) { setError(r.error); setList(null); return; }
    setList(r.data?.data ?? []);
  }

  return (
    <>
      <h1>Models</h1>
      <p className="lede">Registry with revision, license and declared VRAM. Installs download only from allowlisted https hosts with checksum verification.</p>
      <CommitField id="apikey" type="password" label="API key" placeholder="pu_…" value={key}
        onCommit={load} hint="Applied on Enter/blur." />
      {error && <ErrorPanel title="Models unavailable" detail={error} />}
      {!key && <Empty>Enter an API key to list registered models.</Empty>}
      {list && list.length === 0 && <Empty>No models yet. POST /models as a manager.</Empty>}
      {list && list.length > 0 && (
        <table>
          <caption>License shown before any use; downloads require an allowlisted source.</caption>
          <thead><tr><th scope="col">Name</th><th scope="col">Modality</th><th scope="col">License</th><th scope="col">VRAM</th><th scope="col">Status</th></tr></thead>
          <tbody>
            {list.map((m) => (
              <tr key={m.id}>
                <td>{m.name}<div className="mono" style={{ color: "var(--muted)" }}>{m.id}</div></td>
                <td className="mono">{m.modality}</td>
                <td>{m.license}</td>
                <td className="mono">{m.vram_mb} MB</td>
                <td><Badge value={m.status} /></td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}
