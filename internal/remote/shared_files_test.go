package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// This server uses only an in-memory filesystem and an ephemeral loopback port.
func TestSharedFilesDoNotCloseSSH(t *testing.T) {
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var delay atomic.Bool
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		server, channels, requests, err := ssh.NewServerConn(conn, config)
		if err != nil {
			conn.Close()
			return
		}
		defer server.Close()
		go func() {
			for r := range requests {
				_ = r.Reply(r.Type == "ping", nil)
			}
		}()
		handlers := sftp.InMemHandler()
		for next := range channels {
			if next.ChannelType() != "session" {
				_ = next.Reject(ssh.UnknownChannelType, "session only")
				continue
			}
			channel, reqs, err := next.Accept()
			if err != nil {
				continue
			}
			go func() {
				defer channel.Close()
				for r := range reqs {
					if r.Type != "subsystem" {
						_ = r.Reply(false, nil)
						continue
					}
					if delay.Load() {
						time.Sleep(100 * time.Millisecond)
					}
					_ = r.Reply(true, nil)
					rs := sftp.NewRequestServer(channel, handlers)
					_ = rs.Serve()
					_ = rs.Close()
					return
				}
			}()
		}
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{User: "fixture", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	service := NewService(nil, nil)
	service.sshClients["test"] = client
	if err = service.OpenSessionFiles("test"); err != nil {
		t.Fatal(err)
	}
	first := service.files["test"]
	if err = service.OpenSessionFiles("test"); err != nil || first != service.files["test"] {
		t.Fatal("did not reuse subsystem", err)
	}
	if err = first.Operation("mkdir", "/", "fixture", ""); err != nil {
		t.Fatal(err)
	}
	if err = first.Operation("rename", "/", "fixture", "renamed"); err != nil {
		t.Fatal(err)
	}
	directory, err := first.Directory(context.Background(), "/")
	if err != nil || len(directory.Entries) != 1 || directory.Entries[0].Name != "renamed" {
		t.Fatal(directory, err)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	if ok, _, err := client.SendRequest("ping", true, nil); err != nil || !ok {
		t.Fatal("closing files interrupted SSH", err)
	}
	if err = service.OpenSessionFiles("test"); err != nil {
		t.Fatal(err)
	}
	second := service.files["test"]
	defer second.Close()
	if second == first || !second.Status().Connected {
		t.Fatal("closed subsystem was not replaced")
	}
	delay.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if sc, err := openSFTPContext(ctx, client); err == nil {
		sc.Close()
		t.Fatal("expected cancelled open")
	}
	if ok, _, err := client.SendRequest("ping", true, nil); err != nil || !ok {
		t.Fatal("cancelled transfer interrupted SSH", err)
	}
}
