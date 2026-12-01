package remote

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"github.com/cockroachdb/errors"
	"image"
	"net"
	"strings"
	"time"

	"github.com/hq0101/rdp-go"
	"github.com/hq0101/rdp-go/gcc"
	"github.com/hq0101/rdp-go/graphics"
	"github.com/hq0101/rdp-go/pdu"
	"github.com/hq0101/rdp-go/tpkt"
	"github.com/hq0101/rdp-go/x224"
	"ramos/internal/apperror"
	"ramos/internal/connection"
)

// ProbeRDP stops at the certificate, before TLS finishes or any credentials can
// be sent. The following authenticated connection MUST pin the confirmed hash.
func ProbeRDP(ctx context.Context, p connection.Input) (Identity, error) {
	result := Identity{Address: Address(p), Algorithm: "X.509 SHA-256"}
	conn, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", Address(p))
	if err != nil {
		return result, transportError(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	request, err := (x224.Request{Protocols: x224.ProtocolTLS | x224.ProtocolHybrid}).MarshalBinary()
	if err != nil {
		return result, err
	}
	if err = tpkt.Write(conn, request); err != nil {
		return result, err
	}
	payload, err := tpkt.Read(conn, 0)
	if err != nil {
		return result, err
	}
	confirm, err := x224.ParseConfirm(payload)
	if err != nil {
		return result, err
	}
	if confirm.SelectedProtocol != x224.ProtocolTLS && confirm.SelectedProtocol != x224.ProtocolHybrid {
		return result, errors.New("The server does not offer a supported TLS/NLA security protocol")
	}
	captured := errors.New("certificate captured; handshake intentionally stopped")
	tlsConn := tls.Client(conn, &tls.Config{MinVersion: tls.VersionTLS12, ServerName: p.Host, InsecureSkipVerify: true, // inspection only; callback always rejects
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("The server did not provide a certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			result.Fingerprint = hex.EncodeToString(sum[:])
			result.Subject = cs.PeerCertificates[0].Subject.String()
			result.NotBefore = cs.PeerCertificates[0].NotBefore.Format(time.RFC3339)
			result.NotAfter = cs.PeerCertificates[0].NotAfter.Format(time.RFC3339)
			return captured
		}})
	err = tlsConn.HandshakeContext(ctx)
	if errors.Is(err, captured) && result.Fingerprint != "" {
		return result, nil
	}
	return result, err
}
// shutdownAfterPump waits for the read pump to exit (Shutdown must not race
// ReadEvent), then runs the graceful shutdown under a bounded context so a
// silent server cannot stall quit; the library falls back to an immediate
// close when the context expires.
func shutdownAfterPump(pumpDone <-chan struct{}, shutdown func(context.Context) error) error {
	select {
	case <-pumpDone:
	case <-time.After(500 * time.Millisecond):
	}
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	return shutdown(ctx)
}

func OpenRDP(ctx context.Context, p connection.Input, c Credentials, viewport ...int) (*Desktop, error) {
	if len(c.Fingerprint) != 64 {
		return nil, apperror.New("fingerprint_required", "Confirm the RDP certificate fingerprint first")
	}
	width, height, err := rdpSize(p, viewport)
	if err != nil {
		return nil, err
	}
	session, err := rdp.DialSession(ctx, Address(p), rdp.Credentials{Username: p.Username, Domain: p.Domain, Password: c.Password}, rdp.Options{CertificateSHA256: c.Fingerprint, BulkCompression: true, SurfaceCommands: true, NSCodec: true}, gcc.ClientSettings{Width: uint16(width), Height: uint16(height), ColorDepth: 32, Channels: []gcc.Channel{{Name: "cliprdr", Options: 0x80000000 | gcc.ChannelShowProtocol}}, ClientName: "Ramos"})
	if err != nil {
		if strings.Contains(err.Error(), "fingerprint mismatch") {
			return nil, apperror.Wrap("identity_rejected", err)
		}
		return nil, transportError(err)
	}
	d, err := newDesktop()
	if err != nil {
		session.Close()
		return nil, err
	}
	info := session.Info()
	fb, err := graphics.NewFramebuffer(int(info.Width), int(info.Height))
	if err != nil {
		session.Close()
		return nil, err
	}
	fb.AllowNSCodec = info.NSCodec
	run, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	pumpDone := make(chan struct{})
	// User-initiated teardown: let the read pump exit first (Shutdown must not
	// race ReadEvent), then attempt the graceful MS-RDPBCGR shutdown; bounds
	// keep quit latency sane and any failure falls back to an immediate close.
	d.close = func() error {
		return shutdownAfterPump(pumpDone, session.Shutdown)
	}
	d.snapshot = fb.Snapshot
	// Activation is consumed inside DialSession, so the refresh request must go
	// out here, as rdp-go's own viewers do; reconnects otherwise keep a stale
	// wallpaper layer.
	if session.Info().RefreshRect {
		if err := session.Refresh(run); err != nil {
			session.Close()
			cancel()
			return nil, err
		}
	}
	clipboardID, clipboardAvailable := session.ChannelID("cliprdr")
	clip := &rdpClipboard{send: func(ctx context.Context, data []byte) error { return session.WriteChannel(ctx, clipboardID, data) }, abort: func() { session.Close() }}
	// Server 2016 was observed answering locked range reads with OK + wrong
	// bytes after a client publish; prefer ErrChanged (re-list) over trusting
	// corrupt data. Latent while the clipboard stays text-only.
	clip.client.InvalidateRemoteLocksOnPublish = true
	if clipboardAvailable {
		d.clipboard = clip.exchange
	}
	d.input = func(ctx context.Context, v DesktopInput) error {
		size := session.Info()
		switch v.Kind {
		case "move", "button":
			if v.X < 0 || v.Y < 0 || v.X >= int(size.Width) || v.Y >= int(size.Height) {
				return errors.New("The coordinates are outside the desktop")
			}
			if v.Kind == "move" {
				return session.MovePointer(ctx, uint16(v.X), uint16(v.Y))
			}
			if v.Button < 1 || v.Button > 3 {
				return errors.New("Invalid mouse button")
			}
			return session.SendMouseButton(ctx, rdp.MouseButton(v.Button), v.Down, uint16(v.X), uint16(v.Y))
		case "key":
			if v.Key == 0 || v.Key > 127 {
				return errors.New("Invalid key code")
			}
			return session.SendKey(ctx, uint8(v.Key), v.Down, v.Extended)
		case "wheel":
			if v.Delta == 0 || v.Delta < -255 || v.Delta > 255 {
				return errors.New("Invalid wheel delta")
			}
			return session.Scroll(ctx, int16(v.Delta))
		case "text":
			if len(v.Text) > 4096 {
				return errors.New("The text is too long")
			}
			return session.SendText(ctx, v.Text)
		default:
			return errors.New("Unsupported desktop input")
		}
	}
	go func() {
		var failure error
		defer func() {
			cancel()
			d.finish(failure)
			// Error-path teardown closes immediately; a user cancel leaves the
			// transport open so Desktop.Close can run the graceful shutdown.
			if failure != nil && !errors.Is(failure, context.Canceled) {
				session.Close()
			}
			close(pumpDone)
		}()
		for {
			event, err := session.ReadEvent(run)
			if err != nil {
				failure = err
				return
			}
			if clipboardAvailable && event.Kind == rdp.EventData && event.Channel == clipboardID {
				ctx, stop := context.WithTimeout(run, 5*time.Second)
				err = clip.handle(ctx, event.Payload)
				stop()
				if err != nil {
					failure = err
					return
				}
				continue
			}
			var dirty []image.Rectangle
			// Reconnects only carry incremental updates; static regions such as the
			// wallpaper need an explicit refresh request, as rdp-go's own viewers do.
			if event.Kind == rdp.EventActivated && session.Info().RefreshRect {
				if rerr := session.Refresh(run); rerr != nil {
					failure = rerr
					return
				}
			}
			d.mu.Lock()
			switch {
			case event.Kind == rdp.EventActivated:
				err = fb.Resize(int(event.Info.Width), int(event.Info.Height))
				fb.AllowNSCodec = event.Info.NSCodec
				if err == nil {
					dirty = []image.Rectangle{image.Rect(0, 0, int(event.Info.Width), int(event.Info.Height))}
				}
			case event.Kind == rdp.EventSurfaceCommands:
				var result graphics.SurfaceResult
				result, err = fb.ApplySurfaceCommands(event.Payload)
				dirty = result.Dirty
			case event.Kind == rdp.EventData && event.Channel == session.Info().IOChannel && event.DataType == pdu.Update:
				dirty, err = fb.Apply(event.Payload)
			}
			for _, r := range dirty {
				d.mark(r)
			}
			d.mu.Unlock()
			if err != nil {
				failure = err
				return
			}
		}
	}()
	return d, nil
}

func rdpSize(p connection.Input, viewport []int) (int, int, error) {
	w, h := p.DesktopWidth, p.DesktopHeight
	if w == 0 && h == 0 {
		w, h = 1280, 720 // Non-GUI callers retain a bounded fallback.
		if len(viewport) == 2 && (viewport[0] != 0 || viewport[1] != 0) {
			w, h = viewport[0], viewport[1]
		}
	}
	if !connection.ValidDesktopSize(w, h) {
		return 0, 0, errors.New("The RDP desktop size is out of the supported range")
	}
	return w, h, nil
}
