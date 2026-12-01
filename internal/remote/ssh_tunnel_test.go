package remote

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"ramos/internal/connection"
)

func sshTunnelFreePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return port
}

func sshTunnelEcho(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); _, _ = io.Copy(c, c) }()
		}
	}()
	return l.Addr().(*net.TCPAddr).Port
}

func sshTunnelConnect(t *testing.T, port int) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func sshTunnelRoundTrip(t *testing.T, c net.Conn) {
	t.Helper()
	payload := []byte("ssh-tunnel-fixture\x00\xff")
	if _, err := c.Write(payload); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatal("tunnel changed bytes")
	}
}

func sshTunnelSOCKS(t *testing.T, c net.Conn, target int) {
	t.Helper()
	if _, err := c.Write([]byte{5, 1, 0}); err != nil {
		t.Fatal(err)
	}
	var method [2]byte
	if _, err := io.ReadFull(c, method[:]); err != nil {
		t.Fatal(err)
	}
	if method != [2]byte{5, 0} {
		t.Fatal(method)
	}
	// Domain form exercises remote-side name resolution as well as CONNECT.
	request := append([]byte{5, 1, 0, 3, 9}, []byte("localhost")...)
	request = binary.BigEndian.AppendUint16(request, uint16(target))
	if _, err := c.Write(request); err != nil {
		t.Fatal(err)
	}
	var reply [10]byte
	if _, err := io.ReadFull(c, reply[:]); err != nil {
		t.Fatal(err)
	}
	if reply[0] != 5 || reply[1] != 0 {
		t.Fatal(reply)
	}
}

func TestSSHTunnelsLocalRemoteAndSOCKS(t *testing.T) {
	for _, kind := range []string{"local", "remote", "dynamic"} {
		t.Run(kind, func(t *testing.T) {
			peer := newSSHNetworkPeer(t, false)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			client, err := connectSSH(ctx, peer.profile(), peer.credentials(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			port := sshTunnelFreePort(t)
			echo := sshTunnelEcho(t)
			rule := connection.Tunnel{Kind: kind, BindHost: "127.0.0.1", BindPort: port, TargetHost: "127.0.0.1", TargetPort: echo}
			group, err := OpenSSHTunnels(ctx, client, []connection.Tunnel{rule})
			if err != nil {
				t.Fatal(err)
			}
			defer group.Close()
			c := sshTunnelConnect(t, port)
			if kind == "dynamic" {
				sshTunnelSOCKS(t, c, echo)
			}
			sshTunnelRoundTrip(t, c)
			group.Close()
			if next, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond); err == nil {
				next.Close()
				t.Fatal("tunnel listener survived close")
			}
			var b [1]byte
			if _, err = c.Read(b[:]); err == nil {
				t.Fatal("active forwarding survived close")
			}
			waitSSHNetworkClosed(t, peer)
		})
	}
}

func TestSSHTunnelsFailedStartRollsBackEarlierListener(t *testing.T) {
	peer := newSSHNetworkPeer(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := connectSSH(ctx, peer.profile(), peer.credentials(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	port := sshTunnelFreePort(t)
	rules := []connection.Tunnel{{Kind: "dynamic", BindHost: "127.0.0.1", BindPort: port}, {Kind: "dynamic", BindHost: "127.0.0.1", BindPort: occupied.Addr().(*net.TCPAddr).Port}}
	if group, err := OpenSSHTunnels(ctx, client, rules); err == nil {
		group.Close()
		t.Fatal("occupied port accepted")
	}
	probe, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal("earlier listener leaked", err)
	}
	_ = probe.Close()
	waitSSHNetworkClosed(t, peer)
}

func TestSSHTunnelsRejectPublicListeners(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "::", "192.0.2.1", "example.test"} {
		t.Run(host, func(t *testing.T) {
			peer := newSSHNetworkPeer(t, false)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			client, err := connectSSH(ctx, peer.profile(), peer.credentials(), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if group, err := OpenSSHTunnels(ctx, client, []connection.Tunnel{{Kind: "dynamic", BindHost: host, BindPort: 1080}}); err == nil {
				group.Close()
				t.Fatal("non-loopback listener accepted")
			}
			waitSSHNetworkClosed(t, peer)
		})
	}
}

func TestSSHProcessOwnsTunnelLifetime(t *testing.T) {
	peer := newSSHNetworkPeer(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	p := peer.profile()
	p.Tunnels = []connection.Tunnel{{ID: "fixture", Name: "fixture", Kind: "dynamic", BindHost: "127.0.0.1", BindPort: sshTunnelFreePort(t)}}
	process, err := OpenSSH(ctx, p, peer.credentials(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	c := sshTunnelConnect(t, p.Tunnels[0].BindPort)
	_ = process.Close()
	var b [1]byte
	if _, err = c.Read(b[:]); err == nil {
		t.Fatal("closing terminal did not close SOCKS client")
	}
	waitSSHNetworkClosed(t, peer)
}

func TestSSHTunnelsSetupContextDoesNotOwnRunningTunnel(t *testing.T) {
	peer := newSSHNetworkPeer(t, false)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := connectSSH(ctx, peer.profile(), peer.credentials(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	port, echo := sshTunnelFreePort(t), sshTunnelEcho(t)
	group, err := OpenSSHTunnels(ctx, client, []connection.Tunnel{{Kind: "local", BindHost: "127.0.0.1", BindPort: port, TargetHost: "127.0.0.1", TargetPort: echo}})
	if err != nil {
		t.Fatal(err)
	}
	defer group.Close()
	cancel()
	c := sshTunnelConnect(t, port)
	sshTunnelRoundTrip(t, c)
}

func TestSOCKSRejectsAuthenticationAndUDP(t *testing.T) {
	for _, kind := range []string{"authentication", "udp"} {
		t.Run(kind, func(t *testing.T) {
			local, server := net.Pipe()
			defer local.Close()
			defer server.Close()
			_ = local.SetDeadline(time.Now().Add(time.Second))
			finished := make(chan error, 1)
			go func() { _, err := socks5Connect(server); finished <- err }()
			if kind == "authentication" {
				_, _ = local.Write([]byte{5, 1, 2})
				var reply [2]byte
				_, err := io.ReadFull(local, reply[:])
				if err != nil || reply != [2]byte{5, 255} {
					t.Fatal(reply, err)
				}
			} else {
				_, _ = local.Write([]byte{5, 1, 0})
				var method [2]byte
				if _, err := io.ReadFull(local, method[:]); err != nil {
					t.Fatal(err)
				}
				_, _ = local.Write([]byte{5, 3, 0, 1})
				var reply [10]byte
				if _, err := io.ReadFull(local, reply[:]); err != nil || reply[1] != 7 {
					t.Fatal(reply, err)
				}
			}
			if err := <-finished; err == nil {
				t.Fatal("unsupported SOCKS operation accepted")
			}
		})
	}
}
