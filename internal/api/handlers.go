package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nickpearson/talos-ui/internal/store"
	"github.com/nickpearson/talos-ui/internal/talos"
)

func contextWithTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}

// nodesParam resolves the target node list: ?nodes=a,b,c or the configured
// nodes, falling back to the configured endpoints.
func (s *Server) nodesParam(r *http.Request) ([]string, error) {
	if q := r.URL.Query().Get("nodes"); q != "" {
		var nodes []string
		for _, n := range strings.Split(q, ",") {
			if n = strings.TrimSpace(n); n != "" {
				nodes = append(nodes, n)
			}
		}
		return nodes, nil
	}
	st, err := s.client.Status(r.Context())
	if err != nil {
		return nil, err
	}
	if len(st.Nodes) > 0 {
		return st.Nodes, nil
	}
	return st.Endpoints, nil
}

// nodeParam resolves a single target node: ?node= or the first configured node.
func (s *Server) nodeParam(r *http.Request) (string, error) {
	if n := r.URL.Query().Get("node"); n != "" {
		return n, nil
	}
	nodes, err := s.nodesParam(r)
	if err != nil {
		return "", err
	}
	if len(nodes) == 0 {
		return "", fmt.Errorf("no nodes configured: pass ?node=")
	}
	return nodes[0], nil
}

func (s *Server) audit(r *http.Request, action, node, detail string, err error) {
	st := "ok"
	if err != nil {
		st = "error: " + err.Error()
	}
	s.store.Audit(store.AuditEntry{Action: action, Node: node, Detail: detail, Status: st})
}

// --- auth ---

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Password string `json:"password"`
	}](w, r)
	if !ok {
		return
	}
	token, csrf, err := s.auth.Login(r, body.Password)
	if err != nil {
		s.audit(r, "auth.login", "", "", err)
		writeErr(w, http.StatusUnauthorized, "login_failed", err.Error())
		return
	}
	s.auth.SetSessionCookie(w, token)
	s.audit(r, "auth.login", "", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"csrf": csrf})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.Logout(r)
	s.auth.ClearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	authenticated := s.auth.Check(&http.Request{Method: http.MethodGet, Header: r.Header}) == nil
	writeJSON(w, http.StatusOK, map[string]any{
		"authRequired":  s.auth.Enabled(),
		"authenticated": authenticated,
		"csrf":          s.auth.CSRFToken(r),
	})
}

// --- configuration / context ---

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.client.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUploadTalosconfig(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Config string `json:"config"`
	}](w, r)
	if !ok {
		return
	}
	err := s.store.SetTalosconfig([]byte(body.Config))
	s.audit(r, "talosconfig.upload", "", "", err)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid_talosconfig", err.Error())
		return
	}
	st, err := s.client.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSetContext(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Context string `json:"context"`
	}](w, r)
	if !ok {
		return
	}
	err := s.store.SetContext(body.Context)
	s.audit(r, "context.switch", "", body.Context, err)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_context", err.Error())
		return
	}
	st, err := s.client.Status(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// --- nodes ---

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": s.client.Overview(r.Context(), nodes)})
}

func (s *Server) handleMembers(w http.ResponseWriter, r *http.Request) {
	members, err := s.client.Members(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleNodeDetail(w http.ResponseWriter, r *http.Request) {
	d, err := s.client.NodeDetail(r.Context(), r.PathValue("node"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// --- services ---

func (s *Server) handleNodeServices(w http.ResponseWriter, r *http.Request) {
	res := s.client.Services(r.Context(), []string{r.PathValue("node")})
	if len(res) == 0 {
		s.fail(w, r, fmt.Errorf("no response"))
		return
	}
	writeJSON(w, http.StatusOK, res[0])
}

func (s *Server) handleServiceAction(w http.ResponseWriter, r *http.Request) {
	node, id, action := r.PathValue("node"), r.PathValue("id"), r.PathValue("action")
	switch action {
	case "start", "stop", "restart":
	default:
		writeErr(w, http.StatusBadRequest, "bad_action", "action must be start, stop, or restart")
		return
	}
	resp, err := s.client.ServiceAction(r.Context(), node, id, action)
	s.audit(r, "service."+action, node, id, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"response": resp})
}

// --- processes / containers ---

func (s *Server) handleProcesses(w http.ResponseWriter, r *http.Request) {
	p, err := s.client.Processes(r.Context(), r.PathValue("node"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleContainers(w http.ResponseWriter, r *http.Request) {
	driver := r.URL.Query().Get("driver")
	if driver == "" {
		driver = "cri"
	}
	c, err := s.client.Containers(r.Context(), r.PathValue("node"), driver)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleRestartContainer(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Namespace string `json:"namespace"`
		Driver    string `json:"driver"`
		ID        string `json:"id"`
		Confirm   bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.RestartContainer(r.Context(), node, body.Namespace, body.Driver, body.ID)
	s.audit(r, "container.restart", node, body.ID, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLogsContainers(w http.ResponseWriter, r *http.Request) {
	ids, err := s.client.LogsContainers(r.Context(), r.PathValue("node"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ids": ids})
}

// --- etcd ---

func (s *Server) handleEtcdMembers(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	m, err := s.client.EtcdMembers(r.Context(), node)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleEtcdStatus(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": s.client.EtcdStatus(r.Context(), nodes)})
}

func (s *Server) handleEtcdAlarms(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.nodesParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": s.client.EtcdAlarms(r.Context(), nodes)})
}

func (s *Server) handleEtcdAction(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Node    string `json:"node"`
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.EtcdAction(r.Context(), body.Node, body.Action)
	s.audit(r, "etcd."+body.Action, body.Node, "", err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEtcdRemoveMember(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Node     string `json:"node"`
		MemberID string `json:"memberId"` // hex
		Confirm  bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	id, err := strconv.ParseUint(body.MemberID, 16, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_member_id", "memberId must be a hex member ID")
		return
	}
	err = s.client.EtcdRemoveMember(r.Context(), body.Node, id)
	s.audit(r, "etcd.remove-member", body.Node, body.MemberID, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEtcdSnapshot(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rc, err := s.client.EtcdSnapshot(r.Context(), node)
	s.audit(r, "etcd.snapshot", node, "", err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="etcd-snapshot-%s.db"`, time.Now().UTC().Format("20060102-150405")))
	_, _ = io.Copy(w, rc)
}

// --- machine config ---

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redacted := r.URL.Query().Get("redacted") != "false"
	if !redacted {
		s.audit(r, "config.view-unredacted", node, "", nil)
	}
	cfg, err := s.client.MachineConfig(r.Context(), node, redacted)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": node, "redacted": redacted, "config": cfg})
}

func (s *Server) handleApplyConfig(w http.ResponseWriter, r *http.Request) {
	body, ok := decodeJSON[struct {
		Node    string `json:"node"`
		Config  string `json:"config"`
		Mode    string `json:"mode"`
		DryRun  bool   `json:"dryRun"`
		Confirm bool   `json:"confirm"`
	}](w, r)
	if !ok {
		return
	}
	if !body.DryRun && !requireConfirm(w, body.Confirm) {
		return
	}
	if body.Mode == "" {
		body.Mode = "AUTO"
	}
	res, err := s.client.ApplyConfiguration(r.Context(), body.Node, []byte(body.Config), body.Mode, body.DryRun)
	if !body.DryRun {
		s.audit(r, "config.apply", body.Node, "mode="+body.Mode, err)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// --- lifecycle ---

func (s *Server) handleReboot(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Mode    string `json:"mode"`
		Confirm bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.Reboot(r.Context(), node, body.Mode)
	s.audit(r, "node.reboot", node, "mode="+body.Mode, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Force   bool `json:"force"`
		Confirm bool `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.Shutdown(r.Context(), node, body.Force)
	s.audit(r, "node.shutdown", node, fmt.Sprintf("force=%v", body.Force), err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpgrade(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Image   string `json:"image"`
		Stage   bool   `json:"stage"`
		Force   bool   `json:"force"`
		Confirm bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	if body.Image == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "image is required")
		return
	}
	ack, err := s.client.Upgrade(r.Context(), node, body.Image, body.Stage, body.Force)
	s.audit(r, "node.upgrade", node, body.Image, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ack": ack})
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Confirm bool `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.Rollback(r.Context(), node)
	s.audit(r, "node.rollback", node, "", err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReset(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Graceful bool   `json:"graceful"`
		Reboot   bool   `json:"reboot"`
		WipeMode string `json:"wipeMode"`
		Confirm  bool   `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	if body.WipeMode == "" {
		body.WipeMode = "SYSTEM_DISK"
	}
	err := s.client.Reset(r.Context(), node, body.Graceful, body.Reboot, body.WipeMode)
	s.audit(r, "node.reset", node, "wipe="+body.WipeMode, err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	node := r.PathValue("node")
	body, ok := decodeJSON[struct {
		Confirm bool `json:"confirm"`
	}](w, r)
	if !ok || !requireConfirm(w, body.Confirm) {
		return
	}
	err := s.client.Bootstrap(r.Context(), node)
	s.audit(r, "cluster.bootstrap", node, "", err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// --- misc ---

func (s *Server) handleKubeconfig(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b, err := s.client.Kubeconfig(r.Context(), node)
	s.audit(r, "kubeconfig.download", node, "", err)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="kubeconfig"`)
	_, _ = w.Write(b)
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if q := r.URL.Query().Get("limit"); q != "" {
		if v, err := strconv.Atoi(q); err == nil && v > 0 && v <= 2000 {
			limit = v
		}
	}
	entries, err := s.store.AuditLog(limit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		path = "/"
	}
	files, err := s.client.ListFiles(r.Context(), node, path)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if files == nil {
		files = []talos.FileInfo{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"node": node, "path": path, "files": files})
}

func (s *Server) handleReadFile(w http.ResponseWriter, r *http.Request) {
	node, err := s.nodeParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "path is required")
		return
	}
	rc, err := s.client.ReadFile(r.Context(), node, path)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.Copy(w, io.LimitReader(rc, 8<<20))
}
