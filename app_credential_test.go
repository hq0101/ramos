package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
	"ramos/internal/credential"
	"ramos/internal/remote"
)

// A controlled loopback server proves saved credentials reach the protocol layer
// only after host-key verification. No user credentials or remote machines involved.
func TestSavedCredentialConnectStillVerifiesIdentity(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	config := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		attempts.Add(1)
		if c.User() != "fixture" || string(p) != "loopback-fixture" {
			return nil, errors.New("fixture auth failed")
		}
		return nil, nil
	}}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, e := listener.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
				sc, chans, reqs, e := ssh.NewServerConn(conn, config)
				if e != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for next := range chans {
					if next.ChannelType() != "session" {
						_ = next.Reject(ssh.UnknownChannelType, "session only")
						continue
					}
					ch, requests, e := next.Accept()
					if e != nil {
						return
					}
					go func() {
						defer ch.Close()
						for r := range requests {
							switch r.Type {
							case "pty-req", "env", "window-change":
								_ = r.Reply(true, nil)
							case "shell":
								_ = r.Reply(true, nil)
								_, _ = ch.Write([]byte("credential fixture ready\r\n"))
							default:
								_ = r.Reply(false, nil)
							}
						}
					}()
				}
			}()
		}
	}()
	t.Setenv("RAMOS_DATA_DIR", t.TempDir())
	app := NewApp()
	app.startup(context.Background())
	defer app.shutdown(context.Background())
	p := connection.Input{Name: "credential fixture", Protocol: connection.SSH, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "fixture"}
	saved, err := app.SaveConnectionWithCredential(p, credential.Update{Action: "replace", Scope: "session", Secret: credential.Secret{Method: "password", Password: "loopback-fixture"}})
	if err != nil {
		t.Fatal(err)
	}
	request := remote.ConnectRequest{RequestID: "wrong-identity", Profile: saved.Profile.Input, UseSavedCredential: true, Credentials: remote.Credentials{Fingerprint: "SHA256:incorrect"}, Cols: 80, Rows: 24}
	if _, err = app.ConnectRemote(request); err == nil {
		t.Fatal("wrong host key accepted")
	}
	if attempts.Load() != 0 {
		t.Fatal("password sent before verifying host key")
	}
	request.RequestID = "correct-identity"
	request.Credentials.Fingerprint = ssh.FingerprintSHA256(signer.PublicKey())
	session, err := app.ConnectRemote(request)
	if err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 1 {
		t.Fatal("saved credential did not authenticate")
	}
	if err = app.CloseRemote(session.ID); err != nil {
		t.Fatal(err)
	}
	request.Profile.Username = "other"
	request.RequestID = "changed-target"
	if _, err = app.ConnectRemote(request); err == nil {
		t.Fatal("changed target used saved credential")
	}
	if attempts.Load() != 1 {
		t.Fatal("changed target attempted authentication")
	}
}
