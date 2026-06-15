import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import Editor, { DiffEditor } from "@monaco-editor/react";
import { api } from "../api";
import { Badge, ConfirmDialog, ErrorBanner } from "../components/ui";
import type { ApplyResult, ClusterStatus } from "../types";

const modes = ["AUTO", "NO_REBOOT", "REBOOT", "STAGED", "TRY"] as const;

export default function ConfigPage() {
  const statusQ = useQuery({
    queryKey: ["status"],
    queryFn: () => api.get<ClusterStatus>("/api/v1/status"),
  });
  const nodes = useMemo(
    () => statusQ.data?.nodes?.length ? statusQ.data.nodes : statusQ.data?.endpoints ?? [],
    [statusQ.data],
  );

  const [node, setNode] = useState("");
  const [redacted, setRedacted] = useState(true);
  const [edited, setEdited] = useState("");
  const [showDiff, setShowDiff] = useState(false);
  const [mode, setMode] = useState<(typeof modes)[number]>("AUTO");
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<ApplyResult | null>(null);
  const [error, setError] = useState("");
  const theme = document.documentElement.dataset.theme === "light" ? "light" : "vs-dark";

  useEffect(() => {
    if (!node && nodes.length > 0) setNode(nodes[0]);
  }, [nodes, node]);

  const configQ = useQuery({
    queryKey: ["config", node, redacted],
    queryFn: () =>
      api.get<{ config: string }>(`/api/v1/config?node=${encodeURIComponent(node)}&redacted=${redacted}`),
    enabled: !!node,
  });

  const original = configQ.data?.config ?? "";
  useEffect(() => {
    setEdited(original);
    setResult(null);
    setError("");
  }, [original]);

  const dirty = edited !== original;

  async function apply(dryRun: boolean) {
    setBusy(true);
    setError("");
    setResult(null);
    try {
      const res = await api.post<ApplyResult>("/api/v1/config/apply", {
        node,
        config: edited,
        mode,
        dryRun,
        confirm: !dryRun,
      });
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : "apply failed");
    } finally {
      setBusy(false);
      setConfirming(false);
    }
  }

  return (
    <>
      <div>
        <h1>Machine Config</h1>
        <span style={{ color: "var(--text-dim)" }}>View and apply machine configuration</span>
      </div>

      <div className="card">
        <div className="row between">
          <div className="row">
            <label className="field">
              Node
              <select value={node} onChange={(e) => setNode(e.target.value)}>
                {nodes.map((n) => (
                  <option key={n} value={n}>
                    {n}
                  </option>
                ))}
              </select>
            </label>
            <label className="checkbox" style={{ marginTop: 14 }}>
              <input
                type="checkbox"
                checked={!redacted}
                onChange={(e) => setRedacted(!e.target.checked)}
              />
              reveal secrets (audited)
            </label>
            <label className="checkbox" style={{ marginTop: 14 }}>
              <input type="checkbox" checked={showDiff} onChange={(e) => setShowDiff(e.target.checked)} />
              diff view
            </label>
          </div>
          <div className="row">
            {dirty && <Badge kind="warn">modified</Badge>}
            <label className="field">
              Apply mode
              <select value={mode} onChange={(e) => setMode(e.target.value as (typeof modes)[number])}>
                {modes.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
            </label>
            <button className="btn" style={{ marginTop: 14 }} disabled={busy || !node} onClick={() => apply(true)}>
              Dry run
            </button>
            <button
              className="btn primary"
              style={{ marginTop: 14 }}
              disabled={busy || !node || redacted}
              title={redacted ? "Reveal secrets before applying: redacted configs must not be applied" : ""}
              onClick={() => setConfirming(true)}
            >
              Apply…
            </button>
          </div>
        </div>
      </div>

      <ErrorBanner error={configQ.error} />
      {error && <div className="error-banner">{error}</div>}
      {result && (
        <div className="card">
          <h2>
            {result.mode ? `Result (${result.mode})` : "Result"}
          </h2>
          {result.modeDetails && <pre className="mono" style={{ whiteSpace: "pre-wrap" }}>{result.modeDetails}</pre>}
          {result.warnings && result.warnings.length > 0 && (
            <div style={{ color: "var(--warn)" }}>
              {result.warnings.map((w, i) => (
                <div key={i}>⚠ {w}</div>
              ))}
            </div>
          )}
        </div>
      )}

      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        {showDiff ? (
          <DiffEditor
            height="560px"
            language="yaml"
            theme={theme}
            original={original}
            modified={edited}
            options={{ renderSideBySide: true, minimap: { enabled: false }, readOnly: true }}
          />
        ) : (
          <Editor
            height="560px"
            language="yaml"
            theme={theme}
            value={edited}
            onChange={(v) => setEdited(v ?? "")}
            options={{ minimap: { enabled: false }, scrollBeyondLastLine: false, fontSize: 12.5 }}
          />
        )}
      </div>

      {confirming && (
        <ConfirmDialog
          title={`Apply configuration to ${node}`}
          body={
            <p>
              Apply the edited machine config with mode <code>{mode}</code>? Depending on the mode this may reboot
              the node. Run a dry run first if you have not.
            </p>
          }
          challenge={node}
          danger
          busy={busy}
          confirmLabel="Apply config"
          onConfirm={() => apply(false)}
          onCancel={() => setConfirming(false)}
        />
      )}
    </>
  );
}
