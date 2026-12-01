package remote

import (
	"bufio"
	"context"
	"crypto/des"
	"encoding/binary"
	"github.com/cockroachdb/errors"

	"image"
	"image/color"
	"image/draw"
	"io"
	"math/bits"
	"net"
	"sync"
	"time"
	"ramos/internal/apperror"
	"ramos/internal/connection"
)

type vncWire struct {
	net.Conn
	br      *bufio.Reader
	write   sync.Mutex
	frame   *image.RGBA
	buttons byte
	full    bool
	compression int
	quality     int
	tightZ  [4]io.ReadCloser
	zrleZ   io.ReadCloser
	cursor  vncCursor
	localCursor bool
}

func (v *vncWire) Read(p []byte) (int, error) { return v.br.Read(p) }

// ReadByte lets compress/flate consume exactly the bytes it needs; a bufio
// wrapper would over-read and steal the uncompressed Tight/ZRLE prefixes.
func (v *vncWire) ReadByte() (byte, error) { return v.br.ReadByte() }

func (v *vncWire) send(b []byte) error {
	v.write.Lock()
	defer v.write.Unlock()
	_ = v.SetWriteDeadline(time.Now().Add(5 * time.Second))
	defer v.SetWriteDeadline(time.Time{})
	for len(b) > 0 {
		n, err := v.Conn.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func readBytes(r io.Reader, n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}
func validDesktop(w, h int) bool {
	return w > 0 && h > 0 && w <= 4096 && h <= 4096 && w*h <= 8*1024*1024
}
func (v *vncWire) request(incremental bool) error {
	b := make([]byte, 10)
	b[0] = 3
	if incremental {
		b[1] = 1
	}
	binary.BigEndian.PutUint16(b[6:], uint16(v.frame.Rect.Dx()))
	binary.BigEndian.PutUint16(b[8:], uint16(v.frame.Rect.Dy()))
	return v.send(b)
}
func vncResponse(password string, challenge []byte) ([]byte, error) {
	var key [8]byte
	copy(key[:], []byte(password))
	for i := range key {
		key[i] = bits.Reverse8(key[i])
	}
	cipher, err := des.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	response := make([]byte, 16)
	cipher.Encrypt(response[:8], challenge[:8])
	cipher.Encrypt(response[8:], challenge[8:])
	return response, nil
}
func (v *vncWire) handshake(password string) error {
	banner, err := readBytes(v, 12)
	if err != nil {
		return err
	}
	version := string(banner)
	minor := 0
	switch version {
	case "RFB 003.008\n":
		minor = 8
	case "RFB 003.007\n":
		minor = 7
	case "RFB 003.003\n":
		minor = 3
	default:
		return errors.New("Unsupported RFB protocol version")
	}
	if err = v.send(banner); err != nil {
		return err
	}
	if minor == 3 {
		security, err := readBytes(v, 4)
		if err != nil {
			return err
		}
		if binary.BigEndian.Uint32(security) != 2 {
			return errors.New("The original VNC protocol requires the server to enable VNC password authentication")
		}
	} else {
		count, err := readBytes(v, 1)
		if err != nil {
			return err
		}
		if count[0] == 0 {
			return errors.New("The VNC service refused negotiation")
		}
		options, err := readBytes(v, int(count[0]))
		if err != nil {
			return err
		}
		found := false
		for _, o := range options {
			found = found || o == 2
		}
		if !found {
			return errors.New("The server does not offer VNC password authentication; VeNCrypt/Tight authentication is not supported yet")
		}
		if err = v.send([]byte{2}); err != nil {
			return err
		}
	}
	challenge, err := readBytes(v, 16)
	if err != nil {
		return err
	}
	response, err := vncResponse(password, challenge)
	if err != nil {
		return err
	}
	if err = v.send(response); err != nil {
		return err
	}
	status, err := readBytes(v, 4)
	if err != nil {
		return err
	}
	if binary.BigEndian.Uint32(status) != 0 {
		return apperror.New("authentication_failed", "VNC authentication failed; check the VNC-specific password")
	}
	if err = v.send([]byte{1}); err != nil {
		return err
	} // shared desktop, never evict other viewers
	init, err := readBytes(v, 24)
	if err != nil {
		return err
	}
	w, h := int(binary.BigEndian.Uint16(init)), int(binary.BigEndian.Uint16(init[2:]))
	if !validDesktop(w, h) {
		return errors.New("The VNC desktop size exceeds the limit")
	}
	nameSize := binary.BigEndian.Uint32(init[20:])
	if nameSize > 65536 {
		return errors.New("The VNC desktop name is too long")
	}
	if _, err = io.CopyN(io.Discard, v, int64(nameSize)); err != nil {
		return err
	}
	v.frame = image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 3; i < len(v.frame.Pix); i += 4 {
		v.frame.Pix[i] = 255
	}
	// 32-bit little endian, 24 meaningful bits, RGB maxima 255.
	format := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	if err = v.send(format); err != nil {
		return err
	}
	list := []int32{7, 16, 5, 1, 0, -223, -32 + int32(v.quality), -256 + int32(v.compression)}
	if v.localCursor {
		list = append(list, -239)
	}
	encodings := []byte{2, 0, 0, byte(len(list))}
	for _, enc := range list {
		encodings = binary.BigEndian.AppendUint32(encodings, uint32(enc))
	}
	if err = v.send(encodings); err != nil {
		return err
	}
	return v.request(false)
}
func readVNCPixel(r io.Reader) (color.RGBA, error) {
	b, err := readBytes(r, 4)
	if err != nil {
		return color.RGBA{}, err
	}
	return color.RGBA{R: b[2], G: b[1], B: b[0], A: 255}, nil
}
func readVNCRaw(r io.Reader, w, h int) (*image.RGBA, error) {
	if !validDesktop(w, h) {
		return nil, errors.New("Invalid VNC rectangle")
	}
	b, err := readBytes(r, w*h*4)
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+2] = b[i+2], b[i]
		b[i+3] = 255
	}
	return &image.RGBA{Pix: b, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, nil
}
func readVNCHextile(r io.Reader, w, h int) (*image.RGBA, error) {
	if !validDesktop(w, h) {
		return nil, errors.New("Invalid VNC rectangle")
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	var bg, fg color.RGBA
	bgOK, fgOK := false, false
	for y := 0; y < h; y += 16 {
		for x := 0; x < w; x += 16 {
			tile := image.Rect(x, y, min(x+16, w), min(y+16, h))
			mask, err := readBytes(r, 1)
			if err != nil {
				return nil, err
			}
			m := mask[0]
			if m&1 != 0 {
				raw, err := readVNCRaw(r, tile.Dx(), tile.Dy())
				if err != nil {
					return nil, err
				}
				draw.Draw(out, tile, raw, image.Point{}, draw.Src)
				bgOK, fgOK = false, false
				continue
			}
			if m&^byte(31) != 0 || m&20 == 20 {
				return nil, errors.New("Invalid VNC Hextile flags")
			}
			if m&2 != 0 {
				bg, err = readVNCPixel(r)
				if err != nil {
					return nil, err
				}
				bgOK = true
			}
			if !bgOK {
				return nil, errors.New("VNC Hextile is missing the background color")
			}
			if m&4 != 0 {
				fg, err = readVNCPixel(r)
				if err != nil {
					return nil, err
				}
				fgOK = true
			}
			draw.Draw(out, tile, image.NewUniform(bg), image.Point{}, draw.Src)
			if m&8 != 0 {
				count, err := readBytes(r, 1)
				if err != nil {
					return nil, err
				}
				for i := 0; i < int(count[0]); i++ {
					c := fg
					if m&16 != 0 {
						c, err = readVNCPixel(r)
						if err != nil {
							return nil, err
						}
					} else if !fgOK {
						return nil, errors.New("VNC Hextile is missing the foreground color")
					}
					pos, err := readBytes(r, 2)
					if err != nil {
						return nil, err
					}
					sx, sy := x+int(pos[0]>>4), y+int(pos[0]&15)
					rect := image.Rect(sx, sy, sx+int(pos[1]>>4)+1, sy+int(pos[1]&15)+1)
					if !rect.In(tile) {
						return nil, errors.New("A VNC Hextile subrectangle is out of bounds")
					}
					draw.Draw(out, rect, image.NewUniform(c), image.Point{}, draw.Src)
				}
			}
			if m&16 != 0 {
				fgOK = false
			}
		}
	}
	return out, nil
}
func (v *vncWire) update(d *Desktop) error {
	header, err := readBytes(v, 3)
	if err != nil {
		return err
	}
	count := int(binary.BigEndian.Uint16(header[1:]))
	if count > 4096 {
		return errors.New("Too many VNC update rectangles")
	}
	for i := 0; i < count; i++ {
		b, err := readBytes(v, 12)
		if err != nil {
			return err
		}
		x, y, w, h := int(binary.BigEndian.Uint16(b)), int(binary.BigEndian.Uint16(b[2:])), int(binary.BigEndian.Uint16(b[4:])), int(binary.BigEndian.Uint16(b[6:]))
		encoding := int32(binary.BigEndian.Uint32(b[8:]))
		rect := image.Rect(x, y, x+w, y+h)
		if encoding == -223 {
			if !validDesktop(w, h) || i != count-1 {
				return errors.New("Invalid VNC desktop size update")
			}
			d.mu.Lock()
			v.frame = image.NewRGBA(image.Rect(0, 0, w, h))
			v.full = true
			for i := 3; i < len(v.frame.Pix); i += 4 {
				v.frame.Pix[i] = 255
			}
			d.mark(v.frame.Bounds())
			d.mu.Unlock()
			continue
		}
		if encoding == -239 {
			if err := v.readRichCursor(x, y, w, h); err != nil {
				return err
			}
			d.mu.Lock()
			d.cursor = v.cursor
			d.cursorEnabled = true
			d.mark(image.Rect(0, 0, 1, 1))
			d.mu.Unlock()
			continue
		}
		if rect.Empty() || !rect.In(v.frame.Bounds()) {
			return errors.New("The VNC rectangle is out of bounds")
		}
		switch encoding {
		case 7, 16:
			var pixels *image.RGBA
			if encoding == 7 {
				pixels, err = v.readTightRect(w, h)
			} else {
				pixels, err = v.readZRLERect(w, h)
			}
			if err != nil {
				return err
			}
			d.mu.Lock()
			draw.Draw(v.frame, rect, pixels, image.Point{}, draw.Src)
			d.mark(rect)
			d.mu.Unlock()
		case 0, 5:
			var pixels *image.RGBA
			if encoding == 0 {
				pixels, err = readVNCRaw(v, w, h)
			} else {
				pixels, err = readVNCHextile(v, w, h)
			}
			if err != nil {
				return err
			}
			d.mu.Lock()
			draw.Draw(v.frame, rect, pixels, image.Point{}, draw.Src)
			d.mark(rect)
			d.mu.Unlock()
		case 1:
			src, err := readBytes(v, 4)
			if err != nil {
				return err
			}
			point := image.Pt(int(binary.BigEndian.Uint16(src)), int(binary.BigEndian.Uint16(src[2:])))
			if !(image.Rectangle{Min: point, Max: point.Add(rect.Size())}).In(v.frame.Bounds()) {
				return errors.New("The VNC CopyRect source is out of bounds")
			}
			d.mu.Lock()
			draw.Draw(v.frame, rect, v.frame, point, draw.Src)
			d.mark(rect)
			d.mu.Unlock()
		default:
			return errors.Errorf("The server sent an unnegotiated VNC encoding %d", encoding)
		}
	}
	return nil
}
func OpenVNC(ctx context.Context, p connection.Input, c Credentials, opts VNCOptions) (*Desktop, error) {
	conn, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", Address(p))
	if err != nil {
		return nil, transportError(err)
	}
	v := &vncWire{Conn: conn, br: bufio.NewReader(conn), compression: opts.Compression, quality: opts.Quality, localCursor: opts.LocalCursor}
	_ = conn.SetReadDeadline(time.Now().Add(12 * time.Second))
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	err = v.handshake(c.Password)
	stop()
	if err != nil || ctx.Err() != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Time{})
	d, err := newDesktop()
	if err != nil {
		conn.Close()
		return nil, err
	}
	run, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.close = conn.Close
	d.snapshot = func() *image.RGBA { return v.frame }
	d.cursorEnabled = opts.LocalCursor
	var clipboardText string
	var clipboardReady bool
	d.clipboard = func(_ context.Context, action, text string) (string, error) {
		if action == "publish" {
			data, err := encodeVNCCutText(text)
			if err != nil {
				return "", err
			}
			if err = v.send(data); err != nil {
				return "", err
			}
			d.mu.Lock()
			clipboardReady = false
			clipboardText = ""
			d.mu.Unlock()
			return "", nil
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if !clipboardReady {
			return "", errors.New("No remote clipboard text has been received yet; copy something on the remote side first")
		}
		return clipboardText, nil
	}
	pointer := func(x, y int, mask byte) error {
		b := []byte{5, mask}
		b = binary.BigEndian.AppendUint16(b, uint16(x))
		b = binary.BigEndian.AppendUint16(b, uint16(y))
		return v.send(b)
	}
	key := func(code uint32, down bool) error {
		b := []byte{4, 0, 0, 0}
		if down {
			b[1] = 1
		}
		return v.send(binary.BigEndian.AppendUint32(b, code))
	}
	d.input = func(_ context.Context, in DesktopInput) error {
		switch in.Kind {
		case "move", "button", "wheel":
			d.mu.Lock()
			bounds := v.frame.Bounds()
			d.mu.Unlock()
			if !image.Pt(in.X, in.Y).In(bounds) {
				return errors.New("The coordinates are outside the desktop")
			}
			if in.Kind == "button" {
				if in.Button < 1 || in.Button > 3 {
					return errors.New("Invalid mouse button")
				}
				mask := []byte{0, 1, 4, 2}[in.Button]
				if in.Down {
					v.buttons |= mask
				} else {
					v.buttons &^= mask
				}
			}
			if in.Kind == "wheel" {
				mask := byte(8)
				if in.Delta < 0 {
					mask = 16
				}
				if err := pointer(in.X, in.Y, v.buttons|mask); err != nil {
					return err
				}
			}
			return pointer(in.X, in.Y, v.buttons)
		case "key":
			return key(in.Key, in.Down)
		case "text":
			if len(in.Text) > 4096 {
				return errors.New("The text is too long")
			}
			for _, r := range in.Text {
				code := uint32(r)
				if code > 255 {
					code |= 0x01000000
				}
				if err := key(code, true); err != nil {
					return err
				}
				if err := key(code, false); err != nil {
					return err
				}
			}
			return nil
		default:
			return errors.New("Unsupported desktop input")
		}
	}
	go func() {
		var failure error
		defer func() { conn.Close(); cancel(); d.finish(failure) }()
		for {
			kind, err := readBytes(v, 1)
			if err != nil {
				if run.Err() != nil {
					failure = run.Err()
				} else {
					failure = err
				}
				return
			}
			switch kind[0] {
			case 0:
				err = v.update(d)
				if err == nil {
					select {
					case <-time.After(33 * time.Millisecond):
					case <-run.Done():
						return
					}
					err = v.request(!v.full)
					v.full = false
				}
			case 1:
				err = errors.New("Received an unexpected palette in a true-color session")
			case 2: // Bell: no notification spam.
			case 3:
				var b []byte
				b, err = readBytes(v, 7)
				if err == nil {
					n := binary.BigEndian.Uint32(b[3:])
					if n > clipboardLimit {
						err = errors.New("The VNC clipboard message is too large")
					} else {
						var data []byte
						data, err = readBytes(v, int(n))
						if err == nil {
							d.mu.Lock()
							clipboardText = decodeVNCCutText(data)
							clipboardReady = true
							d.mu.Unlock()
						}
					}
				}
			default:
				err = errors.New("Unknown VNC server message")
			}
			if err != nil {
				failure = err
				return
			}
		}
	}()
	return d, nil
}
