package remote

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"

	"github.com/cockroachdb/errors"
)

// VNCOptions carries the client-side Tight/ZRLE tuning advertised at handshake.
type VNCOptions struct {
	Compression int
	Quality     int
	LocalCursor bool
}

func DefaultVNCOptions() VNCOptions { return VNCOptions{Compression: 2, Quality: 8, LocalCursor: true} }

type vncCursor struct {
	png     []byte
	hot     image.Point
	visible bool
}

// cpixel reads a 3-byte compressed pixel (32bpp / depth 24 true color).
func readCPIXEL(r io.Reader) (color.RGBA, error) {
	b, err := readBytes(r, 3)
	if err != nil {
		return color.RGBA{}, err
	}
	return color.RGBA{R: b[2], G: b[1], B: b[0], A: 255}, nil
}

func readCompactLength(r io.Reader) (int, error) {
	n := 0
	for {
		b, err := readBytes(r, 1)
		if err != nil {
			return 0, err
		}
		n += int(b[0])
		if b[0] != 255 {
			return n, nil
		}
		if n > 16<<20 {
			return 0, errors.New("The VNC compressed block is too large")
		}
	}
}

func (v *vncWire) tightStream(i int, reset bool) (io.Reader, error) {
	if reset && v.tightZ[i] != nil {
		_ = v.tightZ[i].Close()
		v.tightZ[i] = nil
	}
	if v.tightZ[i] == nil {
		z, err := zlib.NewReader(v)
		if err != nil {
			return nil, err
		}
		v.tightZ[i] = z
	}
	return v.tightZ[i], nil
}

func (v *vncWire) zrleStream() (io.Reader, error) {
	if v.zrleZ == nil {
		z, err := zlib.NewReader(v)
		if err != nil {
			return nil, err
		}
		v.zrleZ = z
	}
	return v.zrleZ, nil
}

func fillRect(out *image.RGBA, c color.RGBA) {
	draw.Draw(out, out.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
}

// readTightRect decodes one Tight rectangle (fill / jpeg / png / basic filters).
func (v *vncWire) readTightRect(w, h int) (*image.RGBA, error) {
	if !validDesktop(w, h) {
		return nil, errors.New("Invalid VNC rectangle")
	}
	ctrl, err := readBytes(v, 1)
	if err != nil {
		return nil, err
	}
	c := ctrl[0]
	for i := 0; i < 4; i++ {
		if c&(1<<uint(i)) != 0 {
			if v.tightZ[i] != nil {
				_ = v.tightZ[i].Close()
				v.tightZ[i] = nil
			}
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	if c&0x80 != 0 {
		switch (c >> 4) & 7 {
		case 0:
			p, err := readCPIXEL(v)
			if err != nil {
				return nil, err
			}
			fillRect(out, p)
			return out, nil
		case 1, 2:
			n, err := readCompactLength(v)
			if err != nil {
				return nil, err
			}
			data, err := readBytes(v, n)
			if err != nil {
				return nil, err
			}
			var img image.Image
			if (c>>4)&7 == 1 {
				img, err = jpeg.Decode(bytes.NewReader(data))
			} else {
				img, err = png.Decode(bytes.NewReader(data))
			}
			if err != nil {
				return nil, errors.Wrap(err, "The VNC Tight image block is invalid")
			}
			draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
			return out, nil
		default:
			return nil, errors.New("Unsupported VNC Tight compression type")
		}
	}
	stream, err := v.tightStream(int((c>>4)&3), false)
	if err != nil {
		return nil, err
	}
	filter := byte(0)
	if c&0x40 != 0 {
		fb, err := readBytes(v, 1)
		if err != nil {
			return nil, err
		}
		filter = fb[0]
	}
	switch filter {
	case 0:
		raw, err := readBytes(stream, w*h*3)
		if err != nil {
			return nil, err
		}
		for i := 0; i < w*h; i++ {
			out.Pix[i*4] = raw[i*3+2]
			out.Pix[i*4+1] = raw[i*3+1]
			out.Pix[i*4+2] = raw[i*3]
			out.Pix[i*4+3] = 255
		}
		return out, nil
	case 1, 2:
		if _, err := readCompactLength(v); err != nil {
			return nil, err
		}
		r := stream
		if filter == 1 {
			nc, err := readBytes(r, 1)
			if err != nil {
				return nil, err
			}
			count := int(nc[0]) + 1
			if count > 256 {
				return nil, errors.New("Invalid VNC Tight palette size")
			}
			palette := make([]color.RGBA, count)
			for i := range palette {
				p, err := readCPIXEL(r)
				if err != nil {
					return nil, err
				}
				palette[i] = p
			}
			if count == 2 {
				for y := 0; y < h; y++ {
					row, err := readBytes(r, (w+7)/8)
					if err != nil {
						return nil, err
					}
					for x := 0; x < w; x++ {
						idx := (row[x/8] >> uint(7-x%8)) & 1
						out.SetRGBA(x, y, palette[idx])
					}
				}
			} else {
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						ib, err := readBytes(r, 1)
						if err != nil {
							return nil, err
						}
						if int(ib[0]) >= count {
							return nil, errors.New("VNC Tight palette index out of range")
						}
						out.SetRGBA(x, y, palette[ib[0]])
					}
				}
			}
			return out, nil
		}
		// Gradient filter: stored = actual - predicted (mod 256).
		raw, err := readBytes(r, w*h*3)
		if err != nil {
			return nil, err
		}
		est := func(x, y, ch int) int {
			left, above, aboveLeft := 0, 0, 0
			if x > 0 {
				left = int(out.Pix[(y*w+x-1)*4+ch])
			}
			if y > 0 {
				above = int(out.Pix[((y-1)*w+x)*4+ch])
			}
			if x > 0 && y > 0 {
				aboveLeft = int(out.Pix[((y-1)*w+x-1)*4+ch])
			}
			p := left + above - aboveLeft
			if p < 0 {
				p = 0
			}
			if p > 255 {
				p = 255
			}
			return p
		}
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				for ch := 0; ch < 3; ch++ {
					out.Pix[(y*w+x)*4+ch] = byte((int(raw[(y*w+x)*3+(2-ch)]) + est(x, y, ch)) & 255)
				}
				out.Pix[(y*w+x)*4+3] = 255
			}
		}
		return out, nil
	default:
		return nil, errors.New("Unsupported VNC Tight filter")
	}
}

// readZRLERect decodes one ZRLE rectangle (64x64 tiles, single zlib stream).
func (v *vncWire) readZRLERect(w, h int) (*image.RGBA, error) {
	if !validDesktop(w, h) {
		return nil, errors.New("Invalid VNC rectangle")
	}
	n, err := readBytes(v, 4)
	if err != nil {
		return nil, err
	}
	size := int(binary.BigEndian.Uint32(n))
	if size > 16<<20 {
		return nil, errors.New("The VNC ZRLE block is too large")
	}
	r, err := v.zrleStream()
	if err != nil {
		return nil, err
	}
	_ = size // compressed segment length; tiles are parsed streaming from the zlib stream
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for ty := 0; ty < h; ty += 64 {
		for tx := 0; tx < w; tx += 64 {
			tw, th := min(64, w-tx), min(64, h-ty)
			sub, err := readBytes(r, 1)
			if err != nil {
				return nil, err
			}
			s := sub[0]
			switch {
			case s == 0:
				for y := 0; y < th; y++ {
					for x := 0; x < tw; x++ {
						p, err := readCPIXEL(r)
						if err != nil {
							return nil, err
						}
						out.SetRGBA(tx+x, ty+y, p)
					}
				}
			case s == 1:
				p, err := readCPIXEL(r)
				if err != nil {
					return nil, err
				}
				draw.Draw(out, image.Rect(tx, ty, tx+tw, ty+th), image.NewUniform(p), image.Point{}, draw.Src)
			case s >= 2 && s <= 16:
				palette, err := readZRLEPalette(r, int(s))
				if err != nil {
					return nil, err
				}
				if err := readZRLEPackedIndices(r, out, tx, ty, tw, th, palette); err != nil {
					return nil, err
				}
			case s == 128:
				x, y := 0, 0
				for y < th {
					p, err := readCPIXEL(r)
					if err != nil {
						return nil, err
					}
					run, err := readCompactLength(r)
					if err != nil {
						return nil, err
					}
					run++
					for i := 0; i < run; i++ {
						if y >= th {
							return nil, errors.New("VNC ZRLE run overflows the tile")
						}
						out.SetRGBA(tx+x, ty+y, p)
						x++
						if x == tw {
							x, y = 0, y+1
						}
					}
				}
			case s == 129:
				nc, err := readBytes(r, 1)
				if err != nil {
					return nil, err
				}
				palette, err := readZRLEPalette(r, int(nc[0]))
				if err != nil {
					return nil, err
				}
				x, y := 0, 0
				for y < th {
					ib, err := readBytes(r, 1)
					if err != nil {
						return nil, err
					}
					idx := int(ib[0] & 127)
					if idx >= len(palette) {
						return nil, errors.New("VNC ZRLE palette index out of range")
					}
					run := 1
					if ib[0]&128 != 0 {
						run, err = readCompactLength(r)
						if err != nil {
							return nil, err
						}
						run++
					}
					for i := 0; i < run; i++ {
						if y >= th {
							return nil, errors.New("VNC ZRLE run overflows the tile")
						}
						out.SetRGBA(tx+x, ty+y, palette[idx])
						x++
						if x == tw {
							x, y = 0, y+1
						}
					}
				}
			default:
				return nil, errors.New("Unsupported VNC ZRLE subencoding")
			}
		}
	}
	return out, nil
}

func readZRLEPalette(r io.Reader, count int) ([]color.RGBA, error) {
	if count < 1 || count > 127 {
		return nil, errors.New("Invalid VNC ZRLE palette size")
	}
	palette := make([]color.RGBA, count)
	for i := range palette {
		p, err := readCPIXEL(r)
		if err != nil {
			return nil, err
		}
		palette[i] = p
	}
	return palette, nil
}

func readZRLEPackedIndices(r io.Reader, out *image.RGBA, tx, ty, tw, th int, palette []color.RGBA) error {
	bits := 4
	if len(palette) == 2 {
		bits = 1
	} else if len(palette) <= 4 {
		bits = 2
	}
	for y := 0; y < th; y++ {
		row, err := readBytes(r, (tw*bits+7)/8)
		if err != nil {
			return err
		}
		for x := 0; x < tw; x++ {
			shift := uint(8 - bits - (x*bits)%8)
			idx := (row[(x*bits)/8] >> shift) & byte((1<<uint(bits))-1)
			if int(idx) >= len(palette) {
				return errors.New("VNC ZRLE palette index out of range")
			}
			out.SetRGBA(tx+x, ty+y, palette[idx])
		}
	}
	return nil
}

// readRichCursor decodes a -239 cursor pseudo-rectangle.
func (v *vncWire) readRichCursor(x, y, w, h int) error {
	if w*h == 0 {
		v.cursor = vncCursor{}
		return nil
	}
	if w > 256 || h > 256 {
		return errors.New("The VNC cursor is too large")
	}
	pix, err := readBytes(v, w*h*4)
	if err != nil {
		return err
	}
	mask, err := readBytes(v, ((w+7)/8)*h)
	if err != nil {
		return err
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		row, col := i/w, i%w
		bit := (mask[row*((w+7)/8)+col/8] >> uint(7-col%8)) & 1
		img.Pix[i*4] = pix[i*4+2]
		img.Pix[i*4+1] = pix[i*4+1]
		img.Pix[i*4+2] = pix[i*4]
		if bit != 0 {
			img.Pix[i*4+3] = 255
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	v.cursor = vncCursor{png: buf.Bytes(), hot: image.Pt(x, y), visible: true}
	return nil
}