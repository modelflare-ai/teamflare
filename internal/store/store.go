// Package store keeps this console's own state encrypted on disk: the
// connection to a Modelflare enterprise, the company integrations and what
// the background jobs remember. Members, keys, budgets and usage live on
// Modelflare.
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/modelflare-ai/teamflare/internal/secret"
)

// Connection is what connecting to Modelflare returned.
type Connection struct {
	ModelflareURL  string    `json:"modelflare_url"`
	InstanceURL    string    `json:"instance_url"`
	EnterpriseID   int       `json:"enterprise_id"`
	EnterpriseName string    `json:"enterprise_name"`
	KeyPrefix      string    `json:"key_prefix"`
	AdminKey       string    `json:"admin_key"`
	Issuer         string    `json:"issuer"`
	ClientID       string    `json:"client_id"`
	ClientSecret   string    `json:"client_secret"`
	ConnectedAt    time.Time `json:"connected_at"`
	// Hosted marks the connection of a console hosted by Modelflare:
	// AdminKey is the hosted key and calls name EnterpriseID. It is never
	// saved; the hosted service builds it.
	Hosted bool `json:"-"`
}

// Store reads and writes <dataDir>/connection.enc.
type Store struct {
	path string
	keys *secret.Keys
	mu   sync.Mutex
}

// New returns a store in dataDir.
func New(dataDir string, keys *secret.Keys) *Store {
	return &Store{path: filepath.Join(dataDir, "connection.enc"), keys: keys}
}

// Load returns the saved connection, or nil when there is none.
func (s *Store) Load() (*Connection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := s.keys.Open(data)
	if err != nil {
		return nil, errors.New("cannot decrypt the saved connection: the instance secret changed")
	}
	var c Connection
	if err := json.Unmarshal(plain, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save replaces the saved connection.
func (s *Store) Save(c *Connection) error {
	plain, err := json.Marshal(c)
	if err != nil {
		return err
	}
	sealed, err := s.keys.Seal(plain)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Delete removes the saved connection.
func (s *Store) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
