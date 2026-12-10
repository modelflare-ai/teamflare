package secret

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSignVerifyRejectsTampering(t *testing.T) {
	keys, err := Load(t.TempDir(), strings.Repeat("a", 40))
	if err != nil {
		t.Fatal(err)
	}
	token := keys.Sign([]byte(`{"sub":"u1","role":"admin"}`))
	payload, ok := keys.Verify(token)
	if !ok || string(payload) != `{"sub":"u1","role":"admin"}` {
		t.Fatalf("round trip failed: %q %v", payload, ok)
	}
	forged := keys.Sign([]byte(`{"sub":"u1","role":"owner"}`))
	body, _, _ := strings.Cut(forged, ".")
	_, sig, _ := strings.Cut(token, ".")
	if _, ok := keys.Verify(body + "." + sig); ok {
		t.Fatal("a payload with another payload's signature verified")
	}
	other, err := Load(t.TempDir(), strings.Repeat("b", 40))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := other.Verify(token); ok {
		t.Fatal("a token verified under a different secret")
	}
}

func TestSealOpenNeedsTheSameSecret(t *testing.T) {
	dir := t.TempDir()
	keys, err := Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "secret.key"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("secret.key mode is %v", info.Mode().Perm())
	}
	sealed, err := keys.Seal([]byte("admin key"))
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := again.Open(sealed)
	if err != nil || string(plain) != "admin key" {
		t.Fatalf("reloaded secret cannot open: %q %v", plain, err)
	}
	other, err := Load(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Open(sealed); err == nil {
		t.Fatal("sealed data opened under a different secret")
	}
}

func TestShortSecretIsRefused(t *testing.T) {
	if _, err := Load(t.TempDir(), "short"); err == nil {
		t.Fatal("a short TEAMFLARE_SECRET_KEY was accepted")
	}
}
