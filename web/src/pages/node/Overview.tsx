import { useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { formatBytes, formatUptime } from "../../format";
import { Badge, ErrorBanner, Sparkline, StageBadge } from "../../components/ui";
import type { NodeDetail } from "../../types";

const HISTORY = 60;

export default function OverviewTab({ node }: { node: string }) {
  const loadHist = useRef<number[]>([]);
  const memHist = useRef<number[]>([]);

  const q = useQuery({
    queryKey: ["node", node],
    queryFn: async () => {
      const d = await api.get<NodeDetail>(`/api/v1/nodes/${encodeURIComponent(node)}`);
      if (d.load) {
        loadHist.current = [...loadHist.current, d.load.load1].slice(-HISTORY);
      }
      if (d.memory?.total) {
        memHist.current = [...memHist.current, (d.memory.used / d.memory.total) * 100].slice(-HISTORY);
      }
      return d;
    },
    refetchInterval: 5000,
  });

  if (q.error) return <ErrorBanner error={q.error} />;
  const d = q.data;
  if (!d) return <div className="empty">Loading…</div>;

  return (
    <>
      <div className="row" style={{ gap: 6 }}>
        <StageBadge stage={d.stage} ready={d.ready} />
        <Badge kind={d.machineType === "controlplane" ? "info" : "dim"}>{d.machineType || "unknown"}</Badge>
        {d.talosVersion && <Badge kind="dim">Talos {d.talosVersion}</Badge>}
        {d.platform && <Badge kind="dim">{d.platform}</Badge>}
        {d.arch && <Badge kind="dim">{d.arch}</Badge>}
        {d.secureBoot != null && <Badge kind={d.secureBoot ? "ok" : "dim"}>secure boot {d.secureBoot ? "on" : "off"}</Badge>}
      </div>

      <div className="grid cols-stats">
        <div className="card stat">
          <span className="label">Hostname</span>
          <span className="value">{d.hostname || "—"}</span>
        </div>
        <div className="card stat">
          <span className="label">Uptime</span>
          <span className="value">{formatUptime(d.uptimeSeconds)}</span>
        </div>
        <div className="card stat">
          <span className="label">Load ({d.cpus?.length ?? 0} cores)</span>
          <span className="value">{d.load ? d.load.load1.toFixed(2) : "—"}</span>
          {d.load && (
            <span className="sub">
              5m {d.load.load5.toFixed(2)} · 15m {d.load.load15.toFixed(2)}
            </span>
          )}
          <Sparkline data={loadHist.current} max={Math.max(d.cpus?.length ?? 1, ...loadHist.current)} />
        </div>
        <div className="card stat">
          <span className="label">Memory</span>
          <span className="value">
            {d.memory?.total ? `${Math.round((d.memory.used / d.memory.total) * 100)}%` : "—"}
          </span>
          {d.memory && (
            <span className="sub">
              {formatBytes(d.memory.used)} / {formatBytes(d.memory.total)}
            </span>
          )}
          <Sparkline data={memHist.current} max={100} />
        </div>
      </div>

      {d.cpus && d.cpus.length > 0 && (
        <div className="card">
          <h2>CPU</h2>
          <span className="mono" style={{ color: "var(--text-dim)" }}>
            {d.cpus.length}× {d.cpus[0].modelName || "unknown"} @ {d.cpus[0].mhz?.toFixed(0)} MHz
          </span>
        </div>
      )}
    </>
  );
}
