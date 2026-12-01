package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
	"ramos/internal/connection"
	"ramos/internal/diagnostic"
	"ramos/internal/terminal"
)

func TestServiceCancelsAndDrainsPendingHandshakes(t *testing.T) {
	for _, proto := range []connection.Protocol{connection.SSH, connection.SFTP, connection.VNC, connection.RDP} {
		t.Run(string(proto), func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			accepted := make(chan net.Conn, 1)
			go func() {
				c, e := listener.Accept()
				if e == nil {
					accepted <- c
				}
			}()
			trust, e := NewTrust(filepath.Join(t.TempDir(), "trust.json"))
			if e != nil {
				t.Fatal(e)
			}
			j := diagnostic.New()
			m := terminal.NewManager(j)
			defer m.CloseAll()
			s := NewService(trust, m, j)
			defer s.CloseAll()
			p := connection.Input{Name: "fixture", Protocol: proto, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "fixture"}
			ended := make(chan error, 1)
			go func() {
				_, e := s.Connect(ConnectRequest{RequestID: "pending", Profile: p, Credentials: Credentials{Fingerprint: hex.EncodeToString(make([]byte, 32))}, Cols: 80, Rows: 24})
				ended <- e
			}()
			var c net.Conn
			select {
			case c = <-accepted:
			case <-time.After(2 * time.Second):
				t.Fatal("no connection")
			}
			defer c.Close()
			if proto == connection.SSH {
				s.CloseAll()
			} else {
				s.Cancel("pending")
			}
			select {
			case e := <-ended:
				if !errors.Is(e, context.Canceled) {
					t.Fatal("cancel was not reported as cancellation", e)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("cancel did not finish")
			}
			s.CloseAll()
			if n := s.Counts(); n.Pending != 0 || n.Desktops != 0 || n.FilePanels != 0 {
				t.Fatal(n)
			}
			if retained, active := m.Counts(); retained != 0 || active != 0 {
				t.Fatal(retained, active)
			}
		})
	}
}

func TestTelnetRepeatedConnectAndShutdownReleasesSessions(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var peers sync.WaitGroup
	acceptDone := make(chan struct{})
	go func() {
		defer close(acceptDone)
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			peers.Add(1)
			go func() { defer peers.Done(); defer c.Close(); _, _ = io.Copy(io.Discard, c) }()
		}
	}()
	trust, _ := NewTrust(filepath.Join(t.TempDir(), "trust.json"))
	j := diagnostic.New()
	m := terminal.NewManager(j)
	defer m.CloseAll()
	s := NewService(trust, m, j)
	defer s.CloseAll()
	p := connection.Input{Name: "fixture", Protocol: connection.Telnet, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port}
	for i := range 25 {
		info, e := s.Connect(ConnectRequest{RequestID: strconv.Itoa(i), Profile: p, Cols: 80, Rows: 24})
		if e != nil {
			t.Fatal(e)
		}
		if i < 21 {
			if e = s.Close(info.ID); e != nil {
				t.Fatal(e)
			}
		}
	}
	closed := make(chan struct{})
	go func() { s.CloseAll(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown blocked")
	}
	if retained, active := m.Counts(); retained != 0 || active != 0 {
		t.Fatal("Telnet retained after service shutdown", retained, active)
	}
	listener.Close()
	<-acceptDone
	allPeersDone := make(chan struct{})
	go func() { peers.Wait(); close(allPeersDone) }()
	select {
	case <-allPeersDone:
	case <-time.After(time.Second):
		t.Fatal("peer sockets leaked")
	}
	if _, e := s.Connect(ConnectRequest{RequestID: "after-exit", Profile: p, Cols: 80, Rows: 24}); e == nil {
		t.Fatal("connection after shutdown accepted")
	}
}

// A real SSH wire peer with controllable global replies and subsystem stalls.
func healthPeer(t *testing.T, global func(*ssh.Request), subsystem func(ssh.Channel, <-chan *ssh.Request)) (*ssh.Client, <-chan struct{}) {
	t.Helper()
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		srv, chs, reqs, e := ssh.NewServerConn(conn, config)
		if e != nil {
			return
		}
		defer srv.Close()
		go func() {
			for r := range reqs {
				global(r)
			}
		}()
		var channels sync.WaitGroup
		defer channels.Wait()
		for next := range chs {
			ch, requests, e := next.Accept()
			if e != nil {
				continue
			}
			channels.Add(1)
			go func() { defer channels.Done(); defer ch.Close(); subsystem(ch, requests) }()
		}
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{User: "fixture", HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: time.Second})
	if err != nil {
		listener.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		client.Close()
		listener.Close()
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Error("SSH fixture leaked")
		}
	})
	return client, finished
}

func TestSSHHealthRejectIsAliveButMissingReplyClosesTransport(t *testing.T) {
	for _, reply := range []bool{true, false} {
		t.Run(strconv.FormatBool(reply), func(t *testing.T) {
			seen := make(chan struct{}, 8)
			client, peerDone := healthPeer(t, func(r *ssh.Request) {
				if reply {
					_ = r.Reply(false, nil)
				}
				select {
				case seen <- struct{}{}:
				default:
				}
			}, func(ch ssh.Channel, r <-chan *ssh.Request) { ssh.DiscardRequests(r) })
			finished := monitorSSH(client, 20*time.Millisecond, 80*time.Millisecond)
			if reply {
				for range 3 {
					select {
					case <-seen:
					case <-time.After(time.Second):
						t.Fatal("no health probe")
					}
				}
				select {
				case <-finished:
					t.Fatal("unsupported request closed live transport")
				default:
				}
				client.Close()
			}
			select {
			case <-finished:
			case <-time.After(time.Second):
				t.Fatal("health monitor did not stop")
			}
			select {
			case <-peerDone:
			case <-time.After(time.Second):
				t.Fatal("socket not closed")
			}
		})
	}
}

func TestSFTPStalledNegotiationIsCancelledWithoutClosingHealthySSH(t *testing.T) {
	for _, stage := range []string{"request", "version"} {
		t.Run(stage, func(t *testing.T) {
			channelDone := make(chan struct{})
			client, _ := healthPeer(t, func(r *ssh.Request) { _ = r.Reply(false, nil) }, func(ch ssh.Channel, requests <-chan *ssh.Request) {
				defer close(channelDone)
				for r := range requests {
					if stage == "version" {
						_ = r.Reply(true, nil)
					}
				}
			})
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
			defer cancel()
			if sc, err := openSFTPContext(ctx, client); !errors.Is(err, context.DeadlineExceeded) {
				if sc != nil {
					sc.Close()
				}
				t.Fatal("expected deadline", err)
			}
			select {
			case <-channelDone:
			case <-time.After(time.Second):
				t.Fatal("subsystem leaked")
			}
			if _, _, err := client.SendRequest("ping", true, nil); err != nil {
				t.Fatal("cancel interrupted healthy SSH", err)
			}
		})
	}
}
