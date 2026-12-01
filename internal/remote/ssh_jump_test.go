package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
	"ramos/internal/terminal"
)

type sshNetworkPeer struct {
	listener    net.Listener
	signer      ssh.Signer
	mu          sync.Mutex
	connections map[net.Conn]bool
	workers     sync.WaitGroup
	auth        atomic.Int32
	active      atomic.Int32
	stallDirect bool
}

func newSSHNetworkPeer(t *testing.T, stallDirect bool) *sshNetworkPeer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := &sshNetworkPeer{listener: listener, signer: signer, connections: map[net.Conn]bool{}, stallDirect: stallDirect}
	p.workers.Add(1)
	go func() {
		defer p.workers.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			p.connections[conn] = true
			p.mu.Unlock()
			p.workers.Add(1)
			go p.serve(conn)
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		p.mu.Lock()
		for conn := range p.connections {
			_ = conn.Close()
		}
		p.mu.Unlock()
		finished := make(chan struct{})
		go func() { p.workers.Wait(); close(finished) }()
		select {
		case <-finished:
		case <-time.After(3 * time.Second):
			t.Error("SSH fixture did not close")
		}
	})
	return p
}

func (p *sshNetworkPeer) profile() connection.Input {
	return connection.Input{Name: "SSH fixture", Protocol: connection.SSH, Host: "127.0.0.1", Port: p.listener.Addr().(*net.TCPAddr).Port, Username: "fixture"}
}
func (p *sshNetworkPeer) credentials() Credentials {
	return Credentials{Password: "fixture-only", Fingerprint: ssh.FingerprintSHA256(p.signer.PublicKey())}
}
func (p *sshNetworkPeer) hop() SSHJump {
	return SSHJump{Profile: p.profile(), Credentials: p.credentials()}
}

func (p *sshNetworkPeer) serve(conn net.Conn) {
	defer p.workers.Done()
	p.active.Add(1)
	defer p.active.Add(-1)
	defer func() { _ = conn.Close(); p.mu.Lock(); delete(p.connections, conn); p.mu.Unlock() }()
	config := &ssh.ServerConfig{PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		p.auth.Add(1)
		if meta.User() != "fixture" || string(password) != "fixture-only" {
			return nil, errors.New("fixture authentication rejected")
		}
		return nil, nil
	}}
	config.AddHostKey(p.signer)
	srv, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer srv.Close()
	var forwarding sync.WaitGroup
	forwarding.Add(1)
	go func() { defer forwarding.Done(); serveFixtureForwardRequests(srv, requests) }()
	for next := range channels {
		if p.stallDirect && next.ChannelType() == "direct-tcpip" {
			continue
		}
		forwarding.Add(1)
		go func() { defer forwarding.Done(); serveFixtureChannel(next) }()
	}
	forwarding.Wait()
}

func serveFixtureChannel(next ssh.NewChannel) {
	switch next.ChannelType() {
	case "session":
		ch, requests, err := next.Accept()
		if err != nil {
			return
		}
		defer ch.Close()
		for request := range requests {
			_ = request.Reply(request.Type == "pty-req" || request.Type == "shell" || request.Type == "window-change", nil)
		}
	case "direct-tcpip":
		var request struct {
			Host       string
			Port       uint32
			Origin     string
			OriginPort uint32
		}
		if ssh.Unmarshal(next.ExtraData(), &request) != nil {
			_ = next.Reject(ssh.ConnectionFailed, "invalid fixture request")
			return
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(request.Host, strconv.Itoa(int(request.Port))), time.Second)
		if err != nil {
			_ = next.Reject(ssh.ConnectionFailed, "fixture target unavailable")
			return
		}
		defer conn.Close()
		ch, requests, err := next.Accept()
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		defer ch.Close()
		relayFixtureStreams(conn, ch)
	default:
		_ = next.Reject(ssh.UnknownChannelType, "unsupported fixture channel")
	}
}

func serveFixtureForwardRequests(srv *ssh.ServerConn, requests <-chan *ssh.Request) {
	listeners := map[string]net.Listener{}
	var workers sync.WaitGroup
	defer func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
		workers.Wait()
	}()
	for request := range requests {
		var address struct {
			Host string
			Port uint32
		}
		if request.Type != "tcpip-forward" && request.Type != "cancel-tcpip-forward" {
			_ = request.Reply(false, nil)
			continue
		}
		if ssh.Unmarshal(request.Payload, &address) != nil {
			_ = request.Reply(false, nil)
			continue
		}
		key := net.JoinHostPort(address.Host, strconv.Itoa(int(address.Port)))
		if request.Type == "cancel-tcpip-forward" {
			if l := listeners[key]; l != nil {
				_ = l.Close()
				delete(listeners, key)
			}
			_ = request.Reply(true, nil)
			continue
		}
		listener, err := net.Listen("tcp", key)
		if err != nil {
			_ = request.Reply(false, nil)
			continue
		}
		listeners[key] = listener
		_ = request.Reply(true, nil)
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				incoming, err := listener.Accept()
				if err != nil {
					return
				}
				workers.Add(1)
				go func() {
					defer workers.Done()
					defer incoming.Close()
					origin := incoming.RemoteAddr().(*net.TCPAddr)
					payload := ssh.Marshal(struct {
						Host       string
						Port       uint32
						Origin     string
						OriginPort uint32
					}{address.Host, address.Port, origin.IP.String(), uint32(origin.Port)})
					ch, requests, err := srv.OpenChannel("forwarded-tcpip", payload)
					if err != nil {
						return
					}
					defer ch.Close()
					go ssh.DiscardRequests(requests)
					relayFixtureStreams(incoming, ch)
				}()
			}
		}()
	}
}

func relayFixtureStreams(a, b io.ReadWriteCloser) {
	done := make(chan struct{})
	go func() { _, _ = io.Copy(a, b); _ = a.Close(); _ = b.Close(); close(done) }()
	_, _ = io.Copy(b, a)
	_ = a.Close()
	_ = b.Close()
	<-done
}

func waitSSHNetworkClosed(t *testing.T, peers ...*sshNetworkPeer) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		closed := true
		for _, p := range peers {
			if p.active.Load() != 0 {
				closed = false
			}
		}
		if closed {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("SSH jump chain retained connections")
}

func TestSSHJumpProbeAuthenticationAndClose(t *testing.T) {
	first := newSSHNetworkPeer(t, false)
	second := newSSHNetworkPeer(t, false)
	target := newSSHNetworkPeer(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hops := []SSHJump{first.hop(), second.hop()}
	identity, err := ProbeSSHVia(ctx, target.profile(), hops)
	if err != nil {
		t.Fatal(err)
	}
	if identity.Fingerprint != target.credentials().Fingerprint {
		t.Fatal(identity)
	}
	if target.auth.Load() != 0 || first.auth.Load() != 1 || second.auth.Load() != 1 {
		t.Fatal("probe authentication boundary violated")
	}
	waitSSHNetworkClosed(t, first, second, target)
	c := target.credentials()
	c.Jumps = hops
	client, err := connectSSH(ctx, target.profile(), c, nil)
	if err != nil {
		t.Fatal(err)
	}
	if target.auth.Load() != 1 {
		t.Fatal("target not authenticated")
	}
	_ = client.Close()
	waitSSHNetworkClosed(t, first, second, target)
}

func TestSSHJumpRejectsChangedKeysBeforeAuthentication(t *testing.T) {
	for _, changed := range []string{"jump", "target"} {
		t.Run(changed, func(t *testing.T) {
			jump := newSSHNetworkPeer(t, false)
			target := newSSHNetworkPeer(t, false)
			c := target.credentials()
			c.Jumps = []SSHJump{jump.hop()}
			if changed == "jump" {
				c.Jumps[0].Credentials.Fingerprint = "SHA256:untrusted"
			} else {
				c.Fingerprint = "SHA256:untrusted"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if client, err := connectSSH(ctx, target.profile(), c, nil); err == nil {
				client.Close()
				t.Fatal("changed identity accepted")
			}
			if target.auth.Load() != 0 {
				t.Fatal("target credentials leaked before identity check")
			}
			if changed == "jump" && jump.auth.Load() != 0 {
				t.Fatal("jump credentials leaked before identity check")
			}
			waitSSHNetworkClosed(t, jump, target)
		})
	}
}

func TestSSHJumpCancellationClosesPendingForward(t *testing.T) {
	jump := newSSHNetworkPeer(t, true)
	target := newSSHNetworkPeer(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := ProbeSSHVia(ctx, target.profile(), []SSHJump{jump.hop()})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	waitSSHNetworkClosed(t, jump, target)
}

func TestSSHJumpCancellationClosesNestedHandshake(t *testing.T) {
	jump := newSSHNetworkPeer(t, false)
	stalled, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := stalled.Accept()
		if err == nil {
			accepted <- c
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	target := connection.Input{Name: "stalled", Protocol: connection.SSH, Host: "127.0.0.1", Port: stalled.Addr().(*net.TCPAddr).Port, Username: "fixture"}
	finished := make(chan error, 1)
	go func() { _, err := ProbeSSHVia(ctx, target, []SSHJump{jump.hop()}); finished <- err }()
	var peer net.Conn
	select {
	case peer = <-accepted:
	case <-time.After(2 * time.Second):
		t.Fatal("nested handshake not reached")
	}
	defer peer.Close()
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("nested SSH handshake ignored cancellation")
	}
	waitSSHNetworkClosed(t, jump)
}

func TestSSHJumpConfiguredRouteCannotSilentlyFallBack(t *testing.T) {
	p := connection.Input{Name: "routed", Protocol: connection.SSH, Host: "127.0.0.1", Port: 22, Username: "fixture", JumpProfileID: "jump"}
	if client, err := connectSSH(context.Background(), p, Credentials{Fingerprint: "SHA256:fixture"}, nil); err == nil {
		client.Close()
		t.Fatal("configured jump silently bypassed")
	}
}

func TestSSHJumpCredentialsAreBackendOnly(t *testing.T) {
	c := Credentials{}
	if err := json.Unmarshal([]byte(`{"password":"target","jumps":[{"Credentials":{"password":"injected"}}]}`), &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Jumps) != 0 {
		t.Fatal("frontend injected jump credentials")
	}
	c.Jumps = []SSHJump{{Credentials: Credentials{Password: "private-jump-secret"}}}
	encoded, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	_ = json.Unmarshal(encoded, &object)
	if _, ok := object["Jumps"]; ok {
		t.Fatal("jump credentials exposed")
	}
	if _, ok := object["jumps"]; ok {
		t.Fatal("jump credentials exposed")
	}
}

// The resolver intentionally ignores cancellation until released, like a native
// credential-store call. A late result must not initiate a network connection.
func TestSSHResolvedRequestCancellationPreventsLateAuthentication(t *testing.T) {
	for _, operation := range []string{"connect", "probe"} {
		t.Run(operation, func(t *testing.T) {
			peer := newSSHNetworkPeer(t, false)
			trust, err := NewTrust(filepath.Join(t.TempDir(), "trust.json"))
			if err != nil {
				t.Fatal(err)
			}
			manager := terminal.NewManager()
			defer manager.CloseAll()
			service := NewService(trust, manager)
			defer service.CloseAll()
			started, release := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			go func() {
				var err error
				if operation == "connect" {
					_, err = service.ConnectResolved(ConnectRequest{RequestID: "resolving", Profile: peer.profile(), Cols: 80, Rows: 24}, func(ctx context.Context, r *ConnectRequest) error {
						close(started)
						<-release
						r.Credentials = peer.credentials()
						return nil
					})
				} else {
					_, err = service.ProbeResolved("resolving", peer.profile(), func(context.Context) ([]SSHJump, error) { close(started); <-release; return nil, nil })
				}
				finished <- err
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("resolver not reached")
			}
			if n := service.Counts(); n.Pending != 1 {
				t.Fatal("resolver not included in pending count", n)
			}
			service.Cancel("resolving")
			close(release)
			select {
			case err := <-finished:
				if !errors.Is(err, context.Canceled) {
					t.Fatal("resolver cancellation lost", err)
				}
			case <-time.After(time.Second):
				t.Fatal("cancelled resolver did not finish")
			}
			if n := service.Counts(); n.Pending != 0 {
				t.Fatal("resolver pending entry leaked", n)
			}
			if peer.auth.Load() != 0 || peer.active.Load() != 0 {
				t.Fatal("cancelled resolver connected to SSH peer")
			}
		})
	}
}
