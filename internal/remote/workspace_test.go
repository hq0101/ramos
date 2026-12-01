package remote

import (
	"os"
	"path/filepath"
	"testing"
	"ramos/internal/connection"
)

func TestRDPRequestedSize(t *testing.T) {
	p := connection.Input{Protocol: connection.RDP}
	w, h, err := rdpSize(p, []int{1750, 940})
	if err != nil || w != 1750 || h != 940 {
		t.Fatal(w, h, err)
	}
	p.DesktopWidth, p.DesktopHeight = 3840, 2160
	w, h, err = rdpSize(p, []int{1000, 600})
	if err != nil || w != 3840 || h != 2160 {
		t.Fatal(w, h, err)
	}
	p.DesktopWidth = 999999
	if _, _, err = rdpSize(p, nil); err == nil {
		t.Fatal("unbounded dimensions accepted")
	}
}
func TestLocalFileOperationsAndPreservation(t *testing.T) {
	dir := t.TempDir()
	if err := LocalFileOperation("mkdir", dir, "中文 文件夹", ""); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "中文 文件夹", "source.txt")
	if err := os.WriteFile(source, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LocalFileOperation("delete", dir, "中文 文件夹", ""); err == nil {
		t.Fatal("nonempty directory removed")
	}
	if err := LocalFileOperation("rename", filepath.Dir(source), "source.txt", "renamed.txt"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LocalFileOperation("rename", filepath.Dir(source), "source.txt", "renamed.txt"); err == nil {
		t.Fatal("existing destination overwritten")
	}
	got, _ := os.ReadFile(filepath.Join(filepath.Dir(source), "renamed.txt"))
	if string(got) != "original" {
		t.Fatal("original changed")
	}
	for _, name := range []string{"..", "../outside", "", "a/b", "a\\b"} {
		if err := LocalFileOperation("delete", dir, name, ""); err == nil {
			t.Fatalf("invalid name %q accepted", name)
		}
	}
	if err := LocalFileOperation("delete", filepath.Dir(source), "source.txt", ""); err != nil {
		t.Fatal(err)
	}
}
