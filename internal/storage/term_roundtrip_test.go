package storage

import (
	"context"
	"path/filepath"
	"testing"

	"ramos/internal/connection"
)

func TestTermOptionsRoundTrip(t *testing.T) {
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	blink := false
	in := connection.Input{Name: "x", Protocol: connection.SSH, Host: "h", Port: 22, Username: "u", Note: "n", Term: &connection.TermOptions{FontSize: 16, CursorBlink: &blink}}
	p, err := s.Save(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := list[0]
	if got.ID != p.ID || got.Note != "n" || got.Term == nil || got.Term.FontSize != 16 || got.Term.CursorBlink == nil || *got.Term.CursorBlink {
		t.Fatalf("round trip lost term: %+v", got)
	}
}
