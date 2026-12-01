package remote

import (
	"io"
	"context"
	"crypto/rand"
	"encoding/hex"
	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"net"
	"strings"
	"sync"
	"time"

	"ramos/internal/apperror"
	"ramos/internal/connection"
	"ramos/internal/diagnostic"
	"ramos/internal/terminal"
)

// transportError attaches a stable code when a dial or handshake failure has an
// unambiguous category. Context errors keep their identity for errors.Is checks;
// anything else passes through unchanged.
func transportError(err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var n net.Error
	if errors.As(err, &n) && n.Timeout() {
		return apperror.Wrap("connection_timeout", err)
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "connection refused") || strings.Contains(text, "actively refused") {
		return apperror.Wrap("connection_refused", err)
	}
	// Peer accepted TCP then closed without answering: powered-off guest behind
	// NAT, dead service, or access denial — distinct from dial timeout/refusal.
	if errors.Is(err, io.EOF) || strings.HasSuffix(text, "eof") {
		return apperror.Wrap("connection_eof", err)
	}
	return err
}

type ConnectRequest struct {
	UseSavedCredential bool             `json:"useSavedCredential"`
	RequestID          string           `json:"requestID"`
	Profile            connection.Input `json:"profile"`
	Credentials        Credentials      `json:"credentials"`
	Remember           bool             `json:"remember"`
	IdentityDecision   string           `json:"identityDecision"`
	Cols               int              `json:"cols"`
	Rows               int              `json:"rows"`
	DesktopWidth       int              `json:"desktopWidth"`
	DesktopHeight      int              `json:"desktopHeight"`
}
type SessionInfo struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Protocol  connection.Protocol `json:"protocol"`
	Address   string              `json:"address"`
	ProfileID string              `json:"profileID"`
}
type Service struct {
	autoClipboard func() bool
	vncOptions    func() VNCOptions
	mu          sync.Mutex
	pending     map[string]context.CancelFunc
	challenges  map[string]*interactiveBroker
	operations  sync.WaitGroup
	terminalIDs map[string]bool
	journal     *diagnostic.Journal
	files       map[string]*Files
	sshClients  map[string]*ssh.Client
	desktops    map[string]*Desktop
	zmodems     map[string]*zmodemProcess
	closed      bool
	trust       *Trust
	terminals   *terminal.Manager
}

func NewService(t *Trust, m *terminal.Manager, journal ...*diagnostic.Journal) *Service {
	s := &Service{pending: map[string]context.CancelFunc{}, challenges: map[string]*interactiveBroker{}, terminalIDs: map[string]bool{}, files: map[string]*Files{}, sshClients: map[string]*ssh.Client{}, desktops: map[string]*Desktop{}, zmodems: map[string]*zmodemProcess{}, trust: t, terminals: m}
	if len(journal) > 0 {
		s.journal = journal[0]
	}
	return s
}
func (s *Service) operation(id string) (context.Context, func(), error) {
	return s.operationFor(id, 20*time.Second)
}
func (s *Service) operationFor(id string, timeout time.Duration) (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, nil, errors.New("The app is quitting")
	}
	if id == "" || len(id) > 80 {
		return nil, nil, errors.New("Invalid request ID")
	}
	if _, ok := s.pending[id]; ok {
		return nil, nil, errors.New("The connection request is still in progress")
	}
	if len(s.pending) >= 16 {
		return nil, nil, errors.New("Too many concurrent connection requests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	s.pending[id] = cancel
	s.operations.Add(1)
	return ctx, func() { cancel(); s.mu.Lock(); delete(s.pending, id); s.mu.Unlock(); s.operations.Done() }, nil
}

// sshOperationTimeout is a backstop for keyboard-interactive auth: the user may
// need up to challengeTimeout per round to fetch an OTP. Transport stalls still
// fail fast on the 12s handshake deadline; Cancel aborts immediately.
func sshOperationTimeout(protocol connection.Protocol) time.Duration {
	if protocol == connection.SSH || protocol == connection.SFTP {
		return 300 * time.Second
	}
	return 20 * time.Second
}
func (s *Service) challengeFunc(ctx context.Context, id string) func(InteractiveChallenge, func(time.Time)) ([]string, error) {
	broker := &interactiveBroker{}
	s.mu.Lock()
	s.challenges[id] = broker
	s.mu.Unlock()
	return func(ch InteractiveChallenge, extend func(time.Time)) ([]string, error) {
		return broker.ask(ctx, extend, ch)
	}
}
func (s *Service) detachChallenges(id string) {
	s.mu.Lock()
	delete(s.challenges, id)
	s.mu.Unlock()
}

// PendingChallenge exposes the parked keyboard-interactive prompt for polling.
func (s *Service) PendingChallenge(id string) *InteractiveChallenge {
	s.mu.Lock()
	b := s.challenges[id]
	s.mu.Unlock()
	if b == nil {
		return nil
	}
	return b.current()
}
func (s *Service) RespondChallenge(id string, answers []string) error {
	s.mu.Lock()
	b := s.challenges[id]
	s.mu.Unlock()
	if b == nil {
		return errors.New("No verification prompt is pending for this connection")
	}
	return b.respond(answers)
}
func (s *Service) Cancel(id string) {
	s.mu.Lock()
	cancel := s.pending[id]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		s.journal.Record("cancel", "App", id, context.Canceled, 0)
	}
}
func (s *Service) Probe(id string, p connection.Input) (identity Identity, err error) {
	return s.ProbeVia(id, p, nil)
}
func (s *Service) ProbeVia(id string, p connection.Input, jumps []SSHJump) (identity Identity, err error) {
	return s.ProbeResolved(id, p, func(context.Context) ([]SSHJump, error) { return jumps, nil })
}
func (s *Service) ProbeResolved(id string, p connection.Input, resolve func(context.Context) ([]SSHJump, error)) (identity Identity, err error) {
	start := time.Now()
	defer func() { s.journal.Record("probe", string(p.Protocol), id, err, time.Since(start)) }()
	p, err = connection.Normalize(p)
	if err != nil {
		return Identity{}, err
	}
	ctx, done, err := s.operationFor(id, sshOperationTimeout(p.Protocol))
	if err != nil {
		return Identity{}, err
	}
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		done()
	}()
	var i Identity
	var jumps []SSHJump
	if resolve != nil {
		jumps, err = resolve(ctx)
		if err != nil {
			return i, err
		}
	}
	if err = ctx.Err(); err != nil {
		return i, err
	}
	if p.Protocol == connection.SSH || p.Protocol == connection.SFTP {
		// Jump hops authenticate for real during a probe; the target itself is
		// pinned before auth, so only hops can park a challenge here.
		ask := s.challengeFunc(ctx, id)
		defer s.detachChallenges(id)
		for j := range jumps {
			jumps[j].Credentials.Challenge = ask
		}
	}
	kind := "ssh"
	if p.Protocol == connection.RDP {
		i, err = ProbeRDP(ctx, p)
		kind = "rdp"
	} else if p.Protocol == connection.SSH || p.Protocol == connection.SFTP {
		i, err = ProbeSSHVia(ctx, p, jumps)
	} else {
		return Identity{}, errors.New("This protocol does not use SSH/RDP fingerprint probing")
	}
	if err != nil {
		return i, err
	}
	return s.trust.Annotate(kind, i), nil
}
func (s *Service) Connect(r ConnectRequest) (result SessionInfo, resultErr error) {
	return s.ConnectResolved(r, nil)
}
func (s *Service) ConnectResolved(r ConnectRequest, resolve func(context.Context, *ConnectRequest) error) (result SessionInfo, resultErr error) {
	start := time.Now()
	defer func() {
		ref := r.RequestID
		if result.ID != "" {
			ref = result.ID
		}
		s.journal.Record("connect", string(r.Profile.Protocol), ref, resultErr, time.Since(start))
	}()
	ctx, done, err := s.operationFor(r.RequestID, sshOperationTimeout(r.Profile.Protocol))
	if err != nil {
		return SessionInfo{}, err
	}
	defer func() {
		if resultErr != nil && ctx.Err() != nil {
			resultErr = ctx.Err()
		}
		done()
	}()
	if resolve != nil {
		if err = resolve(ctx, &r); err != nil {
			return SessionInfo{}, err
		}
	}
	if err = ctx.Err(); err != nil {
		return SessionInfo{}, err
	}
	p, err := connection.Normalize(r.Profile)
	if err != nil {
		return SessionInfo{}, err
	}
	if p.Protocol == connection.SSH || p.Protocol == connection.SFTP {
		ask := s.challengeFunc(ctx, r.RequestID)
		defer s.detachChallenges(r.RequestID)
		r.Credentials.Challenge = ask
		for j := range r.Credentials.Jumps {
			r.Credentials.Jumps[j].Credentials.Challenge = ask
		}
	}
	switch r.IdentityDecision {
	case "", "once", "replace":
	default:
		return SessionInfo{}, errors.New("Invalid identity change decision")
	}
	kind := "ssh"
	if p.Protocol == connection.RDP {
		kind = "rdp"
	}
	identity := s.trust.Annotate(kind, Identity{Address: Address(p), Fingerprint: r.Credentials.Fingerprint})
	if identity.Changed && (p.Protocol == connection.SSH || p.Protocol == connection.SFTP || p.Protocol == connection.RDP) {
		// The live handshake still pins Credentials.Fingerprint, so a server that
		// changed again after the user reviewed the probe fails closed.
		switch r.IdentityDecision {
		case "once":
			s.journal.Record("identity-once", string(p.Protocol), r.RequestID, nil, 0)
			r.Remember = false
		case "replace":
			if _, err := s.trust.Replace(kind, identity); err != nil {
				return SessionInfo{}, err
			}
			s.journal.Record("identity-replace", string(p.Protocol), r.RequestID, nil, 0)
			r.Remember = false
		default:
			return SessionInfo{}, apperror.New("identity_rejected", "The host identity has changed; the connection was blocked. Verify the server identity independently first")
		}
	}
	var info SessionInfo
	switch p.Protocol {
	case connection.RDP, connection.VNC:
		var desktop *Desktop
		if p.Protocol == connection.RDP {
			desktop, err = OpenRDP(ctx, p, r.Credentials, r.DesktopWidth, r.DesktopHeight)
		} else {
			vo := DefaultVNCOptions()
			if s.vncOptions != nil {
				vo = s.vncOptions()
			}
			desktop, err = OpenVNC(ctx, p, r.Credentials, vo)
		}
		if err != nil {
			return info, err
		}
		if p.Protocol == connection.RDP && r.Remember {
			if err = s.trust.Remember(kind, identity); err != nil {
				desktop.Close()
				return info, err
			}
		}
		var bytes [16]byte
		if _, err = rand.Read(bytes[:]); err != nil {
			desktop.Close()
			return info, err
		}
		info.ID = hex.EncodeToString(bytes[:])
		s.mu.Lock()
		if s.closed || ctx.Err() != nil || len(s.desktops) >= 8 {
			s.mu.Unlock()
			desktop.Close()
			return SessionInfo{}, errors.New("The desktop session was cancelled, is full, or the app is quitting")
		}
		s.desktops[info.ID] = desktop
		s.mu.Unlock()
		go func(id string) {
			<-desktop.done
			desktop.mu.Lock()
			failure := desktop.failure
			desktop.mu.Unlock()
			var err error
			if failure != "" {
				err = errors.New(failure)
			}
			s.journal.Record("ended", string(p.Protocol), id, err, 0)
		}(info.ID)
	case connection.Telnet, connection.Serial:
		var process terminal.Process
		var err error
		if p.Protocol == connection.Serial {
			process, err = OpenSerial(ctx, p)
		} else {
			process, err = OpenTelnet(ctx, p, r.Cols, r.Rows)
		}
		if err != nil {
			return info, err
		}
		terminalInfo, err := s.terminals.AttachProtocol(p.Name, Address(p), process, string(p.Protocol))
		if err != nil {
			return info, err
		}
		info.ID = terminalInfo.ID
		s.mu.Lock()
		if s.closed || ctx.Err() != nil {
			s.mu.Unlock()
			_ = s.terminals.Close(info.ID)
			return SessionInfo{}, errors.New("The session was cancelled or the app is quitting")
		}
		s.terminalIDs[info.ID] = true
		s.mu.Unlock()
	case connection.SSH:
		process, err := OpenSSH(ctx, p, r.Credentials, r.Cols, r.Rows)
		if err != nil {
			return info, err
		}
		if r.Remember {
			if err = s.trust.Remember("ssh", identity); err != nil {
				process.Close()
				return info, err
			}
		}
		zprocess := wrapZmodem(process)
		terminalInfo, err := s.terminals.AttachProtocol(p.Name, Address(p), zprocess, string(p.Protocol))
		if err != nil {
			return info, err
		}
		info.ID = terminalInfo.ID
		s.mu.Lock()
		if s.closed || ctx.Err() != nil {
			s.mu.Unlock()
			_ = s.terminals.Close(info.ID)
			return SessionInfo{}, errors.New("The app is quitting")
		}
		s.zmodems[info.ID] = zprocess
		s.sshClients[info.ID] = process.client
		s.terminalIDs[info.ID] = true
		s.mu.Unlock()
	case connection.SFTP, connection.FTP, connection.FTPS:
		var files *Files
		var err error
		if p.Protocol == connection.SFTP {
			files, err = OpenFiles(ctx, p, r.Credentials)
		} else {
			files, err = OpenFTP(ctx, p, r.Credentials)
		}
		if err != nil {
			return info, err
		}
		if p.Protocol == connection.SFTP && r.Remember {
			if err = s.trust.Remember("ssh", identity); err != nil {
				files.Close()
				return info, err
			}
		}
		var bytes [16]byte
		if _, err = rand.Read(bytes[:]); err != nil {
			files.Close()
			return info, err
		}
		info.ID = hex.EncodeToString(bytes[:])
		s.mu.Lock()
		if s.closed || ctx.Err() != nil || len(s.files) >= 16 {
			s.mu.Unlock()
			files.Close()
			return SessionInfo{}, errors.New("The session was cancelled, is full, or the app is quitting")
		}
		s.files[info.ID] = files
		s.mu.Unlock()
		s.observeFiles(info.ID, files)
	default:
		return info, errors.New("The connection adapter for this protocol is not available yet")
	}
	if ctx.Err() != nil {
		s.Close(info.ID)
		return SessionInfo{}, ctx.Err()
	}
	info.Name = p.Name
	info.Protocol = p.Protocol
	info.Address = Address(p)
	info.ProfileID = p.ID
	return info, nil
}
func (s *Service) file(id string) (*Files, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.files[id]
	if f == nil {
		return nil, errors.New("The file session does not exist or is closed")
	}
	return f, nil
}
func (s *Service) ListFiles(id, dir string) (Directory, error) {
	f, err := s.file(id)
	if err != nil {
		return Directory{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return f.Directory(ctx, dir)
}
func (s *Service) StartTransfer(id, direction, local, remotePath string) (Transfer, error) {
	f, err := s.file(id)
	if err != nil {
		return Transfer{}, err
	}
	return f.StartTransfer(direction, local, remotePath)
}
func (s *Service) Transfers(id string) ([]Transfer, error) {
	f, err := s.file(id)
	if err != nil {
		return nil, err
	}
	return f.Transfers(), nil
}
func (s *Service) CancelTransfer(id, jobID string) error {
	f, err := s.file(id)
	if err != nil {
		return err
	}
	return f.Cancel(jobID)
}
func (s *Service) Close(id string) error {
	s.Cancel("files-" + id)
	s.mu.Lock()
	delete(s.terminalIDs, id)
	f := s.files[id]
	delete(s.files, id)
	d := s.desktops[id]
	delete(s.desktops, id)
	delete(s.zmodems, id)
	delete(s.sshClients, id)
	s.mu.Unlock()
	s.journal.Record("close", "App", id, nil, 0)
	if d != nil {
		return d.Close()
	}
	if f != nil {
		_ = f.Close()
	}
	return s.terminals.Close(id)
}
func (s *Service) CloseAll() {
	s.mu.Lock()
	s.closed = true
	clear(s.sshClients)
	for _, cancel := range s.pending {
		cancel()
	}
	files := s.files
	s.files = map[string]*Files{}
	desktops := s.desktops
	s.desktops = map[string]*Desktop{}
	zmodems := s.zmodems
	s.zmodems = map[string]*zmodemProcess{}
	terminalIDs := s.terminalIDs
	s.terminalIDs = map[string]bool{}
	s.mu.Unlock()
	for id := range zmodems {
		terminalIDs[id] = true
	}
	var closing sync.WaitGroup
	closeOne := func(fn func() error) { closing.Add(1); go func() { defer closing.Done(); _ = fn() }() }
	for id := range terminalIDs {
		closeOne(func() error { return s.terminals.Close(id) })
	}
	for _, f := range files {
		closeOne(f.Close)
	}
	for _, d := range desktops {
		closeOne(d.Close)
	}
	closing.Wait()
	s.operations.Wait()
}

func (s *Service) Zmodem(id string) (*zmodemProcess, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.zmodems[id]
	if p == nil {
		return nil, errors.New("The SSH session does not exist or is closed")
	}
	return p, nil
}

// SetVNCOptions installs the preference source for Tight/ZRLE tuning.
func (s *Service) SetVNCOptions(f func() VNCOptions) { s.vncOptions = f }
