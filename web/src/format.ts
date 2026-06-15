export function formatBytes(n?: number): string {
  if (n === undefined || n === null || isNaN(n)) return "—";
  if (n === 0) return "0 B";
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  const i = Math.min(Math.floor(Math.log2(Math.abs(n)) / 10), units.length - 1);
  const v = n / 2 ** (10 * i);
  return `${v >= 100 ? v.toFixed(0) : v.toFixed(1)} ${units[i]}`;
}

export function formatUptime(seconds?: number): string {
  if (!seconds || seconds <= 0) return "—";
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

export function formatTime(ts?: string | number): string {
  if (!ts) return "—";
  const d = typeof ts === "number" ? new Date(ts) : new Date(ts);
  if (isNaN(d.getTime()) || d.getTime() === 0) return "—";
  return d.toLocaleString();
}

export function formatDuration(secs?: number): string {
  if (secs === undefined) return "—";
  if (secs < 60) return `${secs.toFixed(0)}s`;
  const m = Math.floor(secs / 60);
  if (m < 60) return `${m}m ${(secs % 60).toFixed(0)}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

export function pct(used?: number, total?: number): number {
  if (!used || !total) return 0;
  return Math.min(100, Math.round((used / total) * 100));
}
