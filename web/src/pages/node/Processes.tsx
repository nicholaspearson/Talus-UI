import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { formatBytes, formatDuration } from "../../format";
import { ErrorBanner } from "../../components/ui";
import type { NodeProcesses, Process } from "../../types";

type SortKey = "pid" | "cpuTime" | "residentMemory" | "command";

export default function ProcessesTab({ node }: { node: string }) {
  const [sort, setSort] = useState<SortKey>("cpuTime");
  const [desc, setDesc] = useState(true);

  const q = useQuery({
    queryKey: ["processes", node],
    queryFn: () => api.get<NodeProcesses>(`/api/v1/nodes/${encodeURIComponent(node)}/processes`),
    refetchInterval: 10000,
  });

  if (q.error) return <ErrorBanner error={q.error} />;

  const procs = [...(q.data?.processes ?? [])].sort((a, b) => {
    const av = a[sort] ?? 0;
    const bv = b[sort] ?? 0;
    const cmp = typeof av === "string" ? av.localeCompare(String(bv)) : Number(av) - Number(bv);
    return desc ? -cmp : cmp;
  });

  function header(key: SortKey, label: string, numeric = false) {
    return (
      <th
        className={numeric ? "num" : ""}
        style={{ cursor: "pointer" }}
        onClick={() => {
          if (sort === key) setDesc((d) => !d);
          else {
            setSort(key);
            setDesc(true);
          }
        }}
      >
        {label}
        {sort === key ? (desc ? " ↓" : " ↑") : ""}
      </th>
    );
  }

  return (
    <div className="card">
      <h2>Processes ({procs.length})</h2>
      <table>
        <thead>
          <tr>
            {header("pid", "PID", true)}
            <th>State</th>
            <th className="num">Threads</th>
            {header("cpuTime", "CPU time", true)}
            {header("residentMemory", "RSS", true)}
            <th className="num">Virtual</th>
            {header("command", "Command")}
          </tr>
        </thead>
        <tbody>
          {procs.map((p: Process) => (
            <tr key={p.pid}>
              <td className="num mono">{p.pid}</td>
              <td>{p.state}</td>
              <td className="num">{p.threads}</td>
              <td className="num">{formatDuration(p.cpuTime)}</td>
              <td className="num">{formatBytes(p.residentMemory)}</td>
              <td className="num">{formatBytes(p.virtualMemory)}</td>
              <td className="mono" title={p.args}>
                {(p.args || p.command || "").slice(0, 120)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
