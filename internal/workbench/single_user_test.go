package workbench

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestSingleUserWorkspaceRestart(t *testing.T) {
	profile := t.TempDir()
	a, err := loadSingleUserWorkspace(profile)
	if err != nil {
		t.Fatal(err)
	}
	if view := a.viewFor(false); !view.NoLogin || !view.Unlocked || !view.Exists {
		t.Fatalf("not ready without login: %+v", view)
	}
	key := append([]byte(nil), a.key...)
	defer clear(key)
	ctx, ok := a.access()
	if !ok {
		t.Fatal("no workspace access")
	}
	ctx = context.WithValue(ctx, accountEpochKey{}, ctx)
	if err := a.withVault(ctx, true, func(db *vaultData) error {
		return db.save(vaultEntry{Origin: "https://example.com", Username: "fixture", Password: "saved-value"})
	}); err != nil {
		t.Fatal(err)
	}
	a.lock()
	b, err := loadSingleUserWorkspace(profile)
	if err != nil {
		t.Fatal(err)
	}
	defer b.lock()
	if !bytes.Equal(key, b.key) {
		t.Fatal("restart lost encrypted data key")
	}
	ctx, ok = b.access()
	if !ok {
		t.Fatal("restart requires login")
	}
	ctx = context.WithValue(ctx, accountEpochKey{}, ctx)
	if err := b.withVault(ctx, false, func(db *vaultData) error {
		if len(db.Entries) != 1 || db.Entries[0].Password != "saved-value" {
			t.Fatal("vault lost after restart")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.verifyVaultPassword(""); err != nil {
		t.Fatal("Cage password still required", err)
	}
}

func TestSingleUserWorkspacePreservesProtectedProfile(t *testing.T) {
	profile := t.TempDir()
	a, err := loadLocalAccount(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.create("Existing", "fixture-password", ""); err != nil {
		t.Fatal(err)
	}
	a.lock()
	path := filepath.Join(profile, "account.json")
	before, _ := os.ReadFile(path)
	if _, err := loadSingleUserWorkspace(profile); err == nil {
		t.Fatal("replaced a protected profile")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("protected account was overwritten")
	}
}

func TestSingleUserHTTPBoundary(t *testing.T) {
	s := testServer(t)
	a, err := loadSingleUserWorkspace(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.lock()
	s.account = a
	if w := request(s, "GET", "/api/agents", "", "", false); w.Code != 401 {
		t.Fatal("unauthenticated request gained access")
	}
	if w := request(s, "POST", "/api/vault", s.origin, `{"action":"reveal","id":"missing"}`, false); w.Code != 401 {
		t.Fatal("passwordless workspace exposed vault without session", w.Code)
	}
	if w := request(s, "GET", "/api/agents", "", "", true); w.Code != 200 {
		t.Fatalf("session still needs login: %d", w.Code)
	}
	if w := request(s, "POST", "/api/agents", "https://attacker.example", `{"enabled_agents":[]}`, true); w.Code != 403 {
		t.Fatal("origin guard lost")
	}
	for _, path := range []string{"/api/account/create", "/api/account/unlock", "/api/account/lock"} {
		if w := request(s, "POST", path, s.origin, `{}`, true); w.Code != 404 {
			t.Fatal("account action exposed", path, w.Code)
		}
	}
}
