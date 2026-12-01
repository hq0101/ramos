package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"golang.org/x/crypto/ssh"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrivateKeyFile(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	plain, _ := ssh.MarshalPrivateKey(key, "fixture")
	locked, _ := ssh.MarshalPrivateKeyWithPassphrase(key, "fixture", []byte("test-only"))
	for _, tc := range []struct {
		name             string
		data             []byte
		valid, encrypted bool
	}{
		{"id_ed25519", pem.EncodeToMemory(plain), true, false},
		{"加密密钥", pem.EncodeToMemory(locked), true, true},
		{"public.pub", []byte("ssh-ed25519 AAAA"), false, false},
		{"bad.pem", []byte("not a key"), false, false},
		{"putty.ppk", []byte("PuTTY-User-Key-File-3: ssh-ed25519"), false, false},
		{"large", []byte(strings.Repeat("x", (1<<20)+1)), false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), tc.name)
			if err := os.WriteFile(file, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			result, err := readPrivateKeyFile(file)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected validity: %v", err)
			}
			if tc.valid && (result.Name != tc.name || result.Content != string(tc.data) || result.Encrypted != tc.encrypted) {
				t.Fatal("incorrect key metadata/content")
			}
		})
	}
	if _, err := readPrivateKeyFile(t.TempDir()); err == nil {
		t.Fatal("accepted directory")
	}
}
