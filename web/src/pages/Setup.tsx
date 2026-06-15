import { useState } from "react";
import { api } from "../api";
import type { ClusterStatus } from "../types";

export default function Setup({ onConfigured }: { onConfigured: () => void }) {
  const [config, setConfig] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function upload() {
    setBusy(true);
    setError("");
    try {
      await api.post<ClusterStatus>("/api/v1/talosconfig", { config });
      onConfigured();
    } catch (err) {
      setError(err instanceof Error ? err.message : "upload failed");
    } finally {
      setBusy(false);
    }
  }

  function onFile(file: File | undefined) {
    if (!file) return;
    file.text().then(setConfig).catch(() => setError("could not read file"));
  }

  return (
    <div className="login-wrap">
      <div className="card login-card" style={{ width: 560 }}>
        <div className="brand" style={{ padding: 0 }}>
          <span className="dot" />
          talos-ui — setup
        </div>
        <p style={{ color: "var(--text-dim)", margin: 0 }}>
          No talosconfig is configured yet. Upload or paste your <code>talosconfig</code> to connect to a cluster.
          It is stored encrypted at rest on the server.
        </p>
        <input
          type="file"
          aria-label="talosconfig file"
          onChange={(e) => onFile(e.target.files?.[0])}
        />
        <label className="field">
          talosconfig YAML
          <textarea
            rows={12}
            className="mono"
            placeholder={"context: my-cluster\ncontexts:\n  my-cluster:\n    endpoints: [...]\n    ca: ...\n    crt: ...\n    key: ..."}
            value={config}
            onChange={(e) => setConfig(e.target.value)}
          />
        </label>
        {error && <div className="error-banner">{error}</div>}
        <button className="btn primary" onClick={upload} disabled={busy || !config.trim()}>
          {busy ? "Validating…" : "Save and connect"}
        </button>
      </div>
    </div>
  );
}
