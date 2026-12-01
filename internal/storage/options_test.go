package storage

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"ramos/internal/connection"
)

func TestProtocolOptionsPersistAndMigrateExistingCredential(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "profiles.db")
	s, err := Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.SaveWithCredential(ctx, connection.Input{Name: "before", Protocol: connection.SSH, Host: "example.test", Port: 22, Username: "fixture"}, func(connection.Profile, *CredentialRecord) (*CredentialRecord, error) {
		return &CredentialRecord{Target: "fixture", Method: "password", KeyID: "test-key", Sealed: []byte{1, 2, 3}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE connections DROP COLUMN options_json; PRAGMA user_version=3;`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(ctx, filename)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	saved, record, err := s.GetWithCredential(ctx, old.ID)
	if err != nil || saved.Host != old.Host || record == nil || !bytes.Equal(record.Sealed, []byte{1, 2, 3}) {
		t.Fatalf("migration damaged profile or credential: %v", err)
	}
	profiles := []connection.Input{
		{Name: "serial", Protocol: connection.Serial, Serial: &connection.SerialOptions{Device: "COM7", BaudRate: 9600}},
		{Name: "ssh", Protocol: connection.SSH, Host: "target.example", Port: 22, Username: "fixture", JumpProfileID: old.ID, Tunnels: []connection.Tunnel{{ID: "local", Kind: "local", BindPort: 8080, TargetHost: "localhost", TargetPort: 80}}},
		{Name: "ftps", Protocol: connection.FTPS, Host: "files.example", Port: 990, Username: "fixture", FTPSMode: "implicit"},
	}
	for _, p := range profiles {
		saved, err := s.Save(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := s.GetWithCredential(ctx, saved.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Protocol == connection.Serial && (got.Port != 0 || got.Serial == nil || got.Serial.BaudRate != 9600) {
			t.Fatal("serial lost")
		}
		if got.Protocol == connection.SSH && (got.JumpProfileID != old.ID || len(got.Tunnels) != 1 || got.Tunnels[0].TargetPort != 80) {
			t.Fatal("tunnels lost")
		}
		if got.Protocol == connection.FTPS && got.FTPSMode != "implicit" {
			t.Fatal("TLS mode lost")
		}
	}
	all, err := s.List(ctx)
	if err != nil || len(all) != 4 {
		t.Fatal(all, err)
	}
}
