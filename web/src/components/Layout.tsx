import { useEffect, useRef, useState } from "react";
import { NavLink, Outlet } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useSSE } from "../sse";
import type { ClusterStatus } from "../types";

function useTheme(): [string, () => void] {
  const [theme, setTheme] = useState(() => localStorage.getItem("talosui-theme") ?? "dark");
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem("talosui-theme", theme);
  }, [theme]);
  return [theme, () => setTheme((t) => (t === "dark" ? "light" : "dark"))];
}

function HealthCheckModal({ onClose }: { onClose: () => void }) {
  const [lines, setLines] = useState<string[]>([]);
  const endRef = useRef<HTMLDivElement>(null);
  const status = useSSE<{ message: string }>("/api/v1/stream/health", "health", (l) =>
    setLines((prev) => [...prev, l.message]),
  );
  useEffect(() => endRef.current?.scrollIntoView({ behavior: "smooth" }), [lines]);
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()} style={{ minWidth: 520 }}>
        <h2>Cluster health check</h2>
        <div className="health-log">
          {lines.map((l, i) => (
            <span key={i} className={l.startsWith("ERROR") ? "badge err" : undefined}>
              {l.startsWith("ERROR") ? l : `✓ ${l}`}
            </span>
          ))}
          {!status.done && !status.error && <span style={{ color: "var(--text-dim)" }}>running…</span>}
          {status.done && <span style={{ color: "var(--ok)" }}>health check finished</span>}
          {status.error && <span style={{ color: "var(--err)" }}>{status.error}</span>}
          <div ref={endRef} />
        </div>
        <div className="actions">
          <button className="btn" onClick={onClose}>
            Close
          </button>
        </div>
      </div>
    </div>
  );
}

export default function Layout({ authRequired, onLogout }: { authRequired: boolean; onLogout: () => void }) {
  const [theme, toggleTheme] = useTheme();
  const [healthOpen, setHealthOpen] = useState(false);
  const qc = useQueryClient();

  const { data: status } = useQuery({
    queryKey: ["status"],
    queryFn: () => api.get<ClusterStatus>("/api/v1/status"),
  });

  const switchContext = useMutation({
    mutationFn: (context: string) => api.put<ClusterStatus>("/api/v1/context", { context }),
    onSuccess: () => qc.invalidateQueries(),
  });

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand">
          <span className="dot" />
          talos-ui
        </div>
        <NavLink to="/" end className={({ isActive }) => `nav-link${isActive ? " active" : ""}`}>
          Dashboard
        </NavLink>
        <NavLink to="/etcd" className={({ isActive }) => `nav-link${isActive ? " active" : ""}`}>
          etcd
        </NavLink>
        <NavLink to="/config" className={({ isActive }) => `nav-link${isActive ? " active" : ""}`}>
          Machine Config
        </NavLink>
        <NavLink to="/events" className={({ isActive }) => `nav-link${isActive ? " active" : ""}`}>
          Events
        </NavLink>
        <NavLink to="/audit" className={({ isActive }) => `nav-link${isActive ? " active" : ""}`}>
          Audit Log
        </NavLink>
        <div className="spacer" />
        <button className="btn sm" onClick={() => setHealthOpen(true)}>
          Run health check
        </button>
        <button className="btn sm" onClick={toggleTheme} style={{ marginTop: 6 }}>
          {theme === "dark" ? "Light mode" : "Dark mode"}
        </button>
        {authRequired && (
          <button className="btn sm" onClick={onLogout} style={{ marginTop: 6 }}>
            Log out
          </button>
        )}
      </aside>
      <div className="main">
        <header className="topbar">
          <span style={{ color: "var(--text-dim)" }}>
            Cluster: <strong style={{ color: "var(--text)" }}>{status?.cluster || status?.context || "—"}</strong>
          </span>
          <div className="grow" />
          {status && status.contexts.length > 1 && (
            <label className="row" style={{ gap: 6 }}>
              <span style={{ color: "var(--text-dim)", fontSize: 12.5 }}>Context</span>
              <select
                value={status.context}
                onChange={(e) => switchContext.mutate(e.target.value)}
                disabled={switchContext.isPending}
              >
                {status.contexts.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            </label>
          )}
        </header>
        <div className="content">
          <Outlet />
        </div>
      </div>
      {healthOpen && <HealthCheckModal onClose={() => setHealthOpen(false)} />}
    </div>
  );
}
