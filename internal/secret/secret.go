// Package secret holds the instance secret: it encrypts the stored
// Modelflare connection and signs session cookies.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Keys are derived from one instance secret.
type Keys struct {
	aead cipher.AEAD
	mac  []byte
}

// Load uses TEAMFLARE_SECRET_KEY when it is set. Otherwise it reads
// <dataDir>/secret.key, creating it on first start. Losing the secret means
// connecting again; everything else lives on Modelflare.
func Load(dataDir, envSecret string) (*Keys, error) {
	raw := strings.TrimSpace(envSecret)
	if raw == "" {
		var err error
		raw, err = loadOrCreate(filepath.Join(dataDir, "secret.key"))
		if err != nil {
			return nil, err
		}
	}
	if len(raw) < 32 {
		return nil, errors.New("TEAMFLARE_SECRET_KEY must be at least 32 characters")
	}
	master := sha256.Sum256([]byte(raw))
	block, err := aes.NewCipher(derive(master[:], "teamflare/seal"))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Keys{aead: aead, mac: derive(master[:], "teamflare/session")}, nil
}

func derive(master []byte, label string) []byte {
	h := hmac.New(sha256.New, master)
	h.Write([]byte(label))
	return h.Sum(nil)
}

func loadOrCreate(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil {
		return strings.TrimSpace(string(b)), nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	value := hex.EncodeToString(buf)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			// Another process created it first.
			b, rerr := os.ReadFile(path)
			return strings.TrimSpace(string(b)), rerr
		}
		return "", err
	}
	defer f.Close()
	if _, err := f.WriteString(value + "\n"); err != nil {
		return "", err
	}
	return value, f.Sync()
}

// Seal encrypts plain; the nonce is prepended.
func (k *Keys) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open decrypts what Seal produced.
func (k *Keys) Open(data []byte) ([]byte, error) {
	n := k.aead.NonceSize()
	if len(data) < n {
		return nil, errors.New("sealed data is too short")
	}
	return k.aead.Open(nil, data[:n], data[n:], nil)
}

// Sign returns payload and its MAC as "<payload>.<mac>", both base64url.
func (k *Keys) Sign(payload []byte) string {
	h := hmac.New(sha256.New, k.mac)
	h.Write(payload)
	return base64.RawURLEncoding.EncodeToString(payload) + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

// Verify returns the payload of a token made by Sign.
func (k *Keys) Verify(token string) ([]byte, bool) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return nil, false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return nil, false
	}
	h := hmac.New(sha256.New, k.mac)
	h.Write(payload)
	if !hmac.Equal(got, h.Sum(nil)) {
		return nil, false
	}
	return payload, true
}
