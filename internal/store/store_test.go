package store

import (
	"database/sql"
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
	id, err := db.CreateUser(User{Username: "test_user", Label: "Test User", SSHEnabled: true, VPNEnabled: true, VPNProtocols: VPNProtocolsAll, QuotaGB: 20, MaxConnections: 4, ExpiresAt: &expires})
	if err != nil {
		t.Fatal(err)
	}
	users, err := db.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("ListUsers() = %d users, err=%v", len(users), err)
	}
	if users[0].ID != id || !users[0].SSHEnabled || !users[0].VPNEnabled || users[0].VPNProtocols != VPNProtocolsAll || !users[0].VPNRealityTCP || !users[0].VPNRealityGRPC || users[0].QuotaGB != 20 || users[0].MaxConnections != 4 || users[0].ExpiresAt == nil {
		t.Fatalf("stored user fields were not preserved: %+v", users[0])
	}
	if err := db.UpdateVPNProtocols(id, VPNProtocolRealityGRPC); err != nil {
		t.Fatal(err)
	}
	users, err = db.ListUsers()
	if err != nil || users[0].VPNProtocols != VPNProtocolRealityGRPC || users[0].VPNRealityTCP || !users[0].VPNRealityGRPC {
		t.Fatalf("updated VPN protocols not persisted: users=%+v err=%v", users, err)
	}
	if err := db.UpdateVPNProtocols(id, 0); err == nil {
		t.Fatal("empty VPN protocol selection should be rejected")
	}
	if err := db.UpdateMaxConnections(id, 7); err != nil {
		t.Fatal(err)
	}
	users, err = db.ListUsers()
	if err != nil || users[0].MaxConnections != 7 {
		t.Fatalf("updated connection limit not persisted: users=%+v err=%v", users, err)
	}
	if err := db.UpdateMaxConnections(id, 0); err == nil {
		t.Fatal("zero connection limit should be rejected")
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

func TestLegacyDatabaseMigrationAddsDefaultConnectionLimit(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT NOT NULL UNIQUE,
		label TEXT NOT NULL,
		ssh_enabled INTEGER NOT NULL DEFAULT 0,
		vpn_enabled INTEGER NOT NULL DEFAULT 0,
		quota_gb INTEGER NOT NULL DEFAULT 0,
		expires_at INTEGER,
		suspended INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	)`)
	if err == nil {
		_, err = legacy.Exec(`INSERT INTO users(username,label,created_at) VALUES('old_user','Existing user',?)`, time.Now().Unix())
	}
	if err == nil {
		_, err = legacy.Exec(`INSERT INTO users(username,label,vpn_enabled,created_at) VALUES('old_vpn','VPN user',1,?)`, time.Now().Unix())
	}
	closeErr := legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}

	db, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users, err := db.ListUsers()
	if err != nil || len(users) != 2 {
		t.Fatalf("legacy rows were not preserved: users=%+v err=%v", users, err)
	}
	var oldUser, oldVPN User
	for _, user := range users {
		switch user.Username {
		case "old_user":
			oldUser = user
		case "old_vpn":
			oldVPN = user
		}
	}
	if oldUser.ID == 0 || oldUser.MaxConnections != DefaultMaxConnections || oldUser.VPNProtocols != 0 {
		t.Fatalf("legacy non-VPN row received an invalid migration: %+v", oldUser)
	}
	if oldVPN.ID == 0 || !oldVPN.VPNEnabled || oldVPN.VPNProtocols != VPNProtocolRealityTCP || !oldVPN.VPNRealityTCP {
		t.Fatalf("legacy VPN row did not receive TCP/RAW default: %+v", oldVPN)
	}
	if err := db.UpdateMaxConnections(oldUser.ID, 3); err != nil {
		t.Fatalf("migrated row cannot be updated: %v", err)
	}
	if err := db.UpdateVPNProtocols(oldVPN.ID, VPNProtocolRealityGRPC); err != nil {
		t.Fatalf("migrated VPN row cannot change protocol: %v", err)
	}
}
