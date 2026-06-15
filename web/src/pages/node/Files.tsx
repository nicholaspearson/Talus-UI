import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { formatBytes, formatTime } from "../../format";
import { ErrorBanner } from "../../components/ui";
import type { FileInfo } from "../../types";

export default function FilesTab({ node }: { node: string }) {
  const [path, setPath] = useState("/");
  const [viewing, setViewing] = useState<string | null>(null);
  const [content, setContent] = useState("");
  const [contentErr, setContentErr] = useState("");

  const q = useQuery({
    queryKey: ["files", node, path],
    queryFn: () =>
      api.get<{ files: FileInfo[] }>(
        `/api/v1/files?node=${encodeURIComponent(node)}&path=${encodeURIComponent(path)}`,
      ),
  });

  async function openFile(p: string) {
    setViewing(p);
    setContent("");
    setContentErr("");
    try {
      const resp = await fetch(
        `/api/v1/files/content?node=${encodeURIComponent(node)}&path=${encodeURIComponent(p)}`,
        { credentials: "same-origin" },
      );
      if (!resp.ok) {
        const data = await resp.json().catch(() => null);
        throw new Error(data?.error?.message ?? resp.statusText);
      }
      setContent(await resp.text());
    } catch (err) {
      setContentErr(err instanceof Error ? err.message : "read failed");
    }
  }

  const crumbs = path.split("/").filter(Boolean);

  return (
    <div className="card">
      <div className="row" style={{ marginBottom: 10 }}>
        <button className="btn sm" onClick={() => setPath("/")}>
          /
        </button>
        {crumbs.map((c, i) => (
          <button key={i} className="btn sm" onClick={() => setPath("/" + crumbs.slice(0, i + 1).join("/"))}>
            {c}
          </button>
        ))}
      </div>
      <ErrorBanner error={q.error} />
      <table>
        <thead>
          <tr>
            <th>Name</th>
            <th className="num">Size</th>
            <th>Modified</th>
          </tr>
        </thead>
        <tbody>
          {(q.data?.files ?? []).map((f) => (
            <tr
              key={f.name}
              className="clickable"
              onClick={() => (f.isDir ? setPath(f.name) : openFile(f.name))}
            >
              <td className="mono">
                {f.isDir ? "📁 " : ""}
                {f.relativeName || f.name}
                {f.link ? ` → ${f.link}` : ""}
              </td>
              <td className="num">{f.isDir ? "" : formatBytes(f.size)}</td>
              <td style={{ color: "var(--text-dim)" }}>{f.modified ? formatTime(f.modified * 1000) : ""}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {viewing && (
        <div className="modal-backdrop" onClick={() => setViewing(null)}>
          <div className="modal" style={{ minWidth: 640 }} onClick={(e) => e.stopPropagation()}>
            <h2 className="mono">{viewing}</h2>
            {contentErr ? (
              <div className="error-banner">{contentErr}</div>
            ) : (
              <pre className="logview" style={{ height: 380 }}>
                {content || "loading…"}
              </pre>
            )}
            <div className="actions">
              <button className="btn" onClick={() => setViewing(null)}>
                Close
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
