import { useState } from "react";
import { useSSE } from "../sse";
import { Badge } from "../components/ui";
import { formatTime } from "../format";
import type { TalosEvent } from "../types";

const MAX_EVENTS = 500;

export default function EventsPage() {
  const [events, setEvents] = useState<TalosEvent[]>([]);
  const [filter, setFilter] = useState("");
  const [paused, setPaused] = useState(false);

  const status = useSSE<TalosEvent>(
    paused ? null : "/api/v1/stream/events?tail=30",
    "event",
    (ev) => setEvents((prev) => [ev, ...prev].slice(0, MAX_EVENTS)),
  );

  const visible = filter
    ? events.filter(
        (e) =>
          e.node.includes(filter) ||
          (e.type ?? "").toLowerCase().includes(filter.toLowerCase()),
      )
    : events;

  return (
    <>
      <div className="row between">
        <div>
          <h1>Events</h1>
          <span style={{ color: "var(--text-dim)" }}>Live machine event stream from all nodes</span>
        </div>
        <div className="row">
          {status.connected && <Badge kind="ok">streaming</Badge>}
          {status.error && <Badge kind="err">{status.error}</Badge>}
          <input
            type="text"
            placeholder="filter by node or type…"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          />
          <button className="btn sm" onClick={() => setPaused((p) => !p)}>
            {paused ? "Resume" : "Pause"}
          </button>
          <button className="btn sm" onClick={() => setEvents([])}>
            Clear
          </button>
        </div>
      </div>

      <div className="card">
        <table>
          <thead>
            <tr>
              <th>Time</th>
              <th>Node</th>
              <th>Type</th>
              <th>Payload</th>
            </tr>
          </thead>
          <tbody>
            {visible.map((e, i) => (
              <tr key={`${e.id}-${i}`}>
                <td style={{ whiteSpace: "nowrap", color: "var(--text-dim)" }}>{formatTime(e.time)}</td>
                <td className="mono">{e.node}</td>
                <td>
                  <Badge kind={badgeKind(e.type)}>{e.type || "unknown"}</Badge>
                </td>
                <td>
                  <details className="payload">
                    <summary>{summarize(e.payload)}</summary>
                    <pre>{JSON.stringify(e.payload, null, 2)}</pre>
                  </details>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {visible.length === 0 && <div className="empty">No events yet</div>}
      </div>
    </>
  );
}

function badgeKind(type?: string): "ok" | "warn" | "err" | "info" | "dim" {
  if (!type) return "dim";
  if (type.includes("MachineStatus")) return "info";
  if (type.includes("Service")) return "ok";
  if (type.includes("Task") || type.includes("Sequence")) return "dim";
  if (type.includes("Restart") || type.includes("Phase")) return "warn";
  return "dim";
}

function summarize(payload: unknown): string {
  if (payload === null || payload === undefined) return "—";
  if (typeof payload !== "object") return String(payload);
  const obj = payload as Record<string, unknown>;
  const parts = Object.entries(obj)
    .filter(([, v]) => typeof v === "string" || typeof v === "number" || typeof v === "boolean")
    .slice(0, 3)
    .map(([k, v]) => `${k}=${v}`);
  return parts.join(" ") || "view payload";
}
