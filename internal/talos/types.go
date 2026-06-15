// Package talos defines the client abstraction used by the API layer to talk
// to Talos nodes, plus the JSON-friendly DTOs returned to the frontend.
package talos

import "time"

// NodeError is embedded in per-node results so a fan-out call can partially fail.
type NodeError struct {
	Node  string `json:"node"`
	Error string `json:"error,omitempty"`
}

// ClusterStatus describes the active talosconfig context.
type ClusterStatus struct {
	Context   string   `json:"context"`
	Contexts  []string `json:"contexts"`
	Endpoints []string `json:"endpoints"`
	Nodes     []string `json:"nodes"`
	Cluster   string   `json:"cluster,omitempty"`
}

// NodeOverview is one row of the dashboard.
type NodeOverview struct {
	NodeError
	Hostname     string   `json:"hostname,omitempty"`
	Addresses    []string `json:"addresses,omitempty"`
	MachineType  string   `json:"machineType,omitempty"` // controlplane | worker | init | unknown
	TalosVersion string   `json:"talosVersion,omitempty"`
	Platform     string   `json:"platform,omitempty"`
	Stage        string   `json:"stage,omitempty"` // running, booting, maintenance, ...
	Ready        bool     `json:"ready"`
	Unmet        []string `json:"unmetConditions,omitempty"`
	Load1        float64  `json:"load1,omitempty"`
	Load5        float64  `json:"load5,omitempty"`
	Load15       float64  `json:"load15,omitempty"`
	MemTotal     uint64   `json:"memTotal,omitempty"`
	MemUsed      uint64   `json:"memUsed,omitempty"`
	CPUCores     int      `json:"cpuCores,omitempty"`
	Uptime       int64    `json:"uptimeSeconds,omitempty"`
}

// Member is a discovered cluster member (COSI cluster.Member resource).
type Member struct {
	ID              string   `json:"id"`
	Hostname        string   `json:"hostname"`
	Addresses       []string `json:"addresses"`
	MachineType     string   `json:"machineType"`
	OperatingSystem string   `json:"operatingSystem"`
}

// NodeDetail is the node page payload.
type NodeDetail struct {
	NodeError
	Hostname     string        `json:"hostname,omitempty"`
	TalosVersion string        `json:"talosVersion,omitempty"`
	GoVersion    string        `json:"goVersion,omitempty"`
	Arch         string        `json:"arch,omitempty"`
	Platform     string        `json:"platform,omitempty"`
	MachineType  string        `json:"machineType,omitempty"`
	Stage        string        `json:"stage,omitempty"`
	Ready        bool          `json:"ready"`
	Unmet        []string      `json:"unmetConditions,omitempty"`
	SecureBoot   *bool         `json:"secureBoot,omitempty"`
	CPUs         []CPU         `json:"cpus,omitempty"`
	Memory       *MemoryStats  `json:"memory,omitempty"`
	Load         *LoadAvg      `json:"load,omitempty"`
	Mounts       []Mount       `json:"mounts,omitempty"`
	Disks        []Disk        `json:"disks,omitempty"`
	NetDevs      []NetDevStats `json:"netDevs,omitempty"`
	Uptime       int64         `json:"uptimeSeconds,omitempty"`
}

// CPU describes one processor.
type CPU struct {
	ModelName string  `json:"modelName"`
	MHz       float64 `json:"mhz"`
	Cores     uint32  `json:"cores"`
}

// MemoryStats in bytes.
type MemoryStats struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
	Used      uint64 `json:"used"`
	Cached    uint64 `json:"cached"`
	SwapTotal uint64 `json:"swapTotal"`
	SwapFree  uint64 `json:"swapFree"`
}

// LoadAvg mirrors /proc/loadavg.
type LoadAvg struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
}

// Mount is a mounted filesystem.
type Mount struct {
	Filesystem string `json:"filesystem"`
	MountedOn  string `json:"mountedOn"`
	Size       uint64 `json:"size"`
	Available  uint64 `json:"available"`
}

// Disk is a block device.
type Disk struct {
	DeviceName string `json:"deviceName"`
	Model      string `json:"model,omitempty"`
	Serial     string `json:"serial,omitempty"`
	Size       uint64 `json:"size"`
	Type       string `json:"type"` // ssd, hdd, nvme, ...
	SystemDisk bool   `json:"systemDisk"`
	ReadOnly   bool   `json:"readOnly"`
	BusPath    string `json:"busPath,omitempty"`
}

// NetDevStats is a network interface counter snapshot.
type NetDevStats struct {
	Name      string `json:"name"`
	RxBytes   uint64 `json:"rxBytes"`
	TxBytes   uint64 `json:"txBytes"`
	RxPackets uint64 `json:"rxPackets"`
	TxPackets uint64 `json:"txPackets"`
	RxErrors  uint64 `json:"rxErrors"`
	TxErrors  uint64 `json:"txErrors"`
}

// NodeServices lists services on one node.
type NodeServices struct {
	NodeError
	Services []Service `json:"services,omitempty"`
}

// Service is a Talos system service.
type Service struct {
	ID          string    `json:"id"`
	State       string    `json:"state"`
	Healthy     *bool     `json:"healthy,omitempty"` // nil == health unknown
	LastMessage string    `json:"lastMessage,omitempty"`
	LastChange  time.Time `json:"lastChange,omitzero"`
	Events      []string  `json:"events,omitempty"`
}

// NodeProcesses lists processes on one node.
type NodeProcesses struct {
	NodeError
	Processes []Process `json:"processes,omitempty"`
}

// Process is one OS process.
type Process struct {
	PID            int32   `json:"pid"`
	State          string  `json:"state"`
	Threads        int32   `json:"threads"`
	CPUTime        float64 `json:"cpuTime"`
	VirtualMemory  uint64  `json:"virtualMemory"`
	ResidentMemory uint64  `json:"residentMemory"`
	Command        string  `json:"command"`
	Args           string  `json:"args,omitempty"`
}

// NodeContainers lists containers on one node.
type NodeContainers struct {
	NodeError
	Containers []Container `json:"containers,omitempty"`
}

// Container is a containerd/CRI container.
type Container struct {
	Namespace string `json:"namespace"`
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Image     string `json:"image,omitempty"`
	PodID     string `json:"podId,omitempty"`
	Status    string `json:"status,omitempty"`
	PID       uint32 `json:"pid,omitempty"`
}

// EtcdMembers is the etcd member list as seen by one node.
type EtcdMembers struct {
	NodeError
	Members []EtcdMember `json:"members,omitempty"`
}

// EtcdMember is one etcd cluster member.
type EtcdMember struct {
	ID        string   `json:"id"` // hex member id
	Hostname  string   `json:"hostname"`
	PeerURLs  []string `json:"peerUrls"`
	ClientURLs []string `json:"clientUrls"`
	IsLearner bool     `json:"isLearner"`
}

// NodeEtcdStatus is per-node etcd member status.
type NodeEtcdStatus struct {
	NodeError
	MemberID         string   `json:"memberId,omitempty"`
	Leader           string   `json:"leader,omitempty"`
	IsLeader         bool     `json:"isLeader"`
	IsLearner        bool     `json:"isLearner"`
	DBSize           int64    `json:"dbSize"`
	DBSizeInUse      int64    `json:"dbSizeInUse"`
	RaftIndex        uint64   `json:"raftIndex"`
	RaftTerm         uint64   `json:"raftTerm"`
	RaftAppliedIndex uint64   `json:"raftAppliedIndex"`
	ProtocolVersion  string   `json:"protocolVersion,omitempty"`
	Errors           []string `json:"errors,omitempty"`
}

// NodeEtcdAlarms is per-node etcd alarms.
type NodeEtcdAlarms struct {
	NodeError
	Alarms []EtcdAlarm `json:"alarms"`
}

// EtcdAlarm is a single etcd alarm.
type EtcdAlarm struct {
	MemberID string `json:"memberId"`
	Type     string `json:"type"` // NOSPACE | CORRUPT
}

// ApplyResult is the result of ApplyConfiguration on one node.
type ApplyResult struct {
	NodeError
	Mode        string   `json:"mode,omitempty"`
	ModeDetails string   `json:"modeDetails,omitempty"`
	Warnings    []string `json:"warnings,omitempty"`
}

// LogLine is one streamed log/dmesg line.
type LogLine struct {
	Node string `json:"node"`
	Line string `json:"line"`
}

// Event is one streamed machine event.
type Event struct {
	Node    string `json:"node"`
	Type    string `json:"type"` // short proto type name, e.g. MachineStatusEvent
	ID      string `json:"id"`
	ActorID string `json:"actorId,omitempty"`
	Payload any    `json:"payload"`
	Time    int64  `json:"time"` // unix millis (receive time)
}

// FileInfo is one directory entry from the file browser.
type FileInfo struct {
	Name         string `json:"name"`
	RelativeName string `json:"relativeName"`
	Size         int64  `json:"size"`
	Mode         uint32 `json:"mode"`
	Modified     int64  `json:"modified"`
	IsDir        bool   `json:"isDir"`
	Link         string `json:"link,omitempty"`
	Error        string `json:"error,omitempty"`
}
