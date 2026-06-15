import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { formatBytes } from "../../format";
import { ErrorBanner } from "../../components/ui";
import type { NodeDetail } from "../../types";

export default function NetworkTab({ node }: { node: string }) {
  const q = useQuery({
    queryKey: ["node", node],
    queryFn: () => api.get<NodeDetail>(`/api/v1/nodes/${encodeURIComponent(node)}`),
    refetchInterval: 5000,
  });

  if (q.error) return <ErrorBanner error={q.error} />;
  const d = q.data;
  if (!d) return <div className="empty">Loading…</div>;

  return (
    <div className="card">
      <h2>Network interfaces</h2>
      <table>
        <thead>
          <tr>
            <th>Interface</th>
            <th className="num">RX</th>
            <th className="num">TX</th>
            <th className="num">RX packets</th>
            <th className="num">TX packets</th>
            <th className="num">Errors</th>
          </tr>
        </thead>
        <tbody>
          {(d.netDevs ?? [])
            .filter((nd) => nd.name !== "lo")
            .map((nd) => (
              <tr key={nd.name}>
                <td className="mono">{nd.name}</td>
                <td className="num">{formatBytes(nd.rxBytes)}</td>
                <td className="num">{formatBytes(nd.txBytes)}</td>
                <td className="num">{nd.rxPackets?.toLocaleString()}</td>
                <td className="num">{nd.txPackets?.toLocaleString()}</td>
                <td className="num">{(nd.rxErrors ?? 0) + (nd.txErrors ?? 0)}</td>
              </tr>
            ))}
        </tbody>
      </table>
    </div>
  );
}
