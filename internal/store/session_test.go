package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestSessionUpgradeFrom110(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pulse.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// v1.10.0 shipped this table even though it used signed cookies.
	_, err = legacy.Exec(`CREATE TABLE sessions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		token_hash TEXT NOT NULL UNIQUE,
		user_id INTEGER NOT NULL,
		created_at INTEGER NOT NULL,
		expires_at INTEGER NOT NULL
	)`)
	legacy.Close()
	if err != nil {
		t.Fatal(err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.CreateUser("existing", "old"); err != nil {
		t.Fatal(err)
	}
	hash := []byte("session")
	if err := db.CreateSession(hash, "existing", "old", nowUnix()+60); err != nil {
		t.Fatal(err)
	}
	if user, ok := db.SessionUser(hash); !ok || user != "existing" {
		t.Fatal("cannot use session after upgrade")
	}
	if err := db.UpdatePassword("existing", "old", "new"); err != nil {
		t.Fatal(err)
	}
	if _, ok := db.SessionUser(hash); ok {
		t.Fatal("previous session still active after password change")
	}
}
