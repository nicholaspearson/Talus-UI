import { useState } from "react";
import { useParams } from "react-router-dom";
import OverviewTab from "./Overview";
import StorageTab from "./Storage";
import NetworkTab from "./Network";
import ServicesTab from "./Services";
import LogsTab from "./Logs";
import ProcessesTab from "./Processes";
import ContainersTab from "./Containers";
import FilesTab from "./Files";
import ActionsTab from "./Actions";

const tabs = ["Overview", "Storage", "Network", "Services", "Logs", "Processes", "Containers", "Files", "Actions"] as const;
type Tab = (typeof tabs)[number];

export default function NodePage() {
  const { node = "" } = useParams();
  const [tab, setTab] = useState<Tab>("Overview");

  return (
    <>
      <div>
        <h1 className="mono">{node}</h1>
      </div>
      <div className="tabs">
        {tabs.map((t) => (
          <button key={t} className={tab === t ? "active" : ""} onClick={() => setTab(t)}>
            {t}
          </button>
        ))}
      </div>
      {tab === "Overview" && <OverviewTab node={node} />}
      {tab === "Storage" && <StorageTab node={node} />}
      {tab === "Network" && <NetworkTab node={node} />}
      {tab === "Services" && <ServicesTab node={node} />}
      {tab === "Logs" && <LogsTab node={node} />}
      {tab === "Processes" && <ProcessesTab node={node} />}
      {tab === "Containers" && <ContainersTab node={node} />}
      {tab === "Files" && <FilesTab node={node} />}
      {tab === "Actions" && <ActionsTab node={node} />}
    </>
  );
}
