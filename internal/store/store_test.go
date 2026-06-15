package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nickpearson/talos-ui/internal/talos"
)

const sampleConfig = `context: lab
contexts:
  lab:
    endpoints: ["10.5.0.2"]
    nodes: ["10.5.0.2", "10.5.0.3"]
  prod:
    endpoints: ["10.9.0.2"]
`

func newStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("TALOS_UI_ENCRYPTION_KEY", "")
	s, err := New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestLoadWithoutConfig(t *testing.T) {
	s := newStore(t)
	_, _, err := s.Load()
	if !errors.Is(err, talos.ErrNotConfigured) {
		t.Fatalf("err = %v, want ErrNotConfigured", err)
	}
}

func TestTalosconfigEncryptedAtRest(t *testing.T) {
	t.Setenv("TALOS_UI_ENCRYPTION_KEY", "")
	dir := t.TempDir()
	s, err := New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := s.SetTalosconfig([]byte(sampleConfig)); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, configFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "10.5.0.2") {
		t.Fatal("stored talosconfig is not encrypted")
	}

	cfg, gen, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Context != "lab" || len(cfg.Contexts) != 2 {
		t.Fatalf("unexpected config: ctx=%q contexts=%d", cfg.Context, len(cfg.Contexts))
	}
	if gen < 1 {
		t.Fatalf("generation = %d", gen)
	}

	// reload from disk in a fresh store (same data dir + key file)
	s2, err := New(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	cfg2, _, err := s2.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg2.Contexts["lab"].Endpoints[0] != "10.5.0.2" {
		t.Fatal("decrypted config does not round-trip")
	}
}

func TestSetContextBumpsGeneration(t *testing.T) {
	s := newStore(t)
	if err := s.SetTalosconfig([]byte(sampleConfig)); err != nil {
		t.Fatal(err)
	}
	_, gen1, _ := s.Load()
	if err := s.SetContext("prod"); err != nil {
		t.Fatal(err)
	}
	cfg, gen2, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Context != "prod" {
		t.Fatalf("context = %q, want prod", cfg.Context)
	}
	if gen2 <= gen1 {
		t.Fatalf("generation did not increase: %d -> %d", gen1, gen2)
	}
	if err := s.SetContext("missing"); err == nil {
		t.Fatal("expected error for unknown context")
	}
}

func TestAuditRoundtrip(t *testing.T) {
	s := newStore(t)
	s.Audit(AuditEntry{Action: "node.reboot", Node: "10.5.0.2", Status: "ok"})
	s.Audit(AuditEntry{Action: "node.shutdown", Node: "10.5.0.3", Status: "ok"})
	entries, err := s.AuditLog(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
	if entries[0].Action != "node.shutdown" {
		t.Errorf("newest first: got %q", entries[0].Action)
	}
}
