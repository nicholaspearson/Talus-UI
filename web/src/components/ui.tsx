import { useId, useState, type ReactNode } from "react";

export function Badge({ kind, children }: { kind: "ok" | "warn" | "err" | "info" | "dim"; children: ReactNode }) {
  return <span className={`badge ${kind}`}>{children}</span>;
}

export function StageBadge({ stage, ready }: { stage?: string; ready?: boolean }) {
  if (!stage) return <Badge kind="dim">unknown</Badge>;
  const kind = stage === "running" && ready ? "ok" : stage === "running" ? "warn" : "info";
  return <Badge kind={kind}>{stage}{stage === "running" && !ready ? " (not ready)" : ""}</Badge>;
}

export function HealthBadge({ healthy }: { healthy?: boolean | null }) {
  if (healthy === undefined || healthy === null) return <Badge kind="dim">n/a</Badge>;
  return healthy ? <Badge kind="ok">healthy</Badge> : <Badge kind="err">unhealthy</Badge>;
}

export function Meter({ value, total }: { value?: number; total?: number }) {
  const p = !value || !total ? 0 : Math.min(100, (value / total) * 100);
  const kind = p > 90 ? "err" : p > 75 ? "warn" : "ok";
  return (
    <div className={`meter ${kind}`} title={`${p.toFixed(0)}%`}>
      <div style={{ width: `${p}%` }} />
    </div>
  );
}

/** Tiny SVG sparkline for live-updating series. */
export function Sparkline({ data, width = 160, height = 36, max }: { data: number[]; width?: number; height?: number; max?: number }) {
  if (data.length < 2) return <svg className="sparkline" width={width} height={height} />;
  const m = max ?? Math.max(...data, 0.001);
  const step = width / (data.length - 1);
  const pts = data.map((v, i) => [i * step, height - 2 - (Math.min(v, m) / m) * (height - 6)] as const);
  const path = pts.map(([x, y], i) => `${i === 0 ? "M" : "L"}${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
  const fill = `${path} L${width},${height} L0,${height} Z`;
  return (
    <svg className="sparkline" viewBox={`0 0 ${width} ${height}`} preserveAspectRatio="none">
      <path className="fill" d={fill} />
      <path d={path} vectorEffect="non-scaling-stroke" />
    </svg>
  );
}

export function ErrorBanner({ error }: { error: unknown }) {
  if (!error) return null;
  const msg = error instanceof Error ? error.message : String(error);
  return <div className="error-banner">{msg}</div>;
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export interface ConfirmProps {
  title: string;
  body: ReactNode;
  /** when set, user must type this exact string to enable the confirm button */
  challenge?: string;
  confirmLabel?: string;
  danger?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** Modal confirmation dialog with optional typed challenge for destructive ops. */
export function ConfirmDialog({ title, body, challenge, confirmLabel = "Confirm", danger, busy, onConfirm, onCancel }: ConfirmProps) {
  const [typed, setTyped] = useState("");
  const id = useId();
  const blocked = challenge !== undefined && typed !== challenge;
  return (
    <div className="modal-backdrop" onClick={onCancel}>
      <div className="modal" role="dialog" aria-modal="true" onClick={(e) => e.stopPropagation()}>
        <h2>{title}</h2>
        <div>{body}</div>
        {challenge !== undefined && (
          <label className="field" htmlFor={id} style={{ marginTop: 12 }}>
            Type <code>{challenge}</code> to confirm
            <input id={id} type="text" autoFocus value={typed} onChange={(e) => setTyped(e.target.value)} />
          </label>
        )}
        <div className="actions">
          <button className="btn" onClick={onCancel} disabled={busy}>
            Cancel
          </button>
          <button className={`btn ${danger ? "danger" : "primary"}`} onClick={onConfirm} disabled={blocked || busy}>
            {busy ? "Working…" : confirmLabel}
          </button>
        </div>
      </div>
    </div>
  );
}
