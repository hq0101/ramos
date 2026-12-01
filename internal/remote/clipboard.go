package remote

import (
	"context"
	"encoding/binary"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/cockroachdb/errors"
	"github.com/hq0101/rdp-go/cliphost"
	"github.com/hq0101/rdp-go/cliprdr"
	"github.com/hq0101/rdp-go/vchan"
)

const clipboardLimit = 256 << 10

type clipboardResult struct {
	text string
	err  error
}
type rdpClipboard struct {
	mu      sync.Mutex
	client  cliprdr.Client
	decoder vchan.Decoder
	send    func(context.Context, []byte) error
	abort   func()
	wait    chan clipboardResult
	want    cliprdr.EventKind
}

func clipboardError(err error) error {
	switch {
	case errors.Is(err, cliprdr.ErrNotReady):
		return errors.New("The remote clipboard is not ready or is disabled by server policy")
	case errors.Is(err, cliprdr.ErrBusy):
		return errors.New("Still waiting for the remote clipboard response; try again shortly")
	case errors.Is(err, cliprdr.ErrNoText):
		return errors.New("The remote clipboard has no text to copy; copy something on the remote side first")
	case errors.Is(err, cliprdr.ErrChanged):
		return errors.New("The remote clipboard has changed; copy again")
	case errors.Is(err, cliprdr.ErrRejected):
		return errors.New("The remote side rejected the clipboard request")
	case errors.Is(err, cliprdr.ErrText):
		return errors.New("The clipboard text format is invalid or exceeds 256 KiB")
	default:
		return err
	}
}
func (c *rdpClipboard) exchange(ctx context.Context, action, text string) (string, error) {
	c.mu.Lock()
	var data []byte
	var err error
	want := cliprdr.TextResult
	if action == "publish" {
		data, err = c.client.PublishText(text)
		want = cliprdr.OfferResult
	} else {
		data, err = c.client.RequestText()
	}
	if err != nil {
		c.mu.Unlock()
		return "", clipboardError(err)
	}
	result := make(chan clipboardResult, 1)
	c.wait = result
	c.want = want
	err = c.send(ctx, data)
	if err != nil {
		c.wait = nil
		c.abort()
		c.mu.Unlock()
		return "", errors.New("Sending the clipboard failed; the connection is closed")
	}
	c.mu.Unlock()
	select {
	case v := <-result:
		return v.text, clipboardError(v.err)
	case <-ctx.Done():
		c.mu.Lock()
		if c.wait == result {
			c.wait = nil
		}
		c.mu.Unlock()
		// Keep the wire request pending; late replies have no request ID.
		return "", errors.New("Timed out waiting for the remote clipboard; try again later, or reconnect if it stays unresponsive")
	}
}
func (c *rdpClipboard) handle(ctx context.Context, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, complete, err := c.decoder.Feed(payload)
	if err != nil || !complete {
		return err
	}
	replies, event, err := c.client.Handle(data)
	if err != nil {
		return err
	}
	for _, reply := range replies {
		if err = c.send(ctx, reply); err != nil {
			return err
		}
	}
	if c.wait != nil && event.Kind == c.want {
		c.wait <- clipboardResult{event.Text, event.Err}
		c.wait = nil
	}
	return nil
}

// Standard RFB CutText uses Latin-1 (RFC 6143); never silently corrupt Unicode.
func encodeVNCCutText(text string) ([]byte, error) {
	if !utf8.ValidString(text) || len(text) > clipboardLimit {
		return nil, errors.New("The clipboard text is invalid or exceeds 256 KiB")
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	body := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 255 || r == 0 {
			return nil, errors.New("The VNC standard clipboard does not support characters such as Chinese; use Send Text instead")
		}
		body = append(body, byte(r))
	}
	return append(binary.BigEndian.AppendUint32([]byte{6, 0, 0, 0}, uint32(len(body))), body...), nil
}
func decodeVNCCutText(data []byte) string {
	out := make([]rune, len(data))
	for i, b := range data {
		out[i] = rune(b)
	}
	return string(out)
}

func (s *Service) Clipboard(ctx context.Context, id, action, text string) (string, error) {
	if action != "read" && action != "publish" {
		return "", errors.New("Unsupported clipboard action")
	}
	if len(text) > clipboardLimit {
		return "", errors.New("The clipboard text must not exceed 256 KiB")
	}
	d, err := s.desktop(id)
	if err != nil {
		return "", err
	}
	select {
	case <-d.done:
		return "", errors.New("The remote desktop is disconnected")
	default:
	}
	if d.clipboard == nil {
		return "", errors.New("This server does not provide a clipboard channel")
	}
	return d.clipboard(ctx, action, text)
}

// SetAutoClipboard installs the policy gate for local-to-remote clipboard sync.
func (s *Service) SetAutoClipboard(enabled func() bool) { s.autoClipboard = enabled }

// watchLocalClipboard mirrors local clipboard text into the remote session while
// the policy allows it. cliphost is Windows-only; elsewhere Open fails and the
// session keeps manual clipboard exchange.
func (s *Service) watchLocalClipboard(ctx context.Context, d *Desktop, exchange func(context.Context, string, string) (string, error)) {
	host, err := cliphost.Open(ctx, cliphost.Options{})
	if err != nil {
		return
	}
	defer host.Close()
	var last string
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.done:
			return
		case <-host.Done():
			return
		case <-host.Changes():
		}
		if s.autoClipboard == nil || !s.autoClipboard() {
			continue
		}
		snap, err := host.Current()
		if err != nil {
			continue
		}
		text := ""
		for _, f := range snap.Formats {
			if f.ID != cliprdr.UnicodeText {
				continue
			}
			b, rerr := host.Read(ctx, snap.Token, f)
			if rerr != nil || len(b)%2 != 0 {
				break
			}
			u := make([]uint16, len(b)/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(b[i*2:])
			}
			text = strings.TrimRight(string(utf16.Decode(u)), "\x00")
			break
		}
		if text == "" || text == last {
			continue
		}
		last = text
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, _ = exchange(cctx, "publish", text)
		cancel()
	}
}
