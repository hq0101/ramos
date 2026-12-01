package storage

import (
	"context"
	"path/filepath"
	"testing"
	"ramos/internal/connection"
)

func TestResolutionPersistsAcrossVersionTwoMigration(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Save(ctx, connection.Input{Name: "RDP", Protocol: connection.RDP, Host: "example.test", Port: 3389, Username: "user"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE connections DROP COLUMN desktop_width; ALTER TABLE connections DROP COLUMN desktop_height; PRAGMA user_version=2;`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, _, err := s.GetWithCredential(ctx, p.ID)
	if err != nil || got.DesktopWidth != 0 || got.DesktopHeight != 0 {
		t.Fatal(got, err)
	}
	got.DesktopWidth, got.DesktopHeight = 3840, 2160
	if _, err = s.Save(ctx, got.Input); err != nil {
		t.Fatal(err)
	}
	all, err := s.List(ctx)
	if err != nil || len(all) != 1 || all[0].DesktopWidth != 3840 || all[0].DesktopHeight != 2160 {
		t.Fatal(all, err)
	}
}
