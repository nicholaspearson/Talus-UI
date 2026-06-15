import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { api } from "../api";
import { formatBytes, formatUptime } from "../format";
import { Badge, Empty, ErrorBanner, Meter, StageBadge } from "../components/ui";
import type { Member, NodeOverview } from "../types";

export default function Dashboard() {
  const nodesQ = useQuery({
    queryKey: ["nodes"],
    queryFn: () => api.get<{ nodes: NodeOverview[] }>("/api/v1/nodes"),
    refetchInterval: 5000,
  });
  const membersQ = useQuery({
    queryKey: ["members"],
    queryFn: () => api.get<{ members: Member[] }>("/api/v1/members"),
    refetchInterval: 30000,
    retry: false,
  });

  const nodes = nodesQ.data?.nodes ?? [];

  return (
    <>
      <div>
        <h1>Dashboard</h1>
        <span style={{ color: "var(--text-dim)" }}>
          {nodes.length} node{nodes.length === 1 ? "" : "s"}
        </span>
      </div>
      <ErrorBanner error={nodesQ.error} />

      <div className="grid cols-auto">
        {nodes.map((n) => (
          <Link key={n.node} to={`/nodes/${encodeURIComponent(n.node)}`} style={{ textDecoration: "none", color: "inherit" }}>
            <div className="card" style={{ display: "flex", flexDirection: "column", gap: 10 }}>
              <div className="row between">
                <strong>{n.hostname || n.node}</strong>
                {n.error ? <Badge kind="err">unreachable</Badge> : <StageBadge stage={n.stage} ready={n.ready} />}
              </div>
              <div className="row" style={{ gap: 6 }}>
                <Badge kind={n.machineType === "controlplane" ? "info" : "dim"}>{n.machineType || "unknown"}</Badge>
                {n.talosVersion && <Badge kind="dim">{n.talosVersion}</Badge>}
                {n.platform && <Badge kind="dim">{n.platform}</Badge>}
              </div>
              {n.error ? (
                <div className="error-banner">{n.error}</div>
              ) : (
                <>
                  <div className="kv">
                    <dt>Address</dt>
                    <dd>{n.node}</dd>
                    <dt>Uptime</dt>
                    <dd>{formatUptime(n.uptimeSeconds)}</dd>
                    <dt>Load</dt>
                    <dd>
                      {n.load1?.toFixed(2) ?? "—"} / {n.load5?.toFixed(2) ?? "—"} / {n.load15?.toFixed(2) ?? "—"}
                      {n.cpuCores ? ` (${n.cpuCores} cores)` : ""}
                    </dd>
                  </div>
                  <div>
                    <div className="row between" style={{ fontSize: 12, color: "var(--text-dim)" }}>
                      <span>Memory</span>
                      <span>
                        {formatBytes(n.memUsed)} / {formatBytes(n.memTotal)}
                      </span>
                    </div>
                    <Meter value={n.memUsed} total={n.memTotal} />
                  </div>
                  {n.unmet && n.unmet.length > 0 && (
                    <div style={{ color: "var(--warn)", fontSize: 12.5 }}>{n.unmet.join("; ")}</div>
                  )}
                </>
              )}
            </div>
          </Link>
        ))}
      </div>
      {!nodesQ.isLoading && nodes.length === 0 && <Empty>No nodes configured. Add nodes to your talosconfig.</Empty>}

      <div className="card">
        <h2>Discovered members</h2>
        {membersQ.error ? (
          <Empty>Member discovery unavailable: {(membersQ.error as Error).message}</Empty>
        ) : (
          <table>
            <thead>
              <tr>
                <th>ID</th>
                <th>Hostname</th>
                <th>Addresses</th>
                <th>Type</th>
                <th>OS</th>
              </tr>
            </thead>
            <tbody>
              {(membersQ.data?.members ?? []).map((m) => (
                <tr key={m.id}>
                  <td className="mono">{m.id}</td>
                  <td>{m.hostname}</td>
                  <td className="mono">{m.addresses?.join(", ")}</td>
                  <td>
                    <Badge kind={m.machineType === "controlplane" ? "info" : "dim"}>{m.machineType}</Badge>
                  </td>
                  <td>{m.operatingSystem}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}
