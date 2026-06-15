import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import { formatTime } from "../format";
import { Badge, Empty, ErrorBanner } from "../components/ui";
import type { AuditEntry } from "../types";

export default function AuditPage() {
  const q = useQuery({
    queryKey: ["audit"],
    queryFn: () => api.get<{ entries: AuditEntry[] }>("/api/v1/audit?limit=500"),
    refetchInterval: 15000,
  });

  const entries = q.data?.entries ?? [];

  return (
    <>
      <div>
        <h1>Audit Log</h1>
        <span style={{ color: "var(--text-dim)" }}>Mutating operations performed through this UI</span>
      </div>
      <ErrorBanner error={q.error} />
      <div className="card">
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Action</th>
              <th>Node</th>
              <th>Detail</th>
              <th>Status</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e, i) => (
              <tr key={i}>
                <td style={{ whiteSpace: "nowrap", color: "var(--text-dim)" }}>{formatTime(e.time)}</td>
                <td className="mono">{e.action}</td>
                <td className="mono">{e.node}</td>
                <td style={{ color: "var(--text-dim)" }}>{e.detail}</td>
                <td>
                  {e.status === "ok" ? (
                    <Badge kind="ok">ok</Badge>
                  ) : (
                    <Badge kind="err">{e.status.replace(/^error: /, "")}</Badge>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {entries.length === 0 && !q.isLoading && <Empty>No audit entries yet</Empty>}
      </div>
    </>
  );
}
