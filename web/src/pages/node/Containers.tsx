import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { Badge, ConfirmDialog, ErrorBanner } from "../../components/ui";
import type { Container, NodeContainers } from "../../types";

export default function ContainersTab({ node }: { node: string }) {
  const [driver, setDriver] = useState<"cri" | "containerd">("cri");
  const [restarting, setRestarting] = useState<Container | null>(null);
  const qc = useQueryClient();

  const q = useQuery({
    queryKey: ["containers", node, driver],
    queryFn: () =>
      api.get<NodeContainers>(`/api/v1/nodes/${encodeURIComponent(node)}/containers?driver=${driver}`),
    refetchInterval: 10000,
  });

  const restart = useMutation({
    mutationFn: (c: Container) =>
      api.post(`/api/v1/nodes/${encodeURIComponent(node)}/containers/restart`, {
        namespace: c.namespace,
        driver,
        id: c.id,
        confirm: true,
      }),
    onSuccess: () => {
      setRestarting(null);
      qc.invalidateQueries({ queryKey: ["containers", node, driver] });
    },
    onError: () => setRestarting(null),
  });

  if (q.error) return <ErrorBanner error={q.error} />;
  const containers = q.data?.containers ?? [];

  return (
    <div className="card">
      <div className="row between" style={{ marginBottom: 10 }}>
        <h2 style={{ margin: 0 }}>Containers</h2>
        <div className="tabs" style={{ border: "none" }}>
          <button className={driver === "cri" ? "active" : ""} onClick={() => setDriver("cri")}>
            Kubernetes (CRI)
          </button>
          <button className={driver === "containerd" ? "active" : ""} onClick={() => setDriver("containerd")}>
            System (containerd)
          </button>
        </div>
      </div>
      <table>
        <thead>
          <tr>
            <th>ID / Pod</th>
            <th>Name</th>
            <th>Image</th>
            <th>Status</th>
            <th className="num">PID</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          {containers.map((c) => (
            <tr key={`${c.namespace}/${c.id}`}>
              <td className="mono">{c.podId || c.id}</td>
              <td className="mono">{c.name || c.id}</td>
              <td className="mono">{c.image}</td>
              <td>
                <Badge kind={c.status?.includes("RUNNING") ? "ok" : "dim"}>{c.status}</Badge>
              </td>
              <td className="num">{c.pid || ""}</td>
              <td style={{ textAlign: "right" }}>
                <button className="btn sm" onClick={() => setRestarting(c)}>
                  restart
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {containers.length === 0 && !q.isLoading && <div className="empty">No containers</div>}
      {restarting && (
        <ConfirmDialog
          title="Restart container"
          body={
            <p>
              Restart <code>{restarting.name || restarting.id}</code> on <code>{node}</code>?
            </p>
          }
          danger
          busy={restart.isPending}
          confirmLabel="Restart"
          onConfirm={() => restart.mutate(restarting)}
          onCancel={() => setRestarting(null)}
        />
      )}
    </div>
  );
}
