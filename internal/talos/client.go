package talos

import (
	"context"
	"errors"
	"io"
)

// ErrNotConfigured is returned when no talosconfig has been provided yet.
var ErrNotConfigured = errors.New("no talosconfig configured")

// Client is the interface the API layer depends on. It is implemented by the
// real machinery-backed client and by the mock client (MOCK_MODE=true).
//
// Methods that accept a list of nodes fan the request out and return one
// result per node; per-node failures are reported in the result's Error field
// rather than failing the whole call.
type Client interface {
	// Status returns the active context information (no network calls).
	Status(ctx context.Context) (*ClusterStatus, error)

	// Overview returns dashboard rows for the given nodes.
	Overview(ctx context.Context, nodes []string) []NodeOverview
	// Members lists discovered cluster members (asks the first reachable node).
	Members(ctx context.Context) ([]Member, error)
	// NodeDetail returns the node page payload.
	NodeDetail(ctx context.Context, node string) (*NodeDetail, error)

	// Services lists services per node.
	Services(ctx context.Context, nodes []string) []NodeServices
	// ServiceAction performs start|stop|restart on a service.
	ServiceAction(ctx context.Context, node, id, action string) (string, error)

	Processes(ctx context.Context, node string) (*NodeProcesses, error)
	Containers(ctx context.Context, node, driver string) (*NodeContainers, error)
	RestartContainer(ctx context.Context, node, namespace, driver, id string) error

	EtcdMembers(ctx context.Context, node string) (*EtcdMembers, error)
	EtcdStatus(ctx context.Context, nodes []string) []NodeEtcdStatus
	EtcdAlarms(ctx context.Context, nodes []string) []NodeEtcdAlarms
	// EtcdAction performs defrag|disarm|forfeit-leadership on one node.
	EtcdAction(ctx context.Context, node, action string) error
	EtcdRemoveMember(ctx context.Context, node string, memberID uint64) error
	// EtcdSnapshot streams an etcd backup database.
	EtcdSnapshot(ctx context.Context, node string) (io.ReadCloser, error)

	// MachineConfig returns the active machine config YAML (optionally redacted).
	MachineConfig(ctx context.Context, node string, redacted bool) (string, error)
	ApplyConfiguration(ctx context.Context, node string, cfg []byte, mode string, dryRun bool) (*ApplyResult, error)

	Reboot(ctx context.Context, node, mode string) error
	Shutdown(ctx context.Context, node string, force bool) error
	Upgrade(ctx context.Context, node, image string, stage, force bool) (string, error)
	Rollback(ctx context.Context, node string) error
	Reset(ctx context.Context, node string, graceful, reboot bool, wipeMode string) error
	Bootstrap(ctx context.Context, node string) error

	Kubeconfig(ctx context.Context, node string) ([]byte, error)

	// LogsContainers returns the ids of registered log containers (for the picker).
	LogsContainers(ctx context.Context, node string) ([]string, error)
	// Logs streams service/container logs. The channel closes on EOF or ctx cancel.
	Logs(ctx context.Context, nodes []string, namespace, id, driver string, follow bool, tailLines int32) (<-chan LogLine, error)
	// Dmesg streams the kernel log.
	Dmesg(ctx context.Context, nodes []string, follow bool) (<-chan LogLine, error)
	// Events streams machine events.
	Events(ctx context.Context, nodes []string, tailEvents int32) (<-chan Event, error)
	// HealthCheck runs the cluster health check and streams progress messages.
	HealthCheck(ctx context.Context) (<-chan string, error)

	// ListFiles lists a directory on a node (read-only file browser).
	ListFiles(ctx context.Context, node, path string) ([]FileInfo, error)
	// ReadFile streams a file's contents.
	ReadFile(ctx context.Context, node, path string) (io.ReadCloser, error)
}
