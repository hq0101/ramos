package remote

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"ramos/internal/connection"
)

// SSHJump is one already resolved hop, ordered from the local computer outward.
// Each hop must have its own previously confirmed host key and credentials.
type SSHJump struct {
	Profile     connection.Input
	Credentials Credentials
}

func ProbeSSHVia(ctx context.Context, p connection.Input, jumps []SSHJump) (Identity, error) {
	var identity Identity
	_, err := connectSSH(ctx, p, Credentials{Jumps: jumps}, &identity)
	return identity, err
}

// A chain owns its initial TCP connection. Closing that wire first unblocks
// pending nested channel opens and handshakes without waiting for remote peers.
type sshChain struct {
	mu      sync.Mutex
	root    net.Conn
	clients []*ssh.Client
	closed  bool
}

func (c *sshChain) dial(ctx context.Context, address string) (net.Conn, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, net.ErrClosed
	}
	var previous *ssh.Client
	if len(c.clients) > 0 {
		previous = c.clients[len(c.clients)-1]
	}
	c.mu.Unlock()
	if previous != nil {
		stop := context.AfterFunc(ctx, c.close)
		defer stop()
		conn, err := previous.DialContext(ctx, "tcp", address)
		if err != nil {
			c.close()
		}
		return conn, err
	}
	conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	if c.closed || ctx.Err() != nil {
		c.mu.Unlock()
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("The SSH connection is closed")
	}
	c.root = conn
	c.mu.Unlock()
	return conn, nil
}

func (c *sshChain) add(client *ssh.Client) bool {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = client.Close()
		return false
	}
	c.clients = append(c.clients, client)
	c.mu.Unlock()
	return true
}

func (c *sshChain) monitor() {
	c.mu.Lock()
	clients := append([]*ssh.Client(nil), c.clients...)
	c.mu.Unlock()
	for _, client := range clients {
		monitorSSH(client, 30*time.Second, 10*time.Second)
	}
}

func (c *sshChain) close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	root, clients := c.root, c.clients
	c.mu.Unlock()
	if root != nil {
		_ = root.Close()
	}
	for _, client := range clients {
		_ = client.Close()
	}
}

type sshChainConn struct {
	net.Conn
	chain *sshChain
}

func (c *sshChainConn) Close() error {
	c.chain.close()
	return c.Conn.Close()
}
