import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { formatBytes } from "../format";
import { Badge, ConfirmDialog, Empty, ErrorBanner } from "../components/ui";
import type { EtcdMembers, NodeEtcdAlarms, NodeEtcdStatus } from "../types";

type PendingAction =
  | { kind: "action"; node: string; action: string }
  | { kind: "remove"; node: string; memberId: string; hostname: string };

export default function EtcdPage() {
  const qc = useQueryClient();
  const [pending, setPending] = useState<PendingAction | null>(null);
  const [message, setMessage] = useState("");

  const membersQ = useQuery({
    queryKey: ["etcd-members"],
    queryFn: () => api.get<EtcdMembers>("/api/v1/etcd/members"),
    retry: false,
  });
  const statusQ = useQuery({
    queryKey: ["etcd-status"],
    queryFn: () => api.get<{ nodes: NodeEtcdStatus[] }>("/api/v1/etcd/status"),
    refetchInterval: 10000,
    retry: false,
  });
  const alarmsQ = useQuery({
    queryKey: ["etcd-alarms"],
    queryFn: () => api.get<{ nodes: NodeEtcdAlarms[] }>("/api/v1/etcd/alarms"),
    refetchInterval: 30000,
    retry: false,
  });

  const doAction = useMutation({
    mutationFn: (p: PendingAction) =>
      p.kind === "action"
        ? api.post("/api/v1/etcd/action", { node: p.node, action: p.action, confirm: true })
        : api.post("/api/v1/etcd/remove-member", { node: p.node, memberId: p.memberId, confirm: true }),
    onSuccess: (_, p) => {
      setMessage(`${p.kind === "action" ? p.action : "remove-member"} succeeded`);
      setPending(null);
      qc.invalidateQueries({ queryKey: ["etcd-members"] });
      qc.invalidateQueries({ queryKey: ["etcd-status"] });
      qc.invalidateQueries({ queryKey: ["etcd-alarms"] });
    },
    onError: (err) => {
      setMessage(err instanceof Error ? err.message : "action failed");
      setPending(null);
    },
  });

  const statuses = (statusQ.data?.nodes ?? []).filter((s) => !s.error);
  const alarms = (alarmsQ.data?.nodes ?? []).flatMap((n) => (n.alarms ?? []).map((a) => ({ node: n.node, ...a })));

  return (
    <>
      <div>
        <h1>etcd</h1>
        <span style={{ color: "var(--text-dim)" }}>Cluster membership, status, and maintenance</span>
      </div>
      {message && (
        <div className="card mono" style={{ color: "var(--text-dim)" }}>
          {message}
        </div>
      )}
      <ErrorBanner error={membersQ.error} />

      {alarms.length > 0 && (
        <div className="error-banner">
          Active alarms: {alarms.map((a) => `${a.type} on member ${a.memberId} (via ${a.node})`).join("; ")}
        </div>
      )}

      <div className="card">
        <div className="row between" style={{ marginBottom: 8 }}>
          <h2 style={{ margin: 0 }}>Members</h2>
          <a className="btn sm" href="/api/v1/etcd/snapshot" download>
            Download snapshot
          </a>
        </div>
        <table>
          <thead>
            <tr>
              <th>Member ID</th>
              <th>Hostname</th>
              <th>Peer URLs</th>
              <th>Client URLs</th>
              <th></th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {(membersQ.data?.members ?? []).map((m) => {
              const st = statuses.find((s) => s.memberId === m.id);
              return (
                <tr key={m.id}>
                  <td className="mono">{m.id}</td>
                  <td>{m.hostname}</td>
                  <td className="mono">{m.peerUrls?.join(", ")}</td>
                  <td className="mono">{m.clientUrls?.join(", ")}</td>
                  <td>
                    {st?.isLeader && <Badge kind="info">leader</Badge>}
                    {m.isLearner && <Badge kind="warn">learner</Badge>}
                  </td>
                  <td style={{ textAlign: "right" }}>
                    <button
                      className="btn sm danger"
                      onClick={() =>
                        setPending({
                          kind: "remove",
                          node: membersQ.data?.node ?? "",
                          memberId: m.id,
                          hostname: m.hostname ?? m.id,
                        })
                      }
                    >
                      remove
                    </button>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {membersQ.data && (membersQ.data.members ?? []).length === 0 && <Empty>No etcd members reported</Empty>}
      </div>

      <div className="card">
        <h2>Status per node</h2>
        <table>
          <thead>
            <tr>
              <th>Node</th>
              <th>Member</th>
              <th className="num">DB size</th>
              <th className="num">In use</th>
              <th className="num">Raft index</th>
              <th className="num">Raft term</th>
              <th>Errors</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {(statusQ.data?.nodes ?? []).map((s) => (
              <tr key={s.node}>
                <td className="mono">{s.node}</td>
                {s.error ? (
                  <td colSpan={6} style={{ color: "var(--text-dim)" }}>
                    {s.error}
                  </td>
                ) : (
                  <>
                    <td className="mono">
                      {s.memberId} {s.isLeader && <Badge kind="info">leader</Badge>}
                    </td>
                    <td className="num">{formatBytes(s.dbSize)}</td>
                    <td className="num">{formatBytes(s.dbSizeInUse)}</td>
                    <td className="num">{s.raftIndex?.toLocaleString()}</td>
                    <td className="num">{s.raftTerm}</td>
                    <td style={{ color: "var(--err)" }}>{s.errors?.join("; ")}</td>
                  </>
                )}
                <td style={{ textAlign: "right" }}>
                  {!s.error && (
                    <div className="row" style={{ gap: 4, justifyContent: "flex-end" }}>
                      <button className="btn sm" onClick={() => setPending({ kind: "action", node: s.node, action: "defrag" })}>
                        defrag
                      </button>
                      <button className="btn sm" onClick={() => setPending({ kind: "action", node: s.node, action: "disarm" })}>
                        disarm
                      </button>
                      <button
                        className="btn sm"
                        onClick={() => setPending({ kind: "action", node: s.node, action: "forfeit-leadership" })}
                      >
                        forfeit leadership
                      </button>
                    </div>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {pending && (
        <ConfirmDialog
          title={pending.kind === "remove" ? `Remove etcd member ${pending.hostname}` : `etcd ${pending.action}`}
          body={
            pending.kind === "remove" ? (
              <p>
                Remove member <code>{pending.memberId}</code> ({pending.hostname}) from the etcd cluster? Removing
                a healthy member can break quorum.
              </p>
            ) : (
              <p>
                Run <code>{pending.action}</code> via node <code>{pending.node}</code>?
              </p>
            )
          }
          challenge={pending.kind === "remove" ? pending.hostname : undefined}
          danger
          busy={doAction.isPending}
          confirmLabel={pending.kind === "remove" ? "Remove member" : pending.action}
          onConfirm={() => doAction.mutate(pending)}
          onCancel={() => setPending(null)}
        />
      )}
    </>
  );
}
