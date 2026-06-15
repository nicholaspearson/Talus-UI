package api

import (
	"bufio"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/nickpearson/talos-ui/internal/auth"
	"github.com/nickpearson/talos-ui/internal/store"
	"github.com/nickpearson/talos-ui/internal/talos"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestServer(t *testing.T, password string) *httptest.Server {
	t.Helper()
	if password != "" {
		t.Setenv("TALOS_UI_PASSWORD", password)
	} else {
		t.Setenv("TALOS_UI_PASSWORD", "")
	}
	t.Setenv("TALOS_UI_PASSWORD_HASH", "")
	t.Setenv("TALOS_UI_ENCRYPTION_KEY", "")

	st, err := store.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	am, err := auth.NewFromEnv(discardLogger())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(talos.NewMock(), st, am, discardLogger(), nil).Handler())
	t.Cleanup(srv.Close)
	return srv
}

func mustJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
}

func TestNodesOverview(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/nodes")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var body struct {
		Nodes []talos.NodeOverview `json:"nodes"`
	}
	mustJSON(t, resp, &body)
	if len(body.Nodes) != 3 {
		t.Fatalf("got %d nodes, want 3", len(body.Nodes))
	}
	if body.Nodes[0].Hostname != "talos-cp-1" || body.Nodes[0].MachineType != "controlplane" {
		t.Errorf("unexpected first node: %+v", body.Nodes[0])
	}
}

func TestConfirmRequired(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Post(srv.URL+"/api/v1/nodes/10.5.0.2/reboot", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	var e apiError
	mustJSON(t, resp, &e)
	if e.Error.Code != "confirm_required" {
		t.Errorf("code = %q, want confirm_required", e.Error.Code)
	}

	resp, err = http.Post(srv.URL+"/api/v1/nodes/10.5.0.2/reboot", "application/json", strings.NewReader(`{"confirm":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirmed reboot status = %d, want 200", resp.StatusCode)
	}
}

func TestServiceActionValidation(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Post(srv.URL+"/api/v1/nodes/10.5.0.2/services/apid/explode", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}

	resp, err = http.Post(srv.URL+"/api/v1/nodes/10.5.0.2/services/kubelet/restart", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restart status = %d, want 200", resp.StatusCode)
	}
}

func TestUnknownNodeError(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/nodes/10.99.99.99")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
}

func TestNotConfiguredMapsTo412(t *testing.T) {
	t.Setenv("TALOS_UI_PASSWORD", "")
	t.Setenv("TALOS_UI_PASSWORD_HASH", "")
	st, err := store.New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	am, _ := auth.NewFromEnv(discardLogger())
	// real client with an empty store → ErrNotConfigured without any dialing
	srv := httptest.NewServer(New(talos.NewReal(st), st, am, discardLogger(), nil).Handler())
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("status = %d, want 412", resp.StatusCode)
	}
	var e apiError
	mustJSON(t, resp, &e)
	if e.Error.Code != "not_configured" {
		t.Errorf("code = %q, want not_configured", e.Error.Code)
	}
}

func TestAuthGateAndCSRF(t *testing.T) {
	srv := newTestServer(t, "hunter2-but-long")
	client := srv.Client()

	// unauthenticated request is rejected
	resp, err := client.Get(srv.URL + "/api/v1/nodes")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", resp.StatusCode)
	}

	// wrong password
	resp, err = client.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"password":"nope"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", resp.StatusCode)
	}

	// correct login
	resp, err = client.Post(srv.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"password":"hunter2-but-long"}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", resp.StatusCode)
	}
	var login struct {
		CSRF string `json:"csrf"`
	}
	mustJSON(t, resp, &login)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == auth.SessionCookie {
			cookie = c
		}
	}
	if cookie == nil || login.CSRF == "" {
		t.Fatal("login did not return session cookie and csrf token")
	}

	withSession := func(method, url, body string, csrf bool) *http.Response {
		req, _ := http.NewRequest(method, url, strings.NewReader(body))
		req.AddCookie(cookie)
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set(auth.CSRFHeader, login.CSRF)
		}
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}

	// GET with session works
	resp = withSession(http.MethodGet, srv.URL+"/api/v1/nodes", "", false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated GET = %d, want 200", resp.StatusCode)
	}

	// mutation without CSRF token is rejected
	resp = withSession(http.MethodPost, srv.URL+"/api/v1/nodes/10.5.0.2/reboot", `{"confirm":true}`, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("mutation without CSRF = %d, want 403", resp.StatusCode)
	}

	// mutation with CSRF token succeeds
	resp = withSession(http.MethodPost, srv.URL+"/api/v1/nodes/10.5.0.2/reboot", `{"confirm":true}`, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("mutation with CSRF = %d, want 200", resp.StatusCode)
	}
}

func TestUploadTalosconfigRoundtrip(t *testing.T) {
	srv := newTestServer(t, "")
	cfg := `context: lab
contexts:
  lab:
    endpoints: ["10.5.0.2"]
    nodes: ["10.5.0.2", "10.5.0.3"]
    ca: ""
    crt: ""
    key: ""
`
	body, _ := json.Marshal(map[string]string{"config": cfg})
	resp, err := http.Post(srv.URL+"/api/v1/talosconfig", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status = %d, want 200", resp.StatusCode)
	}

	// invalid config is rejected
	body, _ = json.Marshal(map[string]string{"config": "{nonsense"})
	resp, err = http.Post(srv.URL+"/api/v1/talosconfig", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid upload status = %d, want 400", resp.StatusCode)
	}
}

func TestRedactedConfigDefault(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/config?node=10.5.0.2")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Redacted bool   `json:"redacted"`
		Config   string `json:"config"`
	}
	mustJSON(t, resp, &body)
	if !body.Redacted {
		t.Error("config should be redacted by default")
	}
	if !strings.Contains(body.Config, "REDACTED") {
		t.Error("redacted config should contain redaction placeholders")
	}
	if strings.Contains(body.Config, "hslpwg") {
		t.Error("redacted config leaked a secret")
	}
}

func TestEventsStream(t *testing.T) {
	srv := newTestServer(t, "")
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/stream/events?tail=3", nil)
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type = %q, want text/event-stream", ct)
	}
	scanner := bufio.NewScanner(resp.Body)
	found := false
	deadline := time.After(4 * time.Second)
	done := make(chan bool, 1)
	go func() {
		for scanner.Scan() {
			if strings.HasPrefix(scanner.Text(), "event: event") {
				done <- true
				return
			}
		}
		done <- false
	}()
	select {
	case found = <-done:
	case <-deadline:
	}
	if !found {
		t.Fatal("did not receive an event frame from the SSE stream")
	}
}

func TestAuditLogRecordsActions(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Post(srv.URL+"/api/v1/nodes/10.5.0.2/reboot", "application/json", strings.NewReader(`{"confirm":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	resp, err = http.Get(srv.URL + "/api/v1/audit")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Entries []store.AuditEntry `json:"entries"`
	}
	mustJSON(t, resp, &body)
	if len(body.Entries) == 0 {
		t.Fatal("audit log is empty")
	}
	if body.Entries[0].Action != "node.reboot" {
		t.Errorf("latest audit action = %q, want node.reboot", body.Entries[0].Action)
	}
}

func TestEtcdSnapshotDownload(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/etcd/snapshot?node=10.5.0.2")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "etcd-snapshot") {
		t.Errorf("content-disposition = %q", cd)
	}
	b, _ := io.ReadAll(resp.Body)
	if len(b) == 0 {
		t.Error("snapshot body is empty")
	}
}

func TestHealthz(t *testing.T) {
	srv := newTestServer(t, "secret-password")
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d, want 200 (must not require auth)", resp.StatusCode)
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "X-Frame-Options"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing security header %s", h)
		}
	}
	if csp := resp.Header.Get("Content-Security-Policy"); strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Error("CSP must not allow inline scripts")
	}
}

func TestFilesEndpoint(t *testing.T) {
	srv := newTestServer(t, "")
	resp, err := http.Get(srv.URL + "/api/v1/files?node=10.5.0.2&path=/etc")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Files []talos.FileInfo `json:"files"`
	}
	mustJSON(t, resp, &body)
	if len(body.Files) == 0 {
		t.Fatal("expected files in /etc")
	}

	resp, err = http.Get(srv.URL + "/api/v1/files/content?node=10.5.0.2&path=/etc/hostname")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if want := "talos-cp-1\n"; string(b) != want {
		t.Errorf("file content = %q, want %q", b, want)
	}
}
