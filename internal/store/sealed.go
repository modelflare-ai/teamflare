package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/modelflare-ai/teamflare/internal/secret"
)

// Sealed is a JSON value kept encrypted in one file of the data directory.
type Sealed[T any] struct {
	path string
	keys *secret.Keys
	mu   sync.Mutex
}

// NewSealed returns the sealed file dataDir/name.
func NewSealed[T any](dataDir, name string, keys *secret.Keys) *Sealed[T] {
	return &Sealed[T]{path: filepath.Join(dataDir, name), keys: keys}
}

// Load returns the saved value, or the zero value when there is none.
func (s *Sealed[T]) Load() (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *Sealed[T]) load() (T, error) {
	var v T
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	plain, err := s.keys.Open(data)
	if err != nil {
		return v, fmt.Errorf("cannot decrypt %s: the instance secret changed", filepath.Base(s.path))
	}
	err = json.Unmarshal(plain, &v)
	return v, err
}

// Update loads the value, lets fn change it and saves it, holding the lock
// throughout so concurrent updates never lose each other's changes. When fn
// returns an error nothing is saved.
func (s *Sealed[T]) Update(fn func(v *T) error) (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := s.load()
	if err != nil {
		return v, err
	}
	if err := fn(&v); err != nil {
		return v, err
	}
	plain, err := json.Marshal(v)
	if err != nil {
		return v, err
	}
	sealed, err := s.keys.Seal(plain)
	if err != nil {
		return v, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return v, err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, sealed, 0o600); err != nil {
		return v, err
	}
	return v, os.Rename(tmp, s.path)
}

// Delete removes the file.
func (s *Sealed[T]) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
