package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAdminAndUserLifecycle(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "panel.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	info, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("database permissions = %o, want 600", info.Mode().Perm())
	}

	if db.AdminExists() {
		t.Fatal("unexpected admin before setup")
	}
	if err := db.CreateAdmin("admin", "a-long-test-password"); err != nil {
		t.Fatal(err)
	}
	if !db.AdminExists() || !db.VerifyAdmin("admin", "a-long-test-password") || db.VerifyAdmin("admin", "wrong-password") {
		t.Fatal("admin setup or password verification failed")
	}

	expires := time.Now().Add(24 * time.Hour)
	id, err := db.CreateUser(User{Username: "test_user", Label: "Test User", SSHEnabled: true, VPNEnabled: true, QuotaGB: 20, ExpiresAt: &expires})
	if err != nil {
		t.Fatal(err)
	}
	users, err := db.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("ListUsers() = %d users, err=%v", len(users), err)
	}
	if users[0].ID != id || !users[0].SSHEnabled || !users[0].VPNEnabled || users[0].QuotaGB != 20 || users[0].ExpiresAt == nil {
		t.Fatalf("stored user fields were not preserved: %+v", users[0])
	}
	if err := db.SetSuspended(id, true); err != nil {
		t.Fatal(err)
	}
	users, err = db.ListUsers()
	if err != nil || !users[0].Suspended {
		t.Fatalf("suspend state not persisted: users=%+v err=%v", users, err)
	}
	if err := db.DeleteUser(id); err != nil {
		t.Fatal(err)
	}
	users, err = db.ListUsers()
	if err != nil || len(users) != 0 {
		t.Fatalf("user deletion failed: users=%+v err=%v", users, err)
	}
}
