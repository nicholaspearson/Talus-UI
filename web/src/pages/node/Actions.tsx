import { useState, type ReactNode } from "react";
import { api } from "../../api";
import { ConfirmDialog } from "../../components/ui";

interface ActionDef {
  key: string;
  title: string;
  description: string;
  danger: boolean;
  /** challenge string the user must type; node address for the scary ones */
  challenge?: boolean;
  form?: ReactNode;
}

export default function ActionsTab({ node }: { node: string }) {
  const [open, setOpen] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState("");

  // form state
  const [rebootMode, setRebootMode] = useState("DEFAULT");
  const [shutdownForce, setShutdownForce] = useState(false);
  const [upgradeImage, setUpgradeImage] = useState("ghcr.io/siderolabs/installer:");
  const [upgradeStage, setUpgradeStage] = useState(false);
  const [resetGraceful, setResetGraceful] = useState(true);
  const [resetReboot, setResetReboot] = useState(true);
  const [resetWipe, setResetWipe] = useState("SYSTEM_DISK");

  const enc = encodeURIComponent(node);

  async function run(action: string) {
    setBusy(true);
    setResult("");
    try {
      switch (action) {
        case "reboot":
          await api.post(`/api/v1/nodes/${enc}/reboot`, { mode: rebootMode, confirm: true });
          break;
        case "shutdown":
          await api.post(`/api/v1/nodes/${enc}/shutdown`, { force: shutdownForce, confirm: true });
          break;
        case "upgrade": {
          const res = await api.post<{ ack: string }>(`/api/v1/nodes/${enc}/upgrade`, {
            image: upgradeImage,
            stage: upgradeStage,
            force: false,
            confirm: true,
          });
          setResult(res.ack);
          break;
        }
        case "rollback":
          await api.post(`/api/v1/nodes/${enc}/rollback`, { confirm: true });
          break;
        case "reset":
          await api.post(`/api/v1/nodes/${enc}/reset`, {
            graceful: resetGraceful,
            reboot: resetReboot,
            wipeMode: resetWipe,
            confirm: true,
          });
          break;
        case "bootstrap":
          await api.post(`/api/v1/nodes/${enc}/bootstrap`, { confirm: true });
          break;
      }
      if (!result) setResult(`${action} request accepted`);
      setOpen(null);
    } catch (err) {
      setResult(err instanceof Error ? err.message : `${action} failed`);
      setOpen(null);
    } finally {
      setBusy(false);
    }
  }

  const actions: ActionDef[] = [
    {
      key: "reboot",
      title: "Reboot",
      description: "Gracefully reboot the node.",
      danger: true,
      form: (
        <label className="field">
          Mode
          <select value={rebootMode} onChange={(e) => setRebootMode(e.target.value)}>
            <option value="DEFAULT">default (kexec if available)</option>
            <option value="POWERCYCLE">powercycle (skip kexec)</option>
          </select>
        </label>
      ),
    },
    {
      key: "shutdown",
      title: "Shutdown",
      description: "Power the node off. You will need out-of-band access to power it back on.",
      danger: true,
      challenge: true,
      form: (
        <label className="checkbox">
          <input type="checkbox" checked={shutdownForce} onChange={(e) => setShutdownForce(e.target.checked)} />
          force (skip cordon/drain)
        </label>
      ),
    },
    {
      key: "upgrade",
      title: "Upgrade Talos",
      description: "Upgrade the node to a new installer image (A/B image scheme; rollback is available).",
      danger: true,
      form: (
        <>
          <label className="field">
            Installer image
            <input type="text" value={upgradeImage} onChange={(e) => setUpgradeImage(e.target.value)} />
          </label>
          <label className="checkbox">
            <input type="checkbox" checked={upgradeStage} onChange={(e) => setUpgradeStage(e.target.checked)} />
            stage (apply on next reboot)
          </label>
        </>
      ),
    },
    {
      key: "rollback",
      title: "Rollback",
      description: "Boot from the previous Talos image (A/B rollback).",
      danger: true,
    },
    {
      key: "reset",
      title: "Reset",
      description: "Wipe the node and leave the cluster. THIS DESTROYS DATA on the selected disks.",
      danger: true,
      challenge: true,
      form: (
        <>
          <label className="field">
            Wipe mode
            <select value={resetWipe} onChange={(e) => setResetWipe(e.target.value)}>
              <option value="SYSTEM_DISK">system disk</option>
              <option value="USER_DISKS">user disks</option>
              <option value="ALL">all disks</option>
            </select>
          </label>
          <label className="checkbox">
            <input type="checkbox" checked={resetGraceful} onChange={(e) => setResetGraceful(e.target.checked)} />
            graceful (cordon, drain, leave etcd)
          </label>
          <label className="checkbox">
            <input type="checkbox" checked={resetReboot} onChange={(e) => setResetReboot(e.target.checked)} />
            reboot after reset
          </label>
        </>
      ),
    },
    {
      key: "bootstrap",
      title: "Bootstrap etcd",
      description: "Bootstrap the etcd cluster on this node. Run exactly once per cluster, on one control plane node.",
      danger: true,
      challenge: true,
    },
  ];

  const current = actions.find((a) => a.key === open);

  return (
    <>
      {result && (
        <div className="card mono" style={{ color: "var(--text-dim)" }}>
          {result}
        </div>
      )}
      <div className="grid cols-auto">
        {actions.map((a) => (
          <div className="card" key={a.key} style={{ display: "flex", flexDirection: "column", gap: 8 }}>
            <div className="row between">
              <strong>{a.title}</strong>
            </div>
            <p style={{ margin: 0, color: "var(--text-dim)", flex: 1 }}>{a.description}</p>
            <div>
              <button className={`btn ${a.danger ? "danger" : ""}`} onClick={() => setOpen(a.key)}>
                {a.title}…
              </button>
            </div>
          </div>
        ))}
        <div className="card" style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          <strong>Kubeconfig</strong>
          <p style={{ margin: 0, color: "var(--text-dim)", flex: 1 }}>
            Download an admin kubeconfig generated by this node.
          </p>
          <div>
            <a className="btn" href={`/api/v1/kubeconfig?node=${enc}`} download="kubeconfig" style={{ display: "inline-block" }}>
              Download
            </a>
          </div>
        </div>
      </div>
      {current && (
        <ConfirmDialog
          title={`${current.title} — ${node}`}
          body={
            <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
              <p style={{ margin: 0 }}>{current.description}</p>
              {current.form}
            </div>
          }
          challenge={current.challenge ? node : undefined}
          danger={current.danger}
          busy={busy}
          confirmLabel={current.title}
          onConfirm={() => run(current.key)}
          onCancel={() => setOpen(null)}
        />
      )}
    </>
  );
}
