//go:build windows

package security

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecoverUnreadableDPAPIKey(t *testing.T) {
	dir := t.TempDir()
	blob := filepath.Join(dir, "secrets.key.dpapi")
	if err := os.WriteFile(blob, []byte("not-a-dpapi-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	vault, err := NewVault(dir)
	if err != nil {
		t.Fatalf("vault should recover: %v", err)
	}
	enc, err := vault.Encrypt("secret")
	if err != nil || enc == "" {
		t.Fatalf("new vault cannot encrypt: %v", err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "secrets.key.dpapi.corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("expected one preserved corrupt key, got %v", matches)
	}
}
