import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { formatBytes } from "../../format";
import { Badge, ErrorBanner, Meter } from "../../components/ui";
import type { NodeDetail } from "../../types";

export default function StorageTab({ node }: { node: string }) {
  const q = useQuery({
    queryKey: ["node", node],
    queryFn: () => api.get<NodeDetail>(`/api/v1/nodes/${encodeURIComponent(node)}`),
    refetchInterval: 10000,
  });

  if (q.error) return <ErrorBanner error={q.error} />;
  const d = q.data;
  if (!d) return <div className="empty">Loading…</div>;

  const mounts = (d.mounts ?? []).filter((m) => (m.size ?? 0) > 0);

  return (
    <>
      <div className="card">
        <h2>Disks</h2>
        <table>
          <thead>
            <tr>
              <th>Device</th>
              <th>Model</th>
              <th>Serial</th>
              <th>Type</th>
              <th className="num">Size</th>
              <th></th>
            </tr>
          </thead>
          <tbody>
            {(d.disks ?? []).map((disk, i) => (
              <tr key={i}>
                <td className="mono">{disk.deviceName}</td>
                <td>{disk.model}</td>
                <td className="mono">{disk.serial}</td>
                <td>{disk.type}</td>
                <td className="num">{formatBytes(disk.size)}</td>
                <td>{disk.systemDisk && <Badge kind="info">system disk</Badge>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="card">
        <h2>Mounts</h2>
        <table>
          <thead>
            <tr>
              <th>Filesystem</th>
              <th>Mounted on</th>
              <th className="num">Size</th>
              <th className="num">Available</th>
              <th style={{ width: 140 }}>Usage</th>
            </tr>
          </thead>
          <tbody>
            {mounts.map((m, i) => {
              const used = (m.size ?? 0) - (m.available ?? 0);
              return (
                <tr key={i}>
                  <td className="mono">{m.filesystem}</td>
                  <td className="mono">{m.mountedOn}</td>
                  <td className="num">{formatBytes(m.size)}</td>
                  <td className="num">{formatBytes(m.available)}</td>
                  <td>
                    <Meter value={used} total={m.size} />
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </>
  );
}
