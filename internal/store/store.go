// Package store persists the talosconfig (encrypted at rest), the selected
// context, and the audit log under a data directory.
package store

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	clientconfig "github.com/siderolabs/talos/pkg/machinery/client/config"

	"github.com/nickpearson/talos-ui/internal/talos"
)

const (
	configFile = "talosconfig.enc"
	keyFile    = ".key"
	stateFile  = "state.json"
	auditFile  = "audit.log"
)

// Store holds persistent app state. It implements talos.ConfigSource.
type Store struct {
	dataDir string
	envPath string // optional path from TALOSCONFIG env

	mu     sync.Mutex
	key    []byte
	cfg    *clientconfig.Config
	gen    int64
	state  state
	auditF *os.File
}

type state struct {
	Context string `json:"context,omitempty"`
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	Time   time.Time `json:"time"`
	User   string    `json:"user,omitempty"`
	Action string    `json:"action"`
	Node   string    `json:"node,omitempty"`
	Detail string    `json:"detail,omitempty"`
	Status string    `json:"status"`
}

// New opens (creating if needed) the store at dataDir. envPath optionally
// points at an existing talosconfig file (from the TALOSCONFIG env var).
func New(dataDir, envPath string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, fmt.Errorf("creating data dir: %w", err)
	}
	s := &Store{dataDir: dataDir, envPath: envPath, gen: 1}

	if err := s.loadKey(); err != nil {
		return nil, err
	}
	if b, err := os.ReadFile(filepath.Join(dataDir, stateFile)); err == nil {
		_ = json.Unmarshal(b, &s.state)
	}
	f, err := os.OpenFile(filepath.Join(dataDir, auditFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening audit log: %w", err)
	}
	s.auditF = f
	return s, nil
}

// Close releases file handles.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auditF != nil {
		return s.auditF.Close()
	}
	return nil
}

// loadKey loads the encryption key from TALOS_UI_ENCRYPTION_KEY (hex, 32
// bytes) or generates one at DATA_DIR/.key with mode 0600.
func (s *Store) loadKey() error {
	if env := os.Getenv("TALOS_UI_ENCRYPTION_KEY"); env != "" {
		key, err := hex.DecodeString(env)
		if err != nil || len(key) != 32 {
			return errors.New("TALOS_UI_ENCRYPTION_KEY must be 64 hex characters (32 bytes)")
		}
		s.key = key
		return nil
	}
	path := filepath.Join(s.dataDir, keyFile)
	if b, err := os.ReadFile(path); err == nil {
		key, err := hex.DecodeString(string(b))
		if err != nil || len(key) != 32 {
			return fmt.Errorf("corrupt key file %s", path)
		}
		s.key = key
		return nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(hex.EncodeToString(key)), 0o600); err != nil {
		return fmt.Errorf("writing key file: %w", err)
	}
	s.key = key
	return nil
}

func (s *Store) encrypt(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func (s *Store) decrypt(ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	return gcm.Open(nil, ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():], nil)
}

// Load implements talos.ConfigSource. The returned config has the selected
// context applied. The generation increments whenever config/context change.
func (s *Store) Load() (*clientconfig.Config, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		cfg, err := s.readConfigLocked()
		if err != nil {
			return nil, 0, err
		}
		s.cfg = cfg
	}
	cfg := s.cfg
	if s.state.Context != "" {
		if _, ok := cfg.Contexts[s.state.Context]; ok {
			cfg.Context = s.state.Context
		}
	}
	if cfg.Context == "" || cfg.Contexts[cfg.Context] == nil {
		return nil, 0, errors.New("talosconfig has no usable context")
	}
	return cfg, s.gen, nil
}

func (s *Store) readConfigLocked() (*clientconfig.Config, error) {
	if s.envPath != "" {
		cfg, err := clientconfig.Open(s.envPath)
		if err != nil {
			return nil, fmt.Errorf("reading TALOSCONFIG %s: %w", s.envPath, err)
		}
		return cfg, nil
	}
	enc, err := os.ReadFile(filepath.Join(s.dataDir, configFile))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, talos.ErrNotConfigured
		}
		return nil, err
	}
	plain, err := s.decrypt(enc)
	if err != nil {
		return nil, fmt.Errorf("decrypting stored talosconfig: %w", err)
	}
	return clientconfig.FromBytes(plain)
}

// SetTalosconfig validates, encrypts, and persists an uploaded talosconfig.
func (s *Store) SetTalosconfig(raw []byte) error {
	cfg, err := clientconfig.FromBytes(raw)
	if err != nil {
		return fmt.Errorf("invalid talosconfig: %w", err)
	}
	if len(cfg.Contexts) == 0 {
		return errors.New("talosconfig has no contexts")
	}
	enc, err := s.encrypt(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.WriteFile(filepath.Join(s.dataDir, configFile), enc, 0o600); err != nil {
		return err
	}
	s.envPath = "" // uploaded config supersedes env path
	s.cfg = cfg
	s.state.Context = "" // reset selection to the config's default
	s.gen++
	return s.writeStateLocked()
}

// SetContext switches the active context and persists the choice.
func (s *Store) SetContext(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cfg == nil {
		cfg, err := s.readConfigLocked()
		if err != nil {
			return err
		}
		s.cfg = cfg
	}
	if _, ok := s.cfg.Contexts[name]; !ok {
		return fmt.Errorf("context %q not found in talosconfig", name)
	}
	s.state.Context = name
	s.gen++
	return s.writeStateLocked()
}

func (s *Store) writeStateLocked() error {
	b, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.dataDir, stateFile), b, 0o600)
}

// Audit appends an entry to the audit log.
func (s *Store) Audit(e AuditEntry) {
	e.Time = time.Now().UTC()
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auditF != nil {
		_, _ = s.auditF.Write(append(b, '\n'))
	}
}

// AuditLog returns up to limit most recent audit entries (newest first).
func (s *Store) AuditLog(limit int) ([]AuditEntry, error) {
	b, err := os.ReadFile(filepath.Join(s.dataDir, auditFile))
	if err != nil {
		if os.IsNotExist(err) {
			return []AuditEntry{}, nil
		}
		return nil, err
	}
	var all []AuditEntry
	dec := json.NewDecoder(bytes.NewReader(b))
	for dec.More() {
		var e AuditEntry
		if err := dec.Decode(&e); err != nil {
			break
		}
		all = append(all, e)
	}
	// newest first
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	if all == nil {
		all = []AuditEntry{}
	}
	return all, nil
}
