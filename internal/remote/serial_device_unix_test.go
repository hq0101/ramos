//go:build !windows

package remote

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSerialRejectsRegularFileDevice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "regular")
	if err := os.WriteFile(path, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := validateSerialDevice(path); err == nil {
		t.Fatal("regular file accepted as a serial device")
	}
}
