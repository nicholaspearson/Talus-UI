import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { useSSE } from "../../sse";
import { Badge } from "../../components/ui";
import type { LogLine } from "../../types";

const MAX_LINES = 5000;

export default function LogsTab({ node }: { node: string }) {
  const [source, setSource] = useState("machined");
  const [follow, setFollow] = useState(true);
  const [tail, setTail] = useState(100);
  const [lines, setLines] = useState<LogLine[]>([]);
  const [paused, setPaused] = useState(false);
  const viewRef = useRef<HTMLDivElement>(null);
  const autoScroll = useRef(true);

  const sourcesQ = useQuery({
    queryKey: ["logs-containers", node],
    queryFn: () => api.get<{ ids: string[] }>(`/api/v1/nodes/${encodeURIComponent(node)}/logs-containers`),
  });

  const isDmesg = source === "kernel";
  const url = paused
    ? null
    : isDmesg
      ? `/api/v1/stream/dmesg?nodes=${encodeURIComponent(node)}&follow=${follow}`
      : `/api/v1/stream/logs?nodes=${encodeURIComponent(node)}&id=${encodeURIComponent(source)}&follow=${follow}&tail=${tail}`;

  // reset buffer when the source changes
  useEffect(() => setLines([]), [source, follow, tail, node]);

  const status = useSSE<LogLine>(url, "log", (l) => {
    setLines((prev) => {
      const next = prev.length >= MAX_LINES ? prev.slice(-MAX_LINES + 1) : prev.slice();
      next.push(l);
      return next;
    });
  });

  useEffect(() => {
    if (autoScroll.current && viewRef.current) {
      viewRef.current.scrollTop = viewRef.current.scrollHeight;
    }
  }, [lines]);

  function onScroll() {
    const el = viewRef.current;
    if (!el) return;
    autoScroll.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
  }

  const ids = sourcesQ.data?.ids ?? ["machined"];

  return (
    <div className="card">
      <div className="row between" style={{ marginBottom: 10 }}>
        <div className="row">
          <label className="field">
            Source
            <select value={source} onChange={(e) => setSource(e.target.value)}>
              {ids.map((id) => (
                <option key={id} value={id}>
                  {id === "kernel" ? "kernel (dmesg)" : id}
                </option>
              ))}
              {!ids.includes("kernel") && <option value="kernel">kernel (dmesg)</option>}
            </select>
          </label>
          {!isDmesg && (
            <label className="field">
              Tail lines
              <input
                type="number"
                min={0}
                max={5000}
                value={tail}
                onChange={(e) => setTail(Number(e.target.value))}
                style={{ width: 90 }}
              />
            </label>
          )}
          <label className="checkbox" style={{ marginTop: 14 }}>
            <input type="checkbox" checked={follow} onChange={(e) => setFollow(e.target.checked)} />
            follow
          </label>
        </div>
        <div className="row">
          {status.connected && <Badge kind="ok">streaming</Badge>}
          {status.error && <Badge kind="err">{status.error}</Badge>}
          {status.done && <Badge kind="dim">ended</Badge>}
          <button className="btn sm" onClick={() => setPaused((p) => !p)}>
            {paused ? "Resume" : "Pause"}
          </button>
          <button className="btn sm" onClick={() => setLines([])}>
            Clear
          </button>
        </div>
      </div>
      <div className="logview" ref={viewRef} onScroll={onScroll}>
        {lines.map((l, i) => (
          <span className="line" key={i}>
            {l.line}
          </span>
        ))}
        {lines.length === 0 && <span style={{ color: "var(--text-dim)" }}>waiting for log data…</span>}
      </div>
    </div>
  );
}
