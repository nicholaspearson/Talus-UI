package talos

import (
	"context"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
)

// Mock is a fixture-backed Client implementation used in MOCK_MODE and tests.
type Mock struct {
	start time.Time
}

// NewMock returns a mock client with three nodes (2 control plane, 1 worker).
func NewMock() *Mock {
	return &Mock{start: time.Now()}
}

const mockVersion = "v1.13.4"

type mockNode struct {
	addr     string
	hostname string
	mtype    string
	cores    int
	memGiB   uint64
}

var mockNodes = []mockNode{
	{addr: "10.5.0.2", hostname: "talos-cp-1", mtype: "controlplane", cores: 4, memGiB: 8},
	{addr: "10.5.0.3", hostname: "talos-cp-2", mtype: "controlplane", cores: 4, memGiB: 8},
	{addr: "10.5.0.4", hostname: "talos-worker-1", mtype: "worker", cores: 8, memGiB: 16},
}

func mockFind(node string) (mockNode, error) {
	for _, n := range mockNodes {
		if n.addr == node || n.hostname == node {
			return n, nil
		}
	}
	return mockNode{}, fmt.Errorf("node %q is not part of the cluster", node)
}

func mockNodeNames() []string {
	out := make([]string, len(mockNodes))
	for i, n := range mockNodes {
		out[i] = n.addr
	}
	return out
}

// wobble returns a deterministic-ish oscillating value in [lo, hi].
func (m *Mock) wobble(seed, lo, hi float64) float64 {
	t := time.Since(m.start).Seconds()
	return lo + (hi-lo)*(0.5+0.5*math.Sin(t/19+seed*7))
}

func (m *Mock) Status(context.Context) (*ClusterStatus, error) {
	return &ClusterStatus{
		Context:   "mock-cluster",
		Contexts:  []string{"mock-cluster"},
		Endpoints: []string{"10.5.0.2"},
		Nodes:     mockNodeNames(),
		Cluster:   "mock-cluster",
	}, nil
}

func (m *Mock) Overview(_ context.Context, nodes []string) []NodeOverview {
	out := make([]NodeOverview, 0, len(nodes))
	for i, node := range nodes {
		mn, err := mockFind(node)
		if err != nil {
			out = append(out, NodeOverview{NodeError: NodeError{Node: node, Error: err.Error()}})
			continue
		}
		seed := float64(i)
		memTotal := mn.memGiB << 30
		out = append(out, NodeOverview{
			NodeError:    NodeError{Node: node},
			Hostname:     mn.hostname,
			Addresses:    []string{mn.addr},
			MachineType:  mn.mtype,
			TalosVersion: mockVersion,
			Platform:     "metal",
			Stage:        "running",
			Ready:        true,
			Load1:        round2(m.wobble(seed, 0.2, float64(mn.cores)/2)),
			Load5:        round2(m.wobble(seed+1, 0.2, float64(mn.cores)/3)),
			Load15:       round2(m.wobble(seed+2, 0.1, float64(mn.cores)/4)),
			MemTotal:     memTotal,
			MemUsed:      uint64(m.wobble(seed+3, 0.3, 0.7) * float64(memTotal)),
			CPUCores:     mn.cores,
			Uptime:       86400*3 + int64(time.Since(m.start).Seconds()),
		})
	}
	return out
}

func (m *Mock) Members(context.Context) ([]Member, error) {
	out := make([]Member, 0, len(mockNodes))
	for _, n := range mockNodes {
		out = append(out, Member{
			ID:              n.hostname,
			Hostname:        n.hostname,
			Addresses:       []string{n.addr},
			MachineType:     n.mtype,
			OperatingSystem: "Talos (" + mockVersion + ")",
		})
	}
	return out, nil
}

func (m *Mock) NodeDetail(_ context.Context, node string) (*NodeDetail, error) {
	mn, err := mockFind(node)
	if err != nil {
		return nil, err
	}
	memTotal := mn.memGiB << 30
	used := uint64(m.wobble(1, 0.3, 0.7) * float64(memTotal))
	secureBoot := true
	cpus := make([]CPU, 0, mn.cores)
	for range mn.cores {
		cpus = append(cpus, CPU{ModelName: "AMD EPYC 7543 32-Core Processor", MHz: 2794.75, Cores: uint32(mn.cores)})
	}
	return &NodeDetail{
		NodeError:    NodeError{Node: node},
		Hostname:     mn.hostname,
		TalosVersion: mockVersion,
		GoVersion:    "go1.25.3",
		Arch:         "amd64",
		Platform:     "metal",
		MachineType:  mn.mtype,
		Stage:        "running",
		Ready:        true,
		SecureBoot:   &secureBoot,
		CPUs:         cpus,
		Memory: &MemoryStats{
			Total: memTotal, Available: memTotal - used, Used: used,
			Cached: memTotal / 5, SwapTotal: 0, SwapFree: 0,
		},
		Load: &LoadAvg{
			Load1:  round2(m.wobble(0, 0.2, float64(mn.cores)/2)),
			Load5:  round2(m.wobble(1, 0.2, float64(mn.cores)/3)),
			Load15: round2(m.wobble(2, 0.1, float64(mn.cores)/4)),
		},
		Mounts: []Mount{
			{Filesystem: "/dev/nvme0n1p4", MountedOn: "/system/state", Size: 105 << 20, Available: 92 << 20},
			{Filesystem: "/dev/nvme0n1p5", MountedOn: "/var", Size: 510 << 30, Available: 387 << 30},
			{Filesystem: "tmpfs", MountedOn: "/run", Size: memTotal / 2, Available: memTotal/2 - (64 << 20)},
		},
		Disks: []Disk{
			{DeviceName: "nvme0n1", Model: "Samsung SSD 980 PRO 1TB", Serial: "S5GXNX0T123456", Size: 1 << 40, Type: "nvme", SystemDisk: true, BusPath: "/pci0000:00/0000:00:1d.0/nvme"},
			{DeviceName: "sda", Model: "WDC WD40EFRX", Size: 4 << 40, Type: "hdd", BusPath: "/pci0000:00/0000:00:17.0/ata1"},
		},
		NetDevs: []NetDevStats{
			{Name: "eth0", RxBytes: uint64(m.wobble(3, 1e9, 9e9)), TxBytes: uint64(m.wobble(4, 1e9, 5e9)), RxPackets: 8_421_337, TxPackets: 6_113_259},
			{Name: "kubespan", RxBytes: 321 << 20, TxBytes: 123 << 20, RxPackets: 421_337, TxPackets: 113_259},
		},
		Uptime: 86400*3 + int64(time.Since(m.start).Seconds()),
	}, nil
}

var mockServiceIDs = []string{"apid", "containerd", "cri", "etcd", "kubelet", "machined", "syslogd", "trustd", "udevd"}

func (m *Mock) Services(_ context.Context, nodes []string) []NodeServices {
	out := make([]NodeServices, 0, len(nodes))
	for _, node := range nodes {
		mn, err := mockFind(node)
		if err != nil {
			out = append(out, NodeServices{NodeError: NodeError{Node: node, Error: err.Error()}})
			continue
		}
		healthy := true
		var svcs []Service
		for _, id := range mockServiceIDs {
			if id == "etcd" && mn.mtype != "controlplane" {
				continue
			}
			h := healthy
			svcs = append(svcs, Service{
				ID: id, State: "Running", Healthy: &h,
				LastMessage: "Health check successful",
				LastChange:  m.start.Add(-90 * time.Minute),
				Events:      []string{"Started task " + id, "Health check successful"},
			})
		}
		out = append(out, NodeServices{NodeError: NodeError{Node: node}, Services: svcs})
	}
	return out
}

func (m *Mock) ServiceAction(_ context.Context, node, id, action string) (string, error) {
	if _, err := mockFind(node); err != nil {
		return "", err
	}
	if !slices.Contains(mockServiceIDs, id) {
		return "", fmt.Errorf("service %q is not registered", id)
	}
	return fmt.Sprintf("Service %q issued %q", id, action), nil
}

func (m *Mock) Processes(_ context.Context, node string) (*NodeProcesses, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	procs := []Process{
		{PID: 1, State: "S", Threads: 14, CPUTime: 422.1, VirtualMemory: 4 << 30, ResidentMemory: 310 << 20, Command: "init", Args: "/sbin/init"},
		{PID: 2114, State: "S", Threads: 32, CPUTime: 1422.7, VirtualMemory: 11 << 30, ResidentMemory: 720 << 20, Command: "kubelet", Args: "/usr/local/bin/kubelet --config=/etc/kubernetes/kubelet.yaml"},
		{PID: 1733, State: "S", Threads: 21, CPUTime: 980.4, VirtualMemory: 10 << 30, ResidentMemory: 512 << 20, Command: "etcd", Args: "/usr/local/bin/etcd --advertise-client-urls=https://10.5.0.2:2379"},
		{PID: 1402, State: "S", Threads: 18, CPUTime: 233.0, VirtualMemory: 3 << 30, ResidentMemory: 180 << 20, Command: "containerd", Args: "/bin/containerd --address /run/containerd/containerd.sock"},
		{PID: 3201, State: "R", Threads: 9, CPUTime: 78.3, VirtualMemory: 2 << 30, ResidentMemory: 96 << 20, Command: "kube-apiserver", Args: "kube-apiserver --etcd-servers=https://127.0.0.1:2379"},
	}
	return &NodeProcesses{NodeError: NodeError{Node: node}, Processes: procs}, nil
}

func (m *Mock) Containers(_ context.Context, node, driver string) (*NodeContainers, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	var containers []Container
	if driver == "containerd" {
		containers = []Container{
			{Namespace: "system", ID: "apid", Image: "ghcr.io/siderolabs/apid:" + mockVersion, Status: "RUNNING", PID: 1290},
			{Namespace: "system", ID: "trustd", Image: "ghcr.io/siderolabs/trustd:" + mockVersion, Status: "RUNNING", PID: 1310},
		}
	} else {
		containers = []Container{
			{Namespace: "k8s.io", ID: "kube-system/kube-apiserver-talos-cp-1", Name: "kube-apiserver", Image: "registry.k8s.io/kube-apiserver:v1.34.1", PodID: "kube-system/kube-apiserver-talos-cp-1", Status: "CONTAINER_RUNNING", PID: 3201},
			{Namespace: "k8s.io", ID: "kube-system/coredns-78f679c54d-x9k2p", Name: "coredns", Image: "registry.k8s.io/coredns/coredns:v1.12.0", PodID: "kube-system/coredns-78f679c54d-x9k2p", Status: "CONTAINER_RUNNING", PID: 3544},
			{Namespace: "k8s.io", ID: "kube-system/kube-flannel-ds-7xkpq", Name: "kube-flannel", Image: "ghcr.io/flannel-io/flannel:v0.26.1", PodID: "kube-system/kube-flannel-ds-7xkpq", Status: "CONTAINER_RUNNING", PID: 2980},
		}
	}
	return &NodeContainers{NodeError: NodeError{Node: node}, Containers: containers}, nil
}

func (m *Mock) RestartContainer(_ context.Context, node, _, _, _ string) error {
	_, err := mockFind(node)
	return err
}

func (m *Mock) EtcdMembers(_ context.Context, node string) (*EtcdMembers, error) {
	mn, err := mockFind(node)
	if err != nil {
		return nil, err
	}
	if mn.mtype != "controlplane" {
		return nil, fmt.Errorf("%s: etcd is not available on worker nodes", node)
	}
	var members []EtcdMember
	for i, n := range mockNodes {
		if n.mtype != "controlplane" {
			continue
		}
		members = append(members, EtcdMember{
			ID:         fmt.Sprintf("%x", 0xa1b2c3d4e5f60000+uint64(i)),
			Hostname:   n.hostname,
			PeerURLs:   []string{"https://" + n.addr + ":2380"},
			ClientURLs: []string{"https://" + n.addr + ":2379"},
		})
	}
	return &EtcdMembers{NodeError: NodeError{Node: node}, Members: members}, nil
}

func (m *Mock) EtcdStatus(_ context.Context, nodes []string) []NodeEtcdStatus {
	leaderID := fmt.Sprintf("%x", uint64(0xa1b2c3d4e5f60000))
	out := make([]NodeEtcdStatus, 0, len(nodes))
	for i, node := range nodes {
		mn, err := mockFind(node)
		if err != nil {
			out = append(out, NodeEtcdStatus{NodeError: NodeError{Node: node, Error: err.Error()}})
			continue
		}
		if mn.mtype != "controlplane" {
			out = append(out, NodeEtcdStatus{NodeError: NodeError{Node: node, Error: "etcd is not available on worker nodes"}})
			continue
		}
		id := fmt.Sprintf("%x", 0xa1b2c3d4e5f60000+uint64(i))
		out = append(out, NodeEtcdStatus{
			NodeError:        NodeError{Node: node},
			MemberID:         id,
			Leader:           leaderID,
			IsLeader:         id == leaderID,
			DBSize:           34 << 20,
			DBSizeInUse:      21 << 20,
			RaftIndex:        128411 + uint64(time.Since(m.start).Seconds()),
			RaftTerm:         7,
			RaftAppliedIndex: 128411 + uint64(time.Since(m.start).Seconds()),
			ProtocolVersion:  "3.5",
		})
	}
	return out
}

func (m *Mock) EtcdAlarms(_ context.Context, nodes []string) []NodeEtcdAlarms {
	out := make([]NodeEtcdAlarms, 0, len(nodes))
	for _, node := range nodes {
		mn, err := mockFind(node)
		if err != nil || mn.mtype != "controlplane" {
			out = append(out, NodeEtcdAlarms{NodeError: NodeError{Node: node, Error: "etcd is not available on this node"}})
			continue
		}
		out = append(out, NodeEtcdAlarms{NodeError: NodeError{Node: node}, Alarms: []EtcdAlarm{}})
	}
	return out
}

func (m *Mock) EtcdAction(_ context.Context, node, action string) error {
	mn, err := mockFind(node)
	if err != nil {
		return err
	}
	if mn.mtype != "controlplane" {
		return fmt.Errorf("etcd is not available on worker nodes")
	}
	switch action {
	case "defrag", "disarm", "forfeit-leadership":
		return nil
	default:
		return fmt.Errorf("unknown etcd action %q", action)
	}
}

func (m *Mock) EtcdRemoveMember(_ context.Context, node string, _ uint64) error {
	_, err := mockFind(node)
	return err
}

func (m *Mock) EtcdSnapshot(_ context.Context, node string) (io.ReadCloser, error) {
	mn, err := mockFind(node)
	if err != nil {
		return nil, err
	}
	if mn.mtype != "controlplane" {
		return nil, fmt.Errorf("etcd is not available on worker nodes")
	}
	// A bolt-like header followed by padding — enough to look like a snapshot.
	data := make([]byte, 64<<10)
	copy(data, "bolt-mock-etcd-snapshot")
	return io.NopCloser(strings.NewReader(string(data))), nil
}

const mockMachineConfig = `version: v1alpha1
debug: false
persist: true
machine:
  type: %s
  token: %s
  ca:
    crt: %s
    key: %s
  certSANs: []
  kubelet:
    image: ghcr.io/siderolabs/kubelet:v1.34.1
    defaultRuntimeSeccompProfileEnabled: true
    disableManifestsDirectory: true
  network:
    hostname: %s
  install:
    disk: /dev/nvme0n1
    image: ghcr.io/siderolabs/installer:` + mockVersion + `
    wipe: false
  features:
    rbac: true
    stableHostname: true
    apidCheckExtKeyUsage: true
    diskQuotaSupport: true
    kubePrism:
      enabled: true
      port: 7445
    hostDNS:
      enabled: true
      forwardKubeDNSToHost: true
cluster:
  id: aXbq9_mock_cluster_idXXXXXXXXXXXXXXXXXXXXXXX=
  secret: %s
  controlPlane:
    endpoint: https://10.5.0.2:6443
  clusterName: mock-cluster
  network:
    dnsDomain: cluster.local
    podSubnets:
      - 10.244.0.0/16
    serviceSubnets:
      - 10.96.0.0/12
  token: %s
  ca:
    crt: %s
    key: %s
`

func (m *Mock) MachineConfig(_ context.Context, node string, redacted bool) (string, error) {
	mn, err := mockFind(node)
	if err != nil {
		return "", err
	}
	secret := func(v string) string {
		if redacted {
			return "'**.REDACTED.**'"
		}
		return v
	}
	return fmt.Sprintf(mockMachineConfig,
		mn.mtype,
		secret("hslpwg.2fpgsgmlnpsy3wnp"),
		"LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUJpekNDQVRHZ0F3SUJBZ0lSQUtCb21xb21x...",
		secret("LS0tLS1CRUdJTiBFRDI1NTE5IFBSSVZBVEUgS0VZLS0tLS0K..."),
		mn.hostname,
		secret("9oCJ31mock0clusterXsecret/Yik+mGSjcUH2dJGfPbZQg="),
		secret("dlhmccu.dkx3umlqfzcngdpj"),
		"LS0tLS1CRUdJTiBDRVJUSUZJQ0FURS0tLS0tCk1JSUJpVENDQVMrZ0F3SUJBZ0lRZGdDb21x...",
		secret("LS0tLS1CRUdJTiBFQyBQUklWQVRFIEtFWS0tLS0tCk1JR0hBZ0VB...")), nil
}

func (m *Mock) ApplyConfiguration(_ context.Context, node string, cfg []byte, mode string, dryRun bool) (*ApplyResult, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	if !strings.Contains(string(cfg), "version: v1alpha1") {
		return nil, fmt.Errorf("config validation failed: unknown config version")
	}
	details := "Applied configuration with a reboot"
	if dryRun {
		details = "Dry run summary:\nNo changes would be applied to the node immediately.\nConfig diff:\n  machine.network.hostname: changed"
	} else if mode == "NO_REBOOT" {
		details = "Applied configuration without a reboot"
	}
	return &ApplyResult{
		NodeError:   NodeError{Node: node},
		Mode:        mode,
		ModeDetails: details,
		Warnings:    []string{"use of deprecated field: cluster.allowSchedulingOnMasters"},
	}, nil
}

func (m *Mock) Reboot(_ context.Context, node, _ string) error      { _, err := mockFind(node); return err }
func (m *Mock) Shutdown(_ context.Context, node string, _ bool) error { _, err := mockFind(node); return err }
func (m *Mock) Rollback(_ context.Context, node string) error       { _, err := mockFind(node); return err }
func (m *Mock) Bootstrap(_ context.Context, node string) error      { _, err := mockFind(node); return err }

func (m *Mock) Upgrade(_ context.Context, node, image string, _, _ bool) (string, error) {
	if _, err := mockFind(node); err != nil {
		return "", err
	}
	if image == "" {
		return "", fmt.Errorf("upgrade image must not be empty")
	}
	return "Upgrade request received: " + image, nil
}

func (m *Mock) Reset(_ context.Context, node string, _, _ bool, _ string) error {
	_, err := mockFind(node)
	return err
}

func (m *Mock) Kubeconfig(_ context.Context, node string) ([]byte, error) {
	if node != "" {
		if _, err := mockFind(node); err != nil {
			return nil, err
		}
	}
	return []byte(`apiVersion: v1
kind: Config
clusters:
  - name: mock-cluster
    cluster:
      server: https://10.5.0.2:6443
      certificate-authority-data: LS0tLS1CRUdJTg==
contexts:
  - name: admin@mock-cluster
    context: {cluster: mock-cluster, user: admin@mock-cluster}
current-context: admin@mock-cluster
users:
  - name: admin@mock-cluster
    user: {client-certificate-data: LS0tLS1CRUdJTg==, client-key-data: LS0tLS1CRUdJTg==}
`), nil
}

func (m *Mock) LogsContainers(_ context.Context, node string) ([]string, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	return []string{"apid", "containerd", "cri", "etcd", "kubelet", "machined", "trustd", "kernel"}, nil
}

var mockLogTemplates = []string{
	`{"level":"info","msg":"health check successful","service":%q}`,
	`{"level":"info","msg":"reconciled resource","controller":"network.AddressSpecController"}`,
	`{"level":"info","msg":"serving gRPC request","method":"/machine.MachineService/ServiceList"}`,
	`{"level":"warn","msg":"retrying connection","attempt":2,"service":%q}`,
	`{"level":"info","msg":"synced node time","offset":"112µs"}`,
}

func (m *Mock) Logs(ctx context.Context, nodes []string, _, id, _ string, follow bool, tailLines int32) (<-chan LogLine, error) {
	for _, n := range nodes {
		if _, err := mockFind(n); err != nil {
			return nil, err
		}
	}
	return m.streamLines(ctx, nodes, follow, tailLines, func(node string, i int) string {
		tpl := mockLogTemplates[i%len(mockLogTemplates)]
		ts := time.Now().Add(-time.Duration(max(0, int(tailLines)-i)) * time.Second).Format(time.RFC3339)
		line := tpl
		if strings.Contains(tpl, "%q") {
			line = fmt.Sprintf(tpl, id)
		}
		return fmt.Sprintf(`{"ts":%q,%s`, ts, strings.TrimPrefix(line, "{"))
	}), nil
}

func (m *Mock) Dmesg(ctx context.Context, nodes []string, follow bool) (<-chan LogLine, error) {
	for _, n := range nodes {
		if _, err := mockFind(n); err != nil {
			return nil, err
		}
	}
	msgs := []string{
		"kernel: Linux version 6.12.45-talos",
		"kernel: eth0: link becomes ready",
		"kernel: EXT4-fs (nvme0n1p5): mounted filesystem with ordered data mode",
		"kernel: kubespan: peer 10.5.0.3 handshake complete",
		"kernel: audit: type=1334 audit(1718236000.123:42): prog-id=58 op=LOAD",
	}
	return m.streamLines(ctx, nodes, follow, 64, func(_ string, i int) string {
		return fmt.Sprintf("[%9.6f] %s", float64(i)*1.37+3.14, msgs[i%len(msgs)])
	}), nil
}

func (m *Mock) streamLines(ctx context.Context, nodes []string, follow bool, tail int32, gen func(node string, i int) string) <-chan LogLine {
	ch := make(chan LogLine, 64)
	go func() {
		defer close(ch)
		counters := map[string]int{}
		emit := func(node string) bool {
			i := counters[node]
			counters[node] = i + 1
			select {
			case ch <- LogLine{Node: node, Line: gen(node, i)}:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for range max(1, int(tail)) {
			for _, n := range nodes {
				if !emit(n) {
					return
				}
			}
		}
		if !follow {
			return
		}
		tick := time.NewTicker(700 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				n := nodes[rand.IntN(len(nodes))]
				if !emit(n) {
					return
				}
			}
		}
	}()
	return ch
}

func (m *Mock) Events(ctx context.Context, nodes []string, tailEvents int32) (<-chan Event, error) {
	for _, n := range nodes {
		if _, err := mockFind(n); err != nil {
			return nil, err
		}
	}
	ch := make(chan Event, 16)
	go func() {
		defer close(ch)
		i := 0
		emit := func() bool {
			node := nodes[rand.IntN(len(nodes))]
			i++
			var ev Event
			switch i % 3 {
			case 0:
				ev = Event{Node: node, Type: "MachineStatusEvent", ID: fmt.Sprintf("evt-%06d", i),
					Payload: map[string]any{"stage": "RUNNING", "status": map[string]any{"ready": true}}}
			case 1:
				ev = Event{Node: node, Type: "ServiceStateEvent", ID: fmt.Sprintf("evt-%06d", i),
					Payload: map[string]any{"service": mockServiceIDs[i%len(mockServiceIDs)], "action": "RUNNING", "message": "Health check successful"}}
			default:
				ev = Event{Node: node, Type: "SequenceEvent", ID: fmt.Sprintf("evt-%06d", i),
					Payload: map[string]any{"sequence": "bootSequence", "action": "NOOP"}}
			}
			ev.Time = time.Now().UnixMilli()
			select {
			case ch <- ev:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for range max(0, int(tailEvents)) {
			if !emit() {
				return
			}
		}
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !emit() {
					return
				}
			}
		}
	}()
	return ch, nil
}

func (m *Mock) HealthCheck(ctx context.Context) (<-chan string, error) {
	steps := []string{
		"discovered nodes: [\"10.5.0.2\" \"10.5.0.3\" \"10.5.0.4\"]",
		"waiting for etcd to be healthy: OK",
		"waiting for etcd members to be consistent across nodes: OK",
		"waiting for apid to be ready: OK",
		"waiting for all nodes memory sizes: OK",
		"waiting for kubelet to be healthy: OK",
		"waiting for all nodes to finish boot sequence: OK",
		"waiting for all k8s nodes to report: OK",
		"waiting for all control plane components to be ready: OK",
		"waiting for all k8s nodes to report ready: OK",
		"waiting for coredns to report ready: OK",
		"waiting for all k8s nodes to report schedulable: OK",
	}
	ch := make(chan string, len(steps))
	go func() {
		defer close(ch)
		for _, s := range steps {
			select {
			case <-ctx.Done():
				return
			case <-time.After(350 * time.Millisecond):
			}
			select {
			case ch <- s:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func (m *Mock) ListFiles(_ context.Context, node, path string) ([]FileInfo, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	switch strings.TrimSuffix(path, "/") {
	case "", "/":
		return []FileInfo{
			{Name: "/etc", RelativeName: "etc", IsDir: true, Mode: 0o755, Modified: now},
			{Name: "/var", RelativeName: "var", IsDir: true, Mode: 0o755, Modified: now},
			{Name: "/system", RelativeName: "system", IsDir: true, Mode: 0o755, Modified: now},
			{Name: "/opt", RelativeName: "opt", IsDir: true, Mode: 0o755, Modified: now},
		}, nil
	case "/etc":
		return []FileInfo{
			{Name: "/etc/hostname", RelativeName: "hostname", Size: 11, Mode: 0o644, Modified: now},
			{Name: "/etc/resolv.conf", RelativeName: "resolv.conf", Size: 64, Mode: 0o644, Modified: now},
			{Name: "/etc/os-release", RelativeName: "os-release", Size: 230, Mode: 0o644, Modified: now},
			{Name: "/etc/kubernetes", RelativeName: "kubernetes", IsDir: true, Mode: 0o755, Modified: now},
		}, nil
	default:
		return []FileInfo{}, nil
	}
}

func (m *Mock) ReadFile(_ context.Context, node, path string) (io.ReadCloser, error) {
	if _, err := mockFind(node); err != nil {
		return nil, err
	}
	switch path {
	case "/etc/hostname":
		return io.NopCloser(strings.NewReader("talos-cp-1\n")), nil
	case "/etc/os-release":
		return io.NopCloser(strings.NewReader("NAME=\"Talos\"\nVERSION=\"" + mockVersion + "\"\nID=talos\n")), nil
	case "/etc/resolv.conf":
		return io.NopCloser(strings.NewReader("nameserver 10.5.0.1\n")), nil
	default:
		return nil, fmt.Errorf("read %s: file not found", path)
	}
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

var _ Client = (*Mock)(nil)
