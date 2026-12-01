package remote

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
)

// SSHTunnels belongs to one SSH session. Its Close also closes that session's
// SSH client, which unblocks remote forwarding requests even on stalled peers.
type SSHTunnels struct {
	client    *ssh.Client
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.Mutex
	closed    bool
	listeners []net.Listener
	conns     map[net.Conn]struct{}
	workers   sync.WaitGroup
	closeOnce sync.Once
	slots     chan struct{}
}

// OpenSSHTunnels starts all configured listeners or rolls the complete set
// back. The caller owns client; failures close it as well as the opened ports.
func OpenSSHTunnels(ctx context.Context, client *ssh.Client, rules []connection.Tunnel) (*SSHTunnels, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	if len(rules) > 8 {
		return nil, errors.New("At most 8 tunnels can be configured per SSH session")
	}
	life, cancel := context.WithCancel(context.Background())
	t := &SSHTunnels{client: client, ctx: life, cancel: cancel, conns: map[net.Conn]struct{}{}, slots: make(chan struct{}, 128)}
	setupCtx, setupCancel := context.WithTimeout(ctx, 12*time.Second)
	defer setupCancel()
	stop := context.AfterFunc(setupCtx, func() { _ = client.Close() })
	defer stop()
	for i, rule := range rules {
		bind := rule.BindHost
		if bind == "" || bind == "localhost" {
			bind = "127.0.0.1"
		}
		ip := net.ParseIP(bind)
		if ip == nil || !ip.IsLoopback() || rule.BindPort < 1 || rule.BindPort > 65535 {
			t.Close()
			return nil, errors.New("Tunnels only allow loopback listen addresses, with ports between 1 and 65535")
		}
		if rule.Kind != "local" && rule.Kind != "remote" && rule.Kind != "dynamic" {
			t.Close()
			return nil, errors.New("Unsupported SSH tunnel type")
		}
		if rule.Kind != "dynamic" && (strings.TrimSpace(rule.TargetHost) == "" || rule.TargetPort < 1 || rule.TargetPort > 65535) {
			t.Close()
			return nil, errors.New("Enter the tunnel target host and a valid port")
		}
		address := net.JoinHostPort(bind, strconv.Itoa(rule.BindPort))
		var listener net.Listener
		var err error
		if rule.Kind == "remote" {
			listener, err = client.Listen("tcp", address)
		} else {
			listener, err = (&net.ListenConfig{}).Listen(setupCtx, "tcp", address)
		}
		if err != nil || setupCtx.Err() != nil {
			if listener != nil {
				_ = listener.Close()
			}
			t.Close()
			if setupCtx.Err() != nil {
				return nil, setupCtx.Err()
			}
			return nil, errors.Wrapf(err, "Starting SSH tunnel %d failed", i+1)
		}
		t.mu.Lock()
		t.listeners = append(t.listeners, listener)
		t.workers.Add(1)
		t.mu.Unlock()
		go t.accept(listener, rule)
	}
	go func() { _ = client.Wait(); t.Close() }()
	return t, nil
}

func (t *SSHTunnels) accept(listener net.Listener, rule connection.Tunnel) {
	defer t.workers.Done()
	for {
		incoming, err := listener.Accept()
		if err != nil {
			return
		}
		select {
		case t.slots <- struct{}{}:
		default:
			_ = incoming.Close()
			continue
		}
		if !t.track(incoming) {
			<-t.slots
			return
		}
		t.workers.Add(1)
		go func() {
			defer t.workers.Done()
			defer func() { <-t.slots }()
			defer t.release(incoming)
			t.forward(incoming, rule)
		}()
	}
}

func (t *SSHTunnels) track(conn net.Conn) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		_ = conn.Close()
		return false
	}
	t.conns[conn] = struct{}{}
	return true
}

func (t *SSHTunnels) release(conn net.Conn) {
	_ = conn.Close()
	t.mu.Lock()
	delete(t.conns, conn)
	t.mu.Unlock()
}

func (t *SSHTunnels) forward(incoming net.Conn, rule connection.Tunnel) {
	address := net.JoinHostPort(rule.TargetHost, strconv.Itoa(rule.TargetPort))
	if rule.Kind == "dynamic" {
		_ = incoming.SetDeadline(time.Now().Add(12 * time.Second))
		var err error
		address, err = socks5Connect(incoming)
		if err != nil {
			return
		}
	}
	ctx, cancel := context.WithTimeout(t.ctx, 12*time.Second)
	defer cancel()
	var outgoing net.Conn
	var err error
	if rule.Kind == "remote" {
		outgoing, err = (&net.Dialer{}).DialContext(ctx, "tcp", address)
	} else {
		outgoing, err = t.client.DialContext(ctx, "tcp", address)
		// DialContext cannot withdraw an unanswered SSH channel request. Close
		// the session on timeout so repeated requests cannot leak goroutines.
		if err != nil && ctx.Err() != nil {
			_ = t.client.Close()
		}
	}
	if err != nil {
		if rule.Kind == "dynamic" {
			_ = socks5Reply(incoming, 5)
		}
		return
	}
	if !t.track(outgoing) {
		return
	}
	defer t.release(outgoing)
	if rule.Kind == "dynamic" {
		if err = socks5Reply(incoming, 0); err != nil {
			return
		}
		_ = incoming.SetDeadline(time.Time{})
	}
	bridgeSSHStreams(incoming, outgoing)
}

func bridgeSSHStreams(left, right net.Conn) {
	finished := make(chan struct{})
	go func() {
		_, _ = io.Copy(left, right)
		// A half-close permits request/response protocols to drain their reply.
		if c, ok := left.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		} else {
			_ = left.Close()
		}
		close(finished)
	}()
	_, _ = io.Copy(right, left)
	if c, ok := right.(interface{ CloseWrite() error }); ok {
		_ = c.CloseWrite()
	} else {
		_ = right.Close()
	}
	<-finished
}

func (t *SSHTunnels) Close() {
	if t == nil {
		return
	}
	t.closeOnce.Do(func() {
		t.cancel()
		t.mu.Lock()
		t.closed = true
		listeners := append([]net.Listener(nil), t.listeners...)
		conns := make([]net.Conn, 0, len(t.conns))
		for c := range t.conns {
			conns = append(conns, c)
		}
		t.mu.Unlock()
		_ = t.client.Close()
		for _, l := range listeners {
			_ = l.Close()
		}
		for _, c := range conns {
			_ = c.Close()
		}
		t.workers.Wait()
	})
}

// Only SOCKS5 CONNECT with no authentication is supported, and its listener is
// restricted to loopback. Domain names are passed to SSH for remote resolution.
func socks5Connect(conn net.Conn) (string, error) {
	var greeting [2]byte
	if _, err := io.ReadFull(conn, greeting[:]); err != nil {
		return "", err
	}
	if greeting[0] != 5 || greeting[1] == 0 {
		return "", errors.New("Invalid SOCKS5 handshake")
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(conn, methods); err != nil {
		return "", err
	}
	noAuth := false
	for _, method := range methods {
		if method == 0 {
			noAuth = true
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{5, 255})
		return "", errors.New("SOCKS5 only supports local unauthenticated connections")
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return "", err
	}
	var request [4]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil {
		return "", err
	}
	if request[0] != 5 || request[1] != 1 || request[2] != 0 {
		_ = socks5Reply(conn, 7)
		return "", errors.New("SOCKS5 only supports CONNECT")
	}
	var host string
	switch request[3] {
	case 1, 4:
		size := 4
		if request[3] == 4 {
			size = 16
		}
		address := make([]byte, size)
		if _, err := io.ReadFull(conn, address); err != nil {
			return "", err
		}
		host = net.IP(address).String()
	case 3:
		var size [1]byte
		if _, err := io.ReadFull(conn, size[:]); err != nil {
			return "", err
		}
		if size[0] == 0 {
			return "", errors.New("The SOCKS5 target host is empty")
		}
		address := make([]byte, int(size[0]))
		if _, err := io.ReadFull(conn, address); err != nil {
			return "", err
		}
		host = string(address)
		if strings.ContainsAny(host, "\x00\r\n") {
			return "", errors.New("The SOCKS5 target host is invalid")
		}
	default:
		_ = socks5Reply(conn, 8)
		return "", errors.New("Unsupported SOCKS5 address type")
	}
	var port [2]byte
	if _, err := io.ReadFull(conn, port[:]); err != nil {
		return "", err
	}
	value := int(binary.BigEndian.Uint16(port[:]))
	if value == 0 {
		_ = socks5Reply(conn, 1)
		return "", errors.New("The SOCKS5 target port is invalid")
	}
	return net.JoinHostPort(host, strconv.Itoa(value)), nil
}

func socks5Reply(conn net.Conn, code byte) error {
	_, err := conn.Write([]byte{5, code, 0, 1, 0, 0, 0, 0, 0, 0})
	return err
}
