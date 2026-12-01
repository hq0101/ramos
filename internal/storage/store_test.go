package storage

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"ramos/internal/connection"
)

func TestVersionOneMigrationPreservesProfiles(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "connections.db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Save(ctx, connection.Input{Name: "existing", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`DROP TABLE credentials; ALTER TABLE connections DROP COLUMN desktop_width; ALTER TABLE connections DROP COLUMN desktop_height; PRAGMA user_version=1;`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, record, err := s.GetWithCredential(ctx, p.ID)
	if err != nil || record != nil || got.ID != p.ID || got.Name != "existing" {
		t.Fatal("migration did not preserve existing profile")
	}
	var version int
	if err = s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Fatal("schema version not advanced")
	}
}

func TestCredentialFailureRollsBackProfileUpdate(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "connections.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.Save(ctx, connection.Input{Name: "before", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "after"
	_, err = s.SaveWithCredential(ctx, p.Input, func(connection.Profile, *CredentialRecord) (*CredentialRecord, error) { return nil, sql.ErrTxDone })
	if err == nil {
		t.Fatal("callback error ignored")
	}
	got, _, err := s.GetWithCredential(ctx, p.ID)
	if err != nil || got.Name != "before" {
		t.Fatal("failed credential save changed profile")
	}
}

func TestProfilesPersistAndUpdateWithoutDuplicating(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "connections.db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	input := connection.Input{Name: "开发 ' 服务器", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "user", Group: "开发"}
	created, err := s.Save(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Fatal("missing ID")
	}
	input = created.Input
	input.Name = "更新后"
	input.Port = 2222
	if _, err = s.Save(ctx, input); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	items, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != created.ID || items[0].Name != "更新后" || items[0].Port != 2222 {
		t.Fatalf("incorrect persisted state: %#v", items)
	}
	input.ID = "nonexistent"
	if _, err = s.Save(ctx, input); err == nil {
		t.Fatal("updating missing connection should fail")
	}
	input.ID = ""
	input.Host = "https://bad"
	if _, err = s.Save(ctx, input); err == nil {
		t.Fatal("invalid input persisted")
	}
	items, _ = s.List(ctx)
	if len(items) != 1 {
		t.Fatal("failed saves changed database")
	}
}
