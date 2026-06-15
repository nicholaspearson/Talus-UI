import { useCallback, useEffect, useState } from "react";
import { Route, Routes } from "react-router-dom";
import { api, onApiState, setCsrf } from "./api";
import type { AuthState } from "./types";
import Layout from "./components/Layout";
import Login from "./pages/Login";
import Setup from "./pages/Setup";
import Dashboard from "./pages/Dashboard";
import NodePage from "./pages/node";
import EtcdPage from "./pages/Etcd";
import ConfigPage from "./pages/Config";
import EventsPage from "./pages/Events";
import AuditPage from "./pages/Audit";

type Phase = "loading" | "login" | "setup" | "ready";

export default function App() {
  const [phase, setPhase] = useState<Phase>("loading");
  const [authRequired, setAuthRequired] = useState(false);

  const bootstrap = useCallback(async () => {
    try {
      const me = await api.get<AuthState>("/api/v1/auth/me");
      setAuthRequired(me.authRequired);
      if (me.authRequired && !me.authenticated) {
        setPhase("login");
        return;
      }
      if (me.csrf) setCsrf(me.csrf);
      await api.get("/api/v1/status");
      setPhase("ready");
    } catch (err) {
      const e = err as { status?: number };
      if (e.status === 412) setPhase("setup");
      else if (e.status === 401) setPhase("login");
      else setPhase("ready"); // let pages surface the error
    }
  }, []);

  useEffect(() => {
    onApiState((kind) => {
      if (kind === "unauthorized") setPhase("login");
      if (kind === "not_configured") setPhase("setup");
    });
    void bootstrap();
  }, [bootstrap]);

  async function logout() {
    try {
      await api.post("/api/v1/auth/logout");
    } finally {
      setCsrf("");
      setPhase("login");
    }
  }

  if (phase === "loading") {
    return <div className="login-wrap" style={{ color: "var(--text-dim)" }}>loading…</div>;
  }
  if (phase === "login") {
    return <Login onLoggedIn={() => void bootstrap()} />;
  }
  if (phase === "setup") {
    return <Setup onConfigured={() => void bootstrap()} />;
  }

  return (
    <Routes>
      <Route element={<Layout authRequired={authRequired} onLogout={() => void logout()} />}>
        <Route index element={<Dashboard />} />
        <Route path="nodes/:node" element={<NodePage />} />
        <Route path="etcd" element={<EtcdPage />} />
        <Route path="config" element={<ConfigPage />} />
        <Route path="events" element={<EventsPage />} />
        <Route path="audit" element={<AuditPage />} />
        <Route path="*" element={<div className="empty">Not found</div>} />
      </Route>
    </Routes>
  );
}
