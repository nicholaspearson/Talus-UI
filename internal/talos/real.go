package talos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cosi-project/runtime/pkg/resource"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/emptypb"

	clusterapi "github.com/siderolabs/talos/pkg/machinery/api/cluster"
	"github.com/siderolabs/talos/pkg/machinery/api/common"
	machineapi "github.com/siderolabs/talos/pkg/machinery/api/machine"
	"github.com/siderolabs/talos/pkg/machinery/client"
	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"
	rescluster "github.com/siderolabs/talos/pkg/machinery/resources/cluster"
	resconfig "github.com/siderolabs/talos/pkg/machinery/resources/config"
	resruntime "github.com/siderolabs/talos/pkg/machinery/resources/runtime"
)

// RedactedPlaceholder replaces secret values in machine config views.
const RedactedPlaceholder = "**.REDACTED.**"

// ConfigSource supplies the parsed talosconfig. Generation increments whenever
// the config or selected context changes so cached connections are rebuilt.
type ConfigSource interface {
	Load() (cfg *clientconfig.Config, generation int64, err error)
}

// Real is the machinery-backed Client implementation.
type Real struct {
	src ConfigSource

	mu  sync.Mutex
	c   *client.Client
	gen int64
}

// NewReal returns a Client that talks to apid using the given config source.
func NewReal(src ConfigSource) *Real {
	return &Real{src: src, gen: -1}
}

// Close releases the cached gRPC connection.
func (r *Real) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c != nil {
		err := r.c.Close()
		r.c = nil
		r.gen = -1
		return err
	}
	return nil
}

func (r *Real) client() (*client.Client, error) {
	cfg, gen, err := r.src.Load()
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.c != nil && r.gen == gen {
		return r.c, nil
	}
	if r.c != nil {
		_ = r.c.Close()
		r.c = nil
	}
	c, err := client.New(context.Background(), client.WithConfig(cfg))
	if err != nil {
		return nil, fmt.Errorf("building talos client: %w", err)
	}
	r.c, r.gen = c, gen
	return c, nil
}

func nodeCtx(ctx context.Context, node string) context.Context {
	if node == "" {
		return ctx
	}
	// WithNode (singular "node" metadata) routes directly to the target node.
	// WithNodes would force apid into one-2-many proxy mode, which COSI
	// State/Get and other unary single-node calls do not support.
	return client.WithNode(ctx, node)
}

// nodeOf resolves which node a response message belongs to.
func nodeOf(md *common.Metadata, fallback string) string {
	if md != nil && md.GetHostname() != "" {
		return md.GetHostname()
	}
	return fallback
}

func mdErr(md *common.Metadata) string {
	if md == nil {
		return ""
	}
	return md.GetError()
}

func (r *Real) Status(context.Context) (*ClusterStatus, error) {
	cfg, _, err := r.src.Load()
	if err != nil {
		return nil, err
	}
	contexts := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		contexts = append(contexts, name)
	}
	sort.Strings(contexts)
	st := &ClusterStatus{Context: cfg.Context, Contexts: contexts}
	if c, ok := cfg.Contexts[cfg.Context]; ok && c != nil {
		st.Endpoints = c.Endpoints
		st.Nodes = c.Nodes
		st.Cluster = c.Cluster
	}
	return st, nil
}

func (r *Real) Overview(ctx context.Context, nodes []string) []NodeOverview {
	res := make(map[string]*NodeOverview, len(nodes))
	order := make([]string, 0, len(nodes))
	for _, n := range nodes {
		res[n] = &NodeOverview{NodeError: NodeError{Node: n}}
		order = append(order, n)
	}
	var mu sync.Mutex
	get := func(node string) *NodeOverview {
		mu.Lock()
		defer mu.Unlock()
		if o, ok := res[node]; ok {
			return o
		}
		o := &NodeOverview{NodeError: NodeError{Node: node}}
		res[node] = o
		order = append(order, node)
		return o
	}

	c, err := r.client()
	if err != nil {
		out := make([]NodeOverview, 0, len(order))
		for _, n := range order {
			out = append(out, NodeOverview{NodeError: NodeError{Node: n, Error: err.Error()}})
		}
		return out
	}

	fanCtx := client.WithNodes(ctx, nodes...)
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}

	var wg sync.WaitGroup
	run := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }

	run(func() {
		resp, err := c.Version(fanCtx)
		if err != nil {
			mu.Lock()
			for _, o := range res {
				if o.Error == "" {
					o.Error = err.Error()
				}
			}
			mu.Unlock()
			return
		}
		for _, msg := range resp.GetMessages() {
			o := get(nodeOf(msg.GetMetadata(), fallback))
			if e := mdErr(msg.GetMetadata()); e != "" {
				o.Error = e
				continue
			}
			o.TalosVersion = msg.GetVersion().GetTag()
			o.Platform = msg.GetPlatform().GetName()
		}
	})
	run(func() {
		resp, err := c.MachineClient.Hostname(fanCtx, &emptypb.Empty{})
		if err != nil {
			return
		}
		for _, msg := range resp.GetMessages() {
			o := get(nodeOf(msg.GetMetadata(), fallback))
			o.Hostname = msg.GetHostname()
		}
	})
	run(func() {
		resp, err := c.MachineClient.LoadAvg(fanCtx, &emptypb.Empty{})
		if err != nil {
			return
		}
		for _, msg := range resp.GetMessages() {
			o := get(nodeOf(msg.GetMetadata(), fallback))
			o.Load1, o.Load5, o.Load15 = msg.GetLoad1(), msg.GetLoad5(), msg.GetLoad15()
		}
	})
	run(func() {
		resp, err := c.Memory(fanCtx)
		if err != nil {
			return
		}
		for _, msg := range resp.GetMessages() {
			o := get(nodeOf(msg.GetMetadata(), fallback))
			mi := msg.GetMeminfo()
			// meminfo values are in KiB
			o.MemTotal = mi.GetMemtotal() << 10
			o.MemUsed = (mi.GetMemtotal() - mi.GetMemavailable()) << 10
		}
	})
	run(func() {
		resp, err := c.MachineClient.SystemStat(fanCtx, &emptypb.Empty{})
		if err != nil {
			return
		}
		for _, msg := range resp.GetMessages() {
			o := get(nodeOf(msg.GetMetadata(), fallback))
			o.CPUCores = len(msg.GetCpu())
			if bt := msg.GetBootTime(); bt > 0 {
				o.Uptime = time.Now().Unix() - int64(bt)
			}
		}
	})
	for _, node := range nodes {
		run(func() {
			stage, ready, unmet, mt, addrs, err := r.cosiNodeStatus(ctx, c, node)
			if err != nil {
				return
			}
			o := get(node)
			mu.Lock()
			o.Stage, o.Ready, o.Unmet, o.MachineType = stage, ready, unmet, mt
			if len(addrs) > 0 {
				o.Addresses = addrs
			}
			mu.Unlock()
		})
	}
	wg.Wait()

	out := make([]NodeOverview, 0, len(order))
	for _, n := range order {
		out = append(out, *res[n])
	}
	return out
}

// cosiNodeStatus reads MachineStatus and MachineType resources from one node.
func (r *Real) cosiNodeStatus(ctx context.Context, c *client.Client, node string) (stage string, ready bool, unmet []string, machineType string, addrs []string, err error) {
	nctx := nodeCtx(ctx, node)
	if res, e := c.COSI.Get(nctx, resource.NewMetadata(resruntime.NamespaceName, resruntime.MachineStatusType, resruntime.MachineStatusID, resource.VersionUndefined)); e == nil {
		if ms, ok := res.(*resruntime.MachineStatus); ok {
			spec := ms.TypedSpec()
			stage = spec.Stage.String()
			ready = spec.Status.Ready
			for _, u := range spec.Status.UnmetConditions {
				unmet = append(unmet, u.Name+": "+u.Reason)
			}
		}
	} else {
		err = e
	}
	if res, e := c.COSI.Get(nctx, resource.NewMetadata(resconfig.NamespaceName, resconfig.MachineTypeType, resconfig.MachineTypeID, resource.VersionUndefined)); e == nil {
		if mt, ok := res.(*resconfig.MachineType); ok {
			machineType = mt.MachineType().String()
		}
	}
	return stage, ready, unmet, machineType, addrs, err
}

func (r *Real) Members(ctx context.Context) ([]Member, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	st, err := r.Status(ctx)
	if err != nil {
		return nil, err
	}
	queryCtx := ctx
	if len(st.Nodes) > 0 {
		queryCtx = nodeCtx(ctx, st.Nodes[0])
	}
	list, err := c.COSI.List(queryCtx, resource.NewMetadata(rescluster.NamespaceName, rescluster.MemberType, "", resource.VersionUndefined))
	if err != nil {
		return nil, err
	}
	out := make([]Member, 0, len(list.Items))
	for _, item := range list.Items {
		m, ok := item.(*rescluster.Member)
		if !ok {
			continue
		}
		spec := m.TypedSpec()
		addrs := make([]string, 0, len(spec.Addresses))
		for _, a := range spec.Addresses {
			addrs = append(addrs, a.String())
		}
		out = append(out, Member{
			ID:              m.Metadata().ID(),
			Hostname:        spec.Hostname,
			Addresses:       addrs,
			MachineType:     spec.MachineType.String(),
			OperatingSystem: spec.OperatingSystem,
		})
	}
	return out, nil
}

func (r *Real) NodeDetail(ctx context.Context, node string) (*NodeDetail, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	nctx := nodeCtx(ctx, node)
	d := &NodeDetail{NodeError: NodeError{Node: node}}

	var (
		wg sync.WaitGroup
		mu sync.Mutex
	)
	var firstErr error
	run := func(f func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := f(); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}()
	}

	run(func() error {
		resp, err := c.Version(nctx)
		if err != nil {
			return err
		}
		for _, msg := range resp.GetMessages() {
			d.TalosVersion = msg.GetVersion().GetTag()
			d.GoVersion = msg.GetVersion().GetGoVersion()
			d.Arch = msg.GetVersion().GetArch()
			d.Platform = msg.GetPlatform().GetName()
		}
		return nil
	})
	run(func() error {
		resp, err := c.MachineClient.Hostname(nctx, &emptypb.Empty{})
		if err != nil {
			return nil //nolint:nilerr // best effort
		}
		for _, msg := range resp.GetMessages() {
			d.Hostname = msg.GetHostname()
		}
		return nil
	})
	run(func() error {
		stage, ready, unmet, mt, _, _ := r.cosiNodeStatus(ctx, c, node)
		mu.Lock()
		d.Stage, d.Ready, d.Unmet, d.MachineType = stage, ready, unmet, mt
		mu.Unlock()
		return nil
	})
	run(func() error {
		resp, err := c.MachineClient.CPUInfo(nctx, &emptypb.Empty{})
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			for _, cpu := range msg.GetCpuInfo() {
				d.CPUs = append(d.CPUs, CPU{ModelName: cpu.GetModelName(), MHz: cpu.GetCpuMhz(), Cores: cpu.GetCpuCores()})
			}
		}
		return nil
	})
	run(func() error {
		resp, err := c.Memory(nctx)
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			mi := msg.GetMeminfo()
			d.Memory = &MemoryStats{
				Total:     mi.GetMemtotal() << 10,
				Available: mi.GetMemavailable() << 10,
				Used:      (mi.GetMemtotal() - mi.GetMemavailable()) << 10,
				Cached:    mi.GetCached() << 10,
				SwapTotal: mi.GetSwaptotal() << 10,
				SwapFree:  mi.GetSwapfree() << 10,
			}
		}
		return nil
	})
	run(func() error {
		resp, err := c.MachineClient.LoadAvg(nctx, &emptypb.Empty{})
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			d.Load = &LoadAvg{Load1: msg.GetLoad1(), Load5: msg.GetLoad5(), Load15: msg.GetLoad15()}
		}
		return nil
	})
	run(func() error {
		resp, err := c.Mounts(nctx)
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			for _, s := range msg.GetStats() {
				d.Mounts = append(d.Mounts, Mount{Filesystem: s.GetFilesystem(), MountedOn: s.GetMountedOn(), Size: s.GetSize(), Available: s.GetAvailable()})
			}
		}
		return nil
	})
	run(func() error {
		resp, err := c.Disks(nctx)
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			for _, disk := range msg.GetDisks() {
				d.Disks = append(d.Disks, Disk{
					DeviceName: disk.GetDeviceName(),
					Model:      disk.GetModel(),
					Serial:     disk.GetSerial(),
					Size:       disk.GetSize(),
					Type:       strings.ToLower(disk.GetType().String()),
					SystemDisk: disk.GetSystemDisk(),
					ReadOnly:   disk.GetReadonly(),
					BusPath:    disk.GetBusPath(),
				})
			}
		}
		return nil
	})
	run(func() error {
		resp, err := c.MachineClient.NetworkDeviceStats(nctx, &emptypb.Empty{})
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			for _, dev := range msg.GetDevices() {
				d.NetDevs = append(d.NetDevs, NetDevStats{
					Name: dev.GetName(), RxBytes: dev.GetRxBytes(), TxBytes: dev.GetTxBytes(),
					RxPackets: dev.GetRxPackets(), TxPackets: dev.GetTxPackets(),
					RxErrors: dev.GetRxErrors(), TxErrors: dev.GetTxErrors(),
				})
			}
		}
		return nil
	})
	run(func() error {
		resp, err := c.MachineClient.SystemStat(nctx, &emptypb.Empty{})
		if err != nil {
			return nil //nolint:nilerr
		}
		for _, msg := range resp.GetMessages() {
			if bt := msg.GetBootTime(); bt > 0 {
				d.Uptime = time.Now().Unix() - int64(bt)
			}
		}
		return nil
	})
	wg.Wait()

	if firstErr != nil && d.TalosVersion == "" {
		return nil, firstErr
	}
	return d, nil
}

func (r *Real) Services(ctx context.Context, nodes []string) []NodeServices {
	c, err := r.client()
	if err != nil {
		return errResults(nodes, err, func(ne NodeError) NodeServices { return NodeServices{NodeError: ne} })
	}
	resp, err := c.ServiceList(client.WithNodes(ctx, nodes...))
	if err != nil && resp == nil {
		return errResults(nodes, err, func(ne NodeError) NodeServices { return NodeServices{NodeError: ne} })
	}
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}
	out := make([]NodeServices, 0, len(resp.GetMessages()))
	for _, msg := range resp.GetMessages() {
		ns := NodeServices{NodeError: NodeError{Node: nodeOf(msg.GetMetadata(), fallback), Error: mdErr(msg.GetMetadata())}}
		for _, s := range msg.GetServices() {
			svc := Service{ID: s.GetId(), State: s.GetState()}
			if h := s.GetHealth(); h != nil && !h.GetUnknown() {
				healthy := h.GetHealthy()
				svc.Healthy = &healthy
				svc.LastMessage = h.GetLastMessage()
				if ts := h.GetLastChange(); ts != nil {
					svc.LastChange = ts.AsTime()
				}
			}
			for _, ev := range s.GetEvents().GetEvents() {
				svc.Events = append(svc.Events, ev.GetMsg())
			}
			ns.Services = append(ns.Services, svc)
		}
		out = append(out, ns)
	}
	return out
}

func (r *Real) ServiceAction(ctx context.Context, node, id, action string) (string, error) {
	c, err := r.client()
	if err != nil {
		return "", err
	}
	nctx := nodeCtx(ctx, node)
	switch action {
	case "start":
		resp, err := c.ServiceStart(nctx, id)
		if err != nil {
			return "", err
		}
		return firstResp(resp.GetMessages(), func(m *machineapi.ServiceStart) string { return m.GetResp() }), nil
	case "stop":
		resp, err := c.ServiceStop(nctx, id)
		if err != nil {
			return "", err
		}
		return firstResp(resp.GetMessages(), func(m *machineapi.ServiceStop) string { return m.GetResp() }), nil
	case "restart":
		resp, err := c.ServiceRestart(nctx, id)
		if err != nil {
			return "", err
		}
		return firstResp(resp.GetMessages(), func(m *machineapi.ServiceRestart) string { return m.GetResp() }), nil
	default:
		return "", fmt.Errorf("unknown service action %q", action)
	}
}

func (r *Real) Processes(ctx context.Context, node string) (*NodeProcesses, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	resp, err := c.Processes(nodeCtx(ctx, node))
	if err != nil {
		return nil, err
	}
	out := &NodeProcesses{NodeError: NodeError{Node: node}}
	for _, msg := range resp.GetMessages() {
		for _, p := range msg.GetProcesses() {
			out.Processes = append(out.Processes, Process{
				PID: p.GetPid(), State: p.GetState(), Threads: p.GetThreads(),
				CPUTime: p.GetCpuTime(), VirtualMemory: p.GetVirtualMemory(),
				ResidentMemory: p.GetResidentMemory(), Command: p.GetCommand(), Args: p.GetArgs(),
			})
		}
	}
	return out, nil
}

func driverOf(driver string) (common.ContainerDriver, string) {
	if driver == "cri" {
		return common.ContainerDriver_CRI, "k8s.io"
	}
	return common.ContainerDriver_CONTAINERD, "system"
}

func (r *Real) Containers(ctx context.Context, node, driver string) (*NodeContainers, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	drv, ns := driverOf(driver)
	resp, err := c.Containers(nodeCtx(ctx, node), ns, drv)
	if err != nil {
		return nil, err
	}
	out := &NodeContainers{NodeError: NodeError{Node: node}}
	for _, msg := range resp.GetMessages() {
		for _, ct := range msg.GetContainers() {
			out.Containers = append(out.Containers, Container{
				Namespace: ct.GetNamespace(), ID: ct.GetId(), Name: ct.GetName(),
				Image: ct.GetImage(), PodID: ct.GetPodId(), Status: ct.GetStatus(), PID: ct.GetPid(),
			})
		}
	}
	return out, nil
}

func (r *Real) RestartContainer(ctx context.Context, node, namespace, driver, id string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	drv, ns := driverOf(driver)
	if namespace != "" {
		ns = namespace
	}
	return c.Restart(nodeCtx(ctx, node), ns, drv, id)
}

func (r *Real) EtcdMembers(ctx context.Context, node string) (*EtcdMembers, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	resp, err := c.EtcdMemberList(nodeCtx(ctx, node), &machineapi.EtcdMemberListRequest{})
	if err != nil {
		return nil, err
	}
	out := &EtcdMembers{NodeError: NodeError{Node: node}}
	for _, msg := range resp.GetMessages() {
		for _, m := range msg.GetMembers() {
			out.Members = append(out.Members, EtcdMember{
				ID:         fmt.Sprintf("%x", m.GetId()),
				Hostname:   m.GetHostname(),
				PeerURLs:   m.GetPeerUrls(),
				ClientURLs: m.GetClientUrls(),
				IsLearner:  m.GetIsLearner(),
			})
		}
	}
	return out, nil
}

func (r *Real) EtcdStatus(ctx context.Context, nodes []string) []NodeEtcdStatus {
	c, err := r.client()
	if err != nil {
		return errResults(nodes, err, func(ne NodeError) NodeEtcdStatus { return NodeEtcdStatus{NodeError: ne} })
	}
	resp, err := c.EtcdStatus(client.WithNodes(ctx, nodes...))
	if err != nil && resp == nil {
		return errResults(nodes, err, func(ne NodeError) NodeEtcdStatus { return NodeEtcdStatus{NodeError: ne} })
	}
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}
	out := make([]NodeEtcdStatus, 0, len(resp.GetMessages()))
	for _, msg := range resp.GetMessages() {
		st := NodeEtcdStatus{NodeError: NodeError{Node: nodeOf(msg.GetMetadata(), fallback), Error: mdErr(msg.GetMetadata())}}
		if ms := msg.GetMemberStatus(); ms != nil {
			st.MemberID = fmt.Sprintf("%x", ms.GetMemberId())
			st.Leader = fmt.Sprintf("%x", ms.GetLeader())
			st.IsLeader = ms.GetMemberId() == ms.GetLeader()
			st.IsLearner = ms.GetIsLearner()
			st.DBSize = ms.GetDbSize()
			st.DBSizeInUse = ms.GetDbSizeInUse()
			st.RaftIndex = ms.GetRaftIndex()
			st.RaftTerm = ms.GetRaftTerm()
			st.RaftAppliedIndex = ms.GetRaftAppliedIndex()
			st.ProtocolVersion = ms.GetProtocolVersion()
			st.Errors = ms.GetErrors()
		}
		out = append(out, st)
	}
	return out
}

func (r *Real) EtcdAlarms(ctx context.Context, nodes []string) []NodeEtcdAlarms {
	c, err := r.client()
	if err != nil {
		return errResults(nodes, err, func(ne NodeError) NodeEtcdAlarms { return NodeEtcdAlarms{NodeError: ne} })
	}
	resp, err := c.EtcdAlarmList(client.WithNodes(ctx, nodes...))
	if err != nil && resp == nil {
		return errResults(nodes, err, func(ne NodeError) NodeEtcdAlarms { return NodeEtcdAlarms{NodeError: ne} })
	}
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}
	out := make([]NodeEtcdAlarms, 0, len(resp.GetMessages()))
	for _, msg := range resp.GetMessages() {
		na := NodeEtcdAlarms{NodeError: NodeError{Node: nodeOf(msg.GetMetadata(), fallback), Error: mdErr(msg.GetMetadata())}, Alarms: []EtcdAlarm{}}
		for _, a := range msg.GetMemberAlarms() {
			na.Alarms = append(na.Alarms, EtcdAlarm{MemberID: fmt.Sprintf("%x", a.GetMemberId()), Type: a.GetAlarm().String()})
		}
		out = append(out, na)
	}
	return out
}

func (r *Real) EtcdAction(ctx context.Context, node, action string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	nctx := nodeCtx(ctx, node)
	switch action {
	case "defrag":
		_, err = c.EtcdDefragment(nctx)
	case "disarm":
		_, err = c.EtcdAlarmDisarm(nctx)
	case "forfeit-leadership":
		_, err = c.EtcdForfeitLeadership(nctx, &machineapi.EtcdForfeitLeadershipRequest{})
	default:
		return fmt.Errorf("unknown etcd action %q", action)
	}
	return err
}

func (r *Real) EtcdRemoveMember(ctx context.Context, node string, memberID uint64) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	return c.EtcdRemoveMemberByID(nodeCtx(ctx, node), &machineapi.EtcdRemoveMemberByIDRequest{MemberId: memberID})
}

func (r *Real) EtcdSnapshot(ctx context.Context, node string) (io.ReadCloser, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	return c.EtcdSnapshot(nodeCtx(ctx, node), &machineapi.EtcdSnapshotRequest{})
}

func (r *Real) MachineConfig(ctx context.Context, node string, redacted bool) (string, error) {
	c, err := r.client()
	if err != nil {
		return "", err
	}
	res, err := c.COSI.Get(nodeCtx(ctx, node), resource.NewMetadata(resconfig.NamespaceName, resconfig.MachineConfigType, resconfig.ActiveID, resource.VersionUndefined))
	if err != nil {
		return "", err
	}
	mc, ok := res.(*resconfig.MachineConfig)
	if !ok {
		return "", fmt.Errorf("unexpected resource type %T", res)
	}
	if redacted {
		b, err := mc.Provider().RedactSecrets(RedactedPlaceholder).Bytes()
		return string(b), err
	}
	b, err := mc.Provider().Bytes()
	return string(b), err
}

var applyModes = map[string]machineapi.ApplyConfigurationRequest_Mode{
	"AUTO":      machineapi.ApplyConfigurationRequest_AUTO,
	"NO_REBOOT": machineapi.ApplyConfigurationRequest_NO_REBOOT,
	"REBOOT":    machineapi.ApplyConfigurationRequest_REBOOT,
	"STAGED":    machineapi.ApplyConfigurationRequest_STAGED,
	"TRY":       machineapi.ApplyConfigurationRequest_TRY,
}

func (r *Real) ApplyConfiguration(ctx context.Context, node string, cfg []byte, mode string, dryRun bool) (*ApplyResult, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	m, ok := applyModes[strings.ToUpper(mode)]
	if !ok {
		return nil, fmt.Errorf("unknown apply mode %q", mode)
	}
	resp, err := c.ApplyConfiguration(nodeCtx(ctx, node), &machineapi.ApplyConfigurationRequest{
		Data: cfg, Mode: m, DryRun: dryRun,
	})
	if err != nil {
		return nil, err
	}
	out := &ApplyResult{NodeError: NodeError{Node: node}}
	for _, msg := range resp.GetMessages() {
		out.Mode = msg.GetMode().String()
		out.ModeDetails = msg.GetModeDetails()
		out.Warnings = msg.GetWarnings()
	}
	return out, nil
}

func (r *Real) Reboot(ctx context.Context, node, mode string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	opts := []client.RebootMode{}
	if strings.EqualFold(mode, "POWERCYCLE") {
		opts = append(opts, client.WithRebootMode(machineapi.RebootRequest_POWERCYCLE))
	}
	return c.Reboot(nodeCtx(ctx, node), opts...)
}

func (r *Real) Shutdown(ctx context.Context, node string, force bool) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	return c.Shutdown(nodeCtx(ctx, node), client.WithShutdownForce(force))
}

func (r *Real) Upgrade(ctx context.Context, node, image string, stage, force bool) (string, error) {
	c, err := r.client()
	if err != nil {
		return "", err
	}
	resp, err := c.Upgrade(nodeCtx(ctx, node), image, stage, force)
	if err != nil {
		return "", err
	}
	return firstResp(resp.GetMessages(), func(m *machineapi.Upgrade) string { return m.GetAck() }), nil
}

func (r *Real) Rollback(ctx context.Context, node string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	return c.Rollback(nodeCtx(ctx, node))
}

var wipeModes = map[string]machineapi.ResetRequest_WipeMode{
	"ALL":         machineapi.ResetRequest_ALL,
	"SYSTEM_DISK": machineapi.ResetRequest_SYSTEM_DISK,
	"USER_DISKS":  machineapi.ResetRequest_USER_DISKS,
}

func (r *Real) Reset(ctx context.Context, node string, graceful, reboot bool, wipeMode string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	wm, ok := wipeModes[strings.ToUpper(wipeMode)]
	if !ok {
		return fmt.Errorf("unknown wipe mode %q", wipeMode)
	}
	return c.ResetGeneric(nodeCtx(ctx, node), &machineapi.ResetRequest{
		Graceful: graceful, Reboot: reboot, Mode: wm,
	})
}

func (r *Real) Bootstrap(ctx context.Context, node string) error {
	c, err := r.client()
	if err != nil {
		return err
	}
	return c.Bootstrap(nodeCtx(ctx, node), &machineapi.BootstrapRequest{})
}

func (r *Real) Kubeconfig(ctx context.Context, node string) ([]byte, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	return c.Kubeconfig(nodeCtx(ctx, node))
}

func (r *Real) LogsContainers(ctx context.Context, node string) ([]string, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	resp, err := c.LogsContainers(nodeCtx(ctx, node))
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, msg := range resp.GetMessages() {
		ids = append(ids, msg.GetIds()...)
	}
	sort.Strings(ids)
	return ids, nil
}

func (r *Real) Logs(ctx context.Context, nodes []string, namespace, id, driver string, follow bool, tailLines int32) (<-chan LogLine, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	drv, ns := driverOf(driver)
	if namespace != "" {
		ns = namespace
	}
	stream, err := c.Logs(client.WithNodes(ctx, nodes...), ns, drv, id, follow, tailLines)
	if err != nil {
		return nil, err
	}
	return dataStreamLines(stream, nodes), nil
}

func (r *Real) Dmesg(ctx context.Context, nodes []string, follow bool) (<-chan LogLine, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	stream, err := c.Dmesg(client.WithNodes(ctx, nodes...), follow, false)
	if err != nil {
		return nil, err
	}
	return dataStreamLines(stream, nodes), nil
}

// dataReceiver is satisfied by the Logs and Dmesg stream clients.
type dataReceiver interface {
	Recv() (*common.Data, error)
}

func dataStreamLines(stream dataReceiver, nodes []string) <-chan LogLine {
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}
	ch := make(chan LogLine, 256)
	go func() {
		defer close(ch)
		buffers := map[string]*bytes.Buffer{}
		for {
			data, err := stream.Recv()
			if err != nil {
				for node, buf := range buffers {
					if buf.Len() > 0 {
						ch <- LogLine{Node: node, Line: buf.String()}
					}
				}
				return
			}
			node := nodeOf(data.GetMetadata(), fallback)
			if e := mdErr(data.GetMetadata()); e != "" {
				ch <- LogLine{Node: node, Line: "<error> " + e}
				continue
			}
			buf, ok := buffers[node]
			if !ok {
				buf = &bytes.Buffer{}
				buffers[node] = buf
			}
			buf.Write(data.GetBytes())
			for {
				line, err := buf.ReadString('\n')
				if err != nil {
					// partial line: keep it buffered
					buf.WriteString(line)
					break
				}
				ch <- LogLine{Node: node, Line: strings.TrimRight(line, "\r\n")}
			}
		}
	}()
	return ch
}

func (r *Real) Events(ctx context.Context, nodes []string, tailEvents int32) (<-chan Event, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	opts := []client.EventsOptionFunc{}
	if tailEvents != 0 {
		opts = append(opts, client.WithTailEvents(tailEvents))
	}
	stream, err := c.Events(client.WithNodes(ctx, nodes...), opts...)
	if err != nil {
		return nil, err
	}
	fallback := ""
	if len(nodes) == 1 {
		fallback = nodes[0]
	}
	ch := make(chan Event, 64)
	go func() {
		defer close(ch)
		for {
			ev, err := stream.Recv()
			if err != nil {
				return
			}
			node := nodeOf(ev.GetMetadata(), fallback)
			out := Event{Node: node, ID: ev.GetId(), ActorID: ev.GetActorId(), Time: time.Now().UnixMilli()}
			if data := ev.GetData(); data != nil {
				out.Type = shortTypeURL(data.GetTypeUrl())
				if msg, err := data.UnmarshalNew(); err == nil {
					if raw, err := protojson.Marshal(msg); err == nil {
						out.Payload = json.RawMessage(raw)
					}
				}
				if out.Payload == nil {
					out.Payload = map[string]string{"typeUrl": data.GetTypeUrl()}
				}
			}
			select {
			case ch <- out:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func shortTypeURL(u string) string {
	if i := strings.LastIndexAny(u, "/."); i >= 0 {
		return u[i+1:]
	}
	return u
}

func (r *Real) HealthCheck(ctx context.Context) (<-chan string, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	stream, err := c.ClusterHealthCheck(ctx, 3*time.Minute, &clusterapi.ClusterInfo{})
	if err != nil {
		return nil, err
	}
	ch := make(chan string, 32)
	go func() {
		defer close(ch)
		for {
			msg, err := stream.Recv()
			if err != nil {
				if err != io.EOF {
					select {
					case ch <- "ERROR: " + err.Error():
					case <-ctx.Done():
					}
				}
				return
			}
			line := msg.GetMessage()
			if e := mdErr(msg.GetMetadata()); e != "" {
				line = "ERROR: " + e
			}
			select {
			case ch <- line:
			case <-ctx.Done():
				return
			}
		}
	}()
	return ch, nil
}

func (r *Real) ListFiles(ctx context.Context, node, path string) ([]FileInfo, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	stream, err := c.LS(nodeCtx(ctx, node), &machineapi.ListRequest{Root: path})
	if err != nil {
		return nil, err
	}
	var out []FileInfo
	for {
		fi, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				break
			}
			if len(out) > 0 {
				break
			}
			return nil, err
		}
		if e := mdErr(fi.GetMetadata()); e != "" {
			return nil, fmt.Errorf("%s", e)
		}
		out = append(out, FileInfo{
			Name:         fi.GetName(),
			RelativeName: fi.GetRelativeName(),
			Size:         fi.GetSize(),
			Mode:         fi.GetMode(),
			Modified:     fi.GetModified(),
			IsDir:        fi.GetIsDir(),
			Link:         fi.GetLink(),
			Error:        fi.GetError(),
		})
	}
	return out, nil
}

func (r *Real) ReadFile(ctx context.Context, node, path string) (io.ReadCloser, error) {
	c, err := r.client()
	if err != nil {
		return nil, err
	}
	return c.Read(nodeCtx(ctx, node), path)
}

// errResults builds one failed result per node.
func errResults[T any](nodes []string, err error, mk func(NodeError) T) []T {
	out := make([]T, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, mk(NodeError{Node: n, Error: err.Error()}))
	}
	return out
}

func firstResp[T any](msgs []T, f func(T) string) string {
	for _, m := range msgs {
		if s := f(m); s != "" {
			return s
		}
	}
	return "ok"
}

var _ Client = (*Real)(nil)
