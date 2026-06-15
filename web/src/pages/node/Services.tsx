import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { formatTime } from "../../format";
import { Badge, ConfirmDialog, ErrorBanner, HealthBadge } from "../../components/ui";
import type { NodeServices } from "../../types";

export default function ServicesTab({ node }: { node: string }) {
  const qc = useQueryClient();
  const [pending, setPending] = useState<{ id: string; action: string } | null>(null);
  const [result, setResult] = useState("");

  const q = useQuery({
    queryKey: ["services", node],
    queryFn: () => api.get<NodeServices>(`/api/v1/nodes/${encodeURIComponent(node)}/services`),
    refetchInterval: 10000,
  });

  const act = useMutation({
    mutationFn: ({ id, action }: { id: string; action: string }) =>
      api.post<{ response: string }>(
        `/api/v1/nodes/${encodeURIComponent(node)}/services/${encodeURIComponent(id)}/${action}`,
      ),
    onSuccess: (res) => {
      setResult(res.response);
      setPending(null);
      qc.invalidateQueries({ queryKey: ["services", node] });
    },
    onError: (err) => {
      setResult(err instanceof Error ? err.message : "action failed");
      setPending(null);
    },
  });

  if (q.error) return <ErrorBanner error={q.error} />;
  const services = q.data?.services ?? [];

  return (
    <div className="card">
      <h2>Services</h2>
      {result && (
        <p className="mono" style={{ color: "var(--text-dim)" }}>
          {result}
        </p>
      )}
      {q.data?.error && <ErrorBanner error={q.data.error} />}
      <table>
        <thead>
          <tr>
            <th>Service</th>
            <th>State</th>
            <th>Health</th>
            <th>Last message</th>
            <th>Since</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {services.map((s) => (
            <tr key={s.id}>
              <td className="mono">{s.id}</td>
              <td>
                <Badge kind={s.state === "Running" ? "ok" : s.state === "Failed" ? "err" : "dim"}>{s.state}</Badge>
              </td>
              <td>
                <HealthBadge healthy={s.healthy} />
              </td>
              <td style={{ color: "var(--text-dim)" }}>{s.lastMessage}</td>
              <td style={{ color: "var(--text-dim)" }}>{formatTime(s.lastChange)}</td>
              <td>
                <div className="row" style={{ gap: 4, justifyContent: "flex-end" }}>
                  <button className="btn sm" onClick={() => setPending({ id: s.id, action: "restart" })}>
                    restart
                  </button>
                  <button className="btn sm" onClick={() => setPending({ id: s.id, action: "stop" })}>
                    stop
                  </button>
                  <button className="btn sm" onClick={() => setPending({ id: s.id, action: "start" })}>
                    start
                  </button>
                </div>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {pending && (
        <ConfirmDialog
          title={`${pending.action} ${pending.id}`}
          body={
            <p>
              {pending.action} service <code>{pending.id}</code> on <code>{node}</code>?
            </p>
          }
          danger={pending.action !== "start"}
          busy={act.isPending}
          confirmLabel={pending.action}
          onConfirm={() => act.mutate(pending)}
          onCancel={() => setPending(null)}
        />
      )}
    </div>
  );
}
