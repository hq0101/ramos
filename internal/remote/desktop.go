package remote

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"github.com/cockroachdb/errors"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type DesktopInput struct {
	Kind     string `json:"kind"`
	X        int    `json:"x"`
	Y        int    `json:"y"`
	Button   int    `json:"button"`
	Down     bool   `json:"down"`
	Key      uint32 `json:"key"`
	Extended bool   `json:"extended"`
	Delta    int    `json:"delta"`
	Text     string `json:"text"`
}
type DesktopTransport struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}
type Desktop struct {
	mu        sync.Mutex
	pull      sync.Mutex
	inputMu   sync.Mutex
	closeOnce sync.Once
	snapshot  func() *image.RGBA // called only while mu is held
	input     func(context.Context, DesktopInput) error
	clipboard func(context.Context, string, string) (string, error)
	close     func() error
	cancel    context.CancelFunc
	done      chan struct{}
	changed   chan struct{}
	token     string
	seq, sent uint64
	dirty     image.Rectangle
	ended     bool
	failure   string
	cursor    vncCursor
	cursorEnabled bool
}

func newDesktop() (*Desktop, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	return &Desktop{done: make(chan struct{}), changed: make(chan struct{}, 1), token: hex.EncodeToString(secret[:])}, nil
}
func (d *Desktop) mark(rect image.Rectangle) {
	if rect.Empty() {
		return
	}
	d.dirty = d.dirty.Union(rect)
	d.seq++
	select {
	case d.changed <- struct{}{}:
	default:
	}
}
func (d *Desktop) finish(err error) {
	d.mu.Lock()
	d.ended = true
	if err != nil && !errors.Is(err, context.Canceled) {
		d.failure = err.Error()
	}
	d.mu.Unlock()
	close(d.done)
}
func (d *Desktop) Close() error {
	d.closeOnce.Do(func() { d.cancel(); _ = d.close() })
	<-d.done
	return nil
}
func (d *Desktop) Input(v DesktopInput) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	select {
	case <-d.done:
		return errors.New("The remote desktop is disconnected")
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return d.input(ctx, v)
}

// Frames travel as binary through Wails' native asset handler, never JSON/base64.
// One reader coalesces dirty areas at up to 20 pulls/s; stale clients get a full
// snapshot. The renderer acknowledges its sequence only after drawing it.
func (d *Desktop) frame(ctx context.Context, after uint64) ([]byte, error) {
	d.pull.Lock()
	defer d.pull.Unlock()
	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	d.mu.Lock()
	same := d.seq == after
	d.mu.Unlock()
	if same {
		timer.Reset(200 * time.Millisecond)
		select {
		case <-d.changed:
		case <-d.done:
		case <-timer.C:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	d.mu.Lock()
	if d.seq == after {
		ended, failure := d.ended, d.failure
		d.mu.Unlock()
		if ended {
			if failure == "" {
				failure = "The remote desktop is disconnected"
			}
			return nil, errors.New(failure)
		}
		return nil, nil
	}
	if d.snapshot == nil {
		d.mu.Unlock()
		return nil, nil
	}
	full := d.snapshot()
	rect := d.dirty.Intersect(full.Bounds())
	if after != d.sent || after == 0 || rect.Empty() {
		rect = full.Bounds()
	}
	img := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(img, img.Bounds(), full, rect.Min, draw.Src)
	seq := d.seq
	d.sent = seq
	d.dirty = image.Rectangle{}
	d.mu.Unlock()
	var out bytes.Buffer
	out.WriteString("XD01")
	for _, n := range []int{full.Rect.Dx(), full.Rect.Dy(), rect.Min.X, rect.Min.Y} {
		_ = binary.Write(&out, binary.BigEndian, uint32(n))
	}
	_ = binary.Write(&out, binary.BigEndian, seq)
	var cur bytes.Buffer
	if d.cursorEnabled {
		cur.WriteString("XC01")
		vis := byte(0)
		if d.cursor.visible {
			vis = 1
		}
		cur.WriteByte(vis)
		_ = binary.Write(&cur, binary.BigEndian, uint16(d.cursor.hot.X))
		_ = binary.Write(&cur, binary.BigEndian, uint16(d.cursor.hot.Y))
		if d.cursor.visible {
			_ = binary.Write(&cur, binary.BigEndian, uint32(len(d.cursor.png)))
			cur.Write(d.cursor.png)
		}
	}
	_ = binary.Write(&out, binary.BigEndian, uint32(cur.Len()))
	out.Write(cur.Bytes())
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
func (s *Service) desktop(id string) (*Desktop, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.desktops[id]
	if d == nil {
		return nil, errors.New("The remote desktop session does not exist or is closed")
	}
	return d, nil
}
func (s *Service) DesktopTransport(id string) (DesktopTransport, error) {
	d, err := s.desktop(id)
	if err != nil {
		return DesktopTransport{}, err
	}
	return DesktopTransport{URL: "/desktop-frame/" + id, Token: d.token}, nil
}
func (s *Service) DesktopInput(id string, v DesktopInput) error {
	d, err := s.desktop(id)
	if err != nil {
		return err
	}
	return d.Input(v)
}
func (s *Service) ServeFrame(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method != "GET" {
		http.Error(w, "method not allowed", 405)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/desktop-frame/")
	if id == r.URL.Path {
		http.NotFound(w, r)
		return
	}
	d, err := s.desktop(id)
	if err != nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+d.token)) != 1 {
		http.NotFound(w, r)
		return
	}
	after, err := strconv.ParseUint(r.URL.Query().Get("after"), 10, 64)
	if err != nil {
		http.Error(w, "invalid sequence", 400)
		return
	}
	data, err := d.frame(r.Context(), after)
	if err != nil {
		http.Error(w, err.Error(), 410)
		return
	}
	if data == nil {
		w.WriteHeader(204)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(data)
}
