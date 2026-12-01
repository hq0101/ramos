package remote

import (
	"context"
	"crypto/subtle"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"ramos/internal/apperror"
	"ramos/internal/connection"
)

type Credentials struct {
	Password    string `json:"password"`
	PrivateKey  string `json:"privateKey"`
	Passphrase  string `json:"passphrase"`
	Fingerprint string `json:"fingerprint"`
	Interactive bool   `json:"interactive"`
	// Jumps is resolved from saved profiles by the desktop backend, never accepted
	// from frontend JSON or persisted as part of connection settings.
	Jumps []SSHJump `json:"-"`
	// Challenge brokers keyboard-interactive prompts to the UI. Backend-only,
	// attached per request by Service; extend pushes the transport deadline out
	// while the user answers.
	Challenge func(InteractiveChallenge, func(time.Time)) ([]string, error) `json:"-"`
}

type Identity struct {
	Address     string `json:"address"`
	Algorithm   string `json:"algorithm"`
	Fingerprint string `json:"fingerprint"`
	Known       bool   `json:"known"`
	Changed     bool   `json:"changed"`
	Previous    string `json:"previous"`
	Subject     string `json:"subject"`
	NotBefore   string `json:"notBefore"`
	NotAfter    string `json:"notAfter"`
}

func Address(p connection.Input) string {
	if p.Protocol == connection.Serial && p.Serial != nil {
		return p.Serial.Device
	}
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

func connectSSH(ctx context.Context, p connection.Input, c Credentials, probe *Identity) (*ssh.Client, error) {
	if p.Protocol != connection.SSH && p.Protocol != connection.SFTP {
		return nil, errors.New("This connection is not SSH/SFTP")
	}
	if _, err := connection.Normalize(p); err != nil {
		return nil, err
	}
	if len(c.Jumps) > 4 {
		return nil, errors.New("SSH jumps support at most 4 hops")
	}
	if p.JumpProfileID != "" && len(c.Jumps) == 0 {
		return nil, errors.New("This session uses SSH jumps; resolve and verify the jump sessions first")
	}
	chain := &sshChain{}
	keep := false
	defer func() {
		if !keep {
			chain.close()
		}
	}()
	for i, hop := range c.Jumps {
		if hop.Profile.Protocol != connection.SSH {
			return nil, errors.New("A jump must be an SSH session")
		}
		if _, err := connection.Normalize(hop.Profile); err != nil {
			return nil, errors.Wrapf(err, "Jump hop %d has an invalid configuration", i+1)
		}
		if len(hop.Credentials.Jumps) != 0 {
			return nil, errors.New("The jump chain must be expanded by the backend in connection order")
		}
		conn, err := chain.dial(ctx, Address(hop.Profile))
		if err != nil {
			if classified := transportError(err); classified != err {
				return nil, classified
			}
			return nil, errors.Wrapf(err, "Connecting to jump hop %d failed", i+1)
		}
		client, err := handshakeSSH(ctx, hop.Profile, hop.Credentials, nil, conn, chain.close)
		if err != nil {
			var ae *apperror.Error
			if errors.As(err, &ae) {
				return nil, err
			}
			return nil, errors.Wrapf(err, "Authentication to jump hop %d failed", i+1)
		}
		if !chain.add(client) {
			return nil, errors.New("The SSH jump connection was cancelled")
		}
	}
	conn, err := chain.dial(ctx, Address(p))
	if err != nil {
		return nil, transportError(err)
	}
	client, err := handshakeSSH(ctx, p, c, probe, &sshChainConn{Conn: conn, chain: chain}, chain.close)
	if err != nil || probe != nil {
		return nil, err
	}
	keep = true
	chain.monitor()
	monitorSSH(client, 30*time.Second, 10*time.Second)
	go func() { _ = client.Wait(); chain.close() }()
	return client, nil
}

// handshakeSSH pins the peer before any authentication. Channel-backed jump
// connections do not support deadlines, so cancellation closes the owned chain.
func handshakeSSH(ctx context.Context, p connection.Input, c Credentials, probe *Identity, conn net.Conn, abort func()) (*ssh.Client, error) {
	address := Address(p)
	config := &ssh.ClientConfig{User: p.Username, ClientVersion: "SSH-2.0-Ramos", Timeout: 12 * time.Second}
	interactive := probe == nil && c.Challenge != nil
	if probe == nil {
		if c.Fingerprint == "" {
			_ = conn.Close()
			return nil, apperror.New("fingerprint_required", "Confirm the SSH host fingerprint first")
		}
		var challenge ssh.AuthMethod
		if interactive {
			challenge = ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				ch := InteractiveChallenge{Name: name, Instruction: instruction}
				for i, q := range questions {
					ch.Questions = append(ch.Questions, InteractiveQuestion{Text: q, Echo: echos[i]})
				}
				return c.Challenge(ch, func(deadline time.Time) { _ = conn.SetDeadline(deadline) })
			})
		}
		switch {
		case c.Interactive:
			if !interactive {
				_ = conn.Close()
				return nil, errors.New("Keyboard-interactive authentication is not available for this request")
			}
			config.Auth = []ssh.AuthMethod{challenge}
		case c.PrivateKey != "":
			if len(c.PrivateKey) > 1<<20 {
				_ = conn.Close()
				return nil, errors.New("The private key is too large")
			}
			var signer ssh.Signer
			var err error
			if c.Passphrase != "" {
				signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(c.PrivateKey), []byte(c.Passphrase))
			} else {
				signer, err = ssh.ParsePrivateKey([]byte(c.PrivateKey))
			}
			if err != nil {
				_ = conn.Close()
				return nil, apperror.Wrap("key_invalid", err)
			}
			config.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
			if interactive {
				config.Auth = append(config.Auth, challenge)
			}
		default:
			config.Auth = []ssh.AuthMethod{ssh.Password(c.Password)}
			if interactive {
				// Trailing fallback: the SSH auth loop only tries methods the server
				// offers, so PAM/OTP-only and partial-success (key+OTP) servers reach
				// the prompt while plain password servers never see it.
				config.Auth = append(config.Auth, challenge)
			}
		}
	}
	observed := false
	config.HostKeyCallback = func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if probe != nil {
			*probe = Identity{Address: address, Algorithm: key.Type(), Fingerprint: fingerprint}
			observed = true
			return errors.New("identity captured before authentication")
		}
		if subtle.ConstantTimeCompare([]byte(fingerprint), []byte(c.Fingerprint)) != 1 {
			return apperror.New("identity_rejected", "The server host fingerprint does not match the confirmed fingerprint; authentication was blocked")
		}
		return nil
	}
	var handshakeContext context.Context
	var cancel context.CancelFunc
	if interactive {
		// The answer window is bounded inside the broker; the 12s transport
		// deadline still catches pre-auth stalls and is pushed out per prompt.
		handshakeContext, cancel = context.WithCancel(ctx)
	} else {
		handshakeContext, cancel = context.WithTimeout(ctx, 12*time.Second)
	}
	defer cancel()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	stop := context.AfterFunc(handshakeContext, abort)
	clientConn, chans, reqs, err := ssh.NewClientConn(sshWire{conn}, address, config)
	stop()
	if err != nil {
		_ = conn.Close()
		if handshakeContext.Err() != nil {
			return nil, handshakeContext.Err()
		}
		if probe != nil && observed {
			return nil, nil
		}
		var ae *apperror.Error
		if errors.As(err, &ae) {
			return nil, err
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, apperror.Wrap("authentication_failed", err)
		}
		if classified := transportError(err); classified != err {
			return nil, classified
		}
		return nil, errors.Wrap(err, "SSH handshake failed")
	}
	if handshakeContext.Err() != nil {
		_ = clientConn.Close()
		return nil, handshakeContext.Err()
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(clientConn, chans, reqs), nil
}
func ProbeSSH(ctx context.Context, p connection.Input) (Identity, error) {
	return ProbeSSHVia(ctx, p, nil)
}

type SSHProcess struct {
	client  *ssh.Client
	session *ssh.Session
	input   io.WriteCloser
	output  *io.PipeReader
	writer  *io.PipeWriter
	tunnels *SSHTunnels
	once    sync.Once
}

func OpenSSH(ctx context.Context, p connection.Input, c Credentials, cols, rows int) (*SSHProcess, error) {
	if cols < 2 || cols > 500 || rows < 1 || rows > 300 {
		return nil, errors.New("Invalid terminal size")
	}
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	session, err := client.NewSession()
	if err != nil {
		client.Close()
		return nil, err
	}
	r, w := io.Pipe()
	s := &SSHProcess{client: client, session: session, output: r, writer: w}
	session.Stdout = w
	session.Stderr = w
	s.input, err = session.StdinPipe()
	if err == nil {
		err = session.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400})
	}
	if err == nil {
		s.tunnels, err = OpenSSHTunnels(ctx, client, p.Tunnels)
	}
	if err == nil {
		err = session.Shell()
	}
	if err != nil || ctx.Err() != nil {
		s.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return s, nil
}
func (s *SSHProcess) Read(b []byte) (int, error)  { return s.output.Read(b) }
func (s *SSHProcess) Write(b []byte) (int, error) { return s.input.Write(b) }
func (s *SSHProcess) Resize(cols, rows int) error { return s.session.WindowChange(rows, cols) }
func (s *SSHProcess) Wait() (int, error) {
	err := s.session.Wait()
	_ = s.writer.Close()
	if s.tunnels != nil {
		s.tunnels.Close()
	}
	if err == nil {
		return 0, nil
	}
	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return exit.ExitStatus(), nil
	}
	return -1, err
}
func (s *SSHProcess) Close() error {
	s.once.Do(func() {
		_ = s.output.Close()
		_ = s.writer.Close()
		_ = s.client.Close()
		if s.tunnels != nil {
			s.tunnels.Close()
		}
	})
	return nil
}
