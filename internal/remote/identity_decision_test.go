package remote

import (
	"path/filepath"
	"strings"
	"testing"

	"ramos/internal/connection"
	"ramos/internal/diagnostic"
	"ramos/internal/terminal"
)

const (
	oldFingerprint = "1111111111111111111111111111111111111111111111111111111111111111"
	newFingerprint = "2222222222222222222222222222222222222222222222222222222222222222"
)

func TestReplaceOverwritesOnlyExplicitly(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identities.json")
	trust, err := NewTrust(file)
	if err != nil {
		t.Fatal(err)
	}
	old := Identity{Address: "host:3389", Fingerprint: oldFingerprint}
	if err = trust.Remember("rdp", old); err != nil {
		t.Fatal(err)
	}
	changed := Identity{Address: "host:3389", Fingerprint: newFingerprint}
	if err = trust.Remember("rdp", changed); err == nil {
		t.Fatal("Remember overwrote a changed identity")
	}
	previous, err := trust.Replace("rdp", changed)
	if err != nil || previous != oldFingerprint {
		t.Fatalf("Replace previous=%q err=%v", previous, err)
	}
	trust, err = NewTrust(file)
	if err != nil {
		t.Fatal(err)
	}
	if !trust.Annotate("rdp", changed).Known {
		t.Fatal("replaced identity not persisted")
	}
	if _, err = trust.Replace("rdp", Identity{Address: "host:3389"}); err == nil {
		t.Fatal("empty fingerprint accepted")
	}
}

func TestConnectIdentityDecision(t *testing.T) {
	cases := []struct {
		decision  string
		blocked   bool
		invalid   bool
		pinned    string
		journalOp string
	}{
		{decision: "", blocked: true, pinned: oldFingerprint},
		{decision: "once", pinned: oldFingerprint, journalOp: "identity-once"},
		{decision: "replace", pinned: newFingerprint, journalOp: "identity-replace"},
		{decision: "bogus", blocked: true, invalid: true, pinned: oldFingerprint},
	}
	for _, c := range cases {
		t.Run(c.decision, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "identities.json")
			trust, err := NewTrust(file)
			if err != nil {
				t.Fatal(err)
			}
			if err = trust.Remember("rdp", Identity{Address: "127.0.0.1:1", Fingerprint: oldFingerprint}); err != nil {
				t.Fatal(err)
			}
			journal := diagnostic.New()
			manager := terminal.NewManager()
			defer manager.CloseAll()
			service := NewService(trust, manager, journal)
			defer service.CloseAll()
			_, err = service.Connect(ConnectRequest{
				RequestID:        "decision-" + c.decision,
				Profile:          connection.Input{Protocol: connection.RDP, Name: "decision", Host: "127.0.0.1", Port: 1, Username: "test"},
				Credentials:      Credentials{Fingerprint: newFingerprint},
				IdentityDecision: c.decision,
				DesktopWidth:     800,
				DesktopHeight:    600,
			})
			if err == nil {
				t.Fatal("closed port unexpectedly connected")
			}
			if c.invalid {
				if !strings.Contains(err.Error(), "Invalid identity change decision") {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if c.blocked {
				if !strings.Contains(err.Error(), "blocked") {
					t.Fatalf("change not blocked: %v", err)
				}
			} else if strings.Contains(err.Error(), "blocked") {
				t.Fatalf("decision ignored: %v", err)
			}
			if !trust.Annotate("rdp", Identity{Address: "127.0.0.1:1", Fingerprint: c.pinned}).Known {
				t.Fatalf("trust state wrong after decision %q", c.decision)
			}
			if c.journalOp != "" {
				found := false
				for _, e := range journal.Snapshot().Events {
					if e.Operation == c.journalOp {
						found = true
					}
				}
				if !found {
					t.Fatalf("journal missing %s", c.journalOp)
				}
			}
		})
	}
}