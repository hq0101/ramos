package remote

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"testing"
	"time"
)

func cpixel(c color.RGBA) []byte { return []byte{c.B, c.G, c.R} }

func feedWire(t *testing.T, data []byte) *vncWire {
	t.Helper()
	a, b := net.Pipe()
	t.Cleanup(func() { a.Close(); b.Close() })
	go func() {
		b.Write(data)
		b.Close()
	}()
	_ = a.SetReadDeadline(time.Now().Add(5 * time.Second))
	return &vncWire{Conn: a, br: bufio.NewReader(a)}
}

// streamSegments compresses consecutive payloads through ONE zlib stream and
// returns the compressed segments, mirroring the persistent-stream wire layout.
func streamSegments(payloads [][]byte) [][]byte {
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	var segs [][]byte
	start := 0
	for _, p := range payloads {
		zw.Write(p)
		zw.Flush()
		segs = append(segs, append([]byte(nil), buf.Bytes()[start:]...))
		start = buf.Len()
	}
	zw.Close()
	return segs
}

func compactLen(n int) []byte {
	var out []byte
	for n >= 255 {
		out = append(out, 255)
		n -= 255
	}
	return append(out, byte(n))
}

func TestZRLESolidRawPaletteAndRLE(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	tile := func(build func(io.Writer)) []byte {
		var b bytes.Buffer
		build(&b)
		return b.Bytes()
	}
	segs := streamSegments([][]byte{
		tile(func(r io.Writer) { r.Write([]byte{1}); r.Write(cpixel(red)) }),
		tile(func(r io.Writer) {
			r.Write([]byte{0})
			for i := 0; i < 4; i++ {
				r.Write(cpixel(blue))
			}
		}),
		tile(func(r io.Writer) {
			r.Write([]byte{2})
			r.Write(cpixel(red))
			r.Write(cpixel(blue))
			r.Write([]byte{0b01000000, 0b10000000})
		}),
		tile(func(r io.Writer) { r.Write([]byte{128}); r.Write(cpixel(red)); r.Write([]byte{3}) }),
		tile(func(r io.Writer) {
			r.Write([]byte{129, 2})
			r.Write(cpixel(red))
			r.Write(cpixel(blue))
			r.Write([]byte{0x80 | 0, 3})
		}),
	})
	var wire []byte
	for _, s := range segs {
		wire = append(wire, binary.BigEndian.AppendUint32(nil, uint32(len(s)))...)
		wire = append(wire, s...)
	}
	v := feedWire(t, wire)
	sizes := [][2]int{{2, 2}, {2, 2}, {2, 2}, {4, 1}, {4, 1}}
	want := []color.RGBA{red, blue, red, red, red}
	for i, sz := range sizes {
		img, err := v.readZRLERect(sz[0], sz[1])
		if err != nil {
			t.Fatalf("rect %d: %v", i, err)
		}
		if got := img.RGBAAt(0, 0); got != want[i] {
			t.Fatalf("rect %d pixel0 = %v want %v", i, got, want[i])
		}
	}
}

func TestTightFillCopyPaletteGradientJpeg(t *testing.T) {
	red := color.RGBA{R: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	var copyRaw, palRaw, gradRaw bytes.Buffer
	for i := 0; i < 4; i++ {
		copyRaw.Write(cpixel(green))
	}
	palRaw.Write([]byte{1})
	palRaw.Write(cpixel(red))
	palRaw.Write(cpixel(green))
	palRaw.Write([]byte{0b01000000, 0b10000000})
	gradRaw.Write(cpixel(red))
	gradRaw.Write([]byte{0, 0, 0})
	segs := streamSegments([][]byte{copyRaw.Bytes(), palRaw.Bytes(), gradRaw.Bytes()})
	var jb bytes.Buffer
	ji := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < 4; i++ {
		ji.SetRGBA(i%2, i/2, red)
	}
	if err := jpeg.Encode(&jb, ji, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	var wire []byte
	wire = append(wire, 0x80)
	wire = append(wire, cpixel(red)...)
	wire = append(wire, 0x00)
	wire = append(wire, segs[0]...)
	wire = append(wire, 0x40, 1)
	wire = append(wire, compactLen(len(segs[1]))...)
	wire = append(wire, segs[1]...)
	wire = append(wire, 0x40, 2)
	wire = append(wire, compactLen(len(segs[2]))...)
	wire = append(wire, segs[2]...)
	wire = append(wire, 0x90)
	wire = append(wire, compactLen(jb.Len())...)
	wire = append(wire, jb.Bytes()...)
	v := feedWire(t, wire)
	img, err := v.readTightRect(2, 2)
	if err != nil || img.RGBAAt(0, 0) != red {
		t.Fatal("fill", err, img)
	}
	img, err = v.readTightRect(2, 2)
	if err != nil || img.RGBAAt(1, 1) != green {
		t.Fatal("copy", err, img)
	}
	img, err = v.readTightRect(2, 2)
	if err != nil || img.RGBAAt(1, 0) != green || img.RGBAAt(0, 0) != red {
		t.Fatal("palette", err, img)
	}
	img, err = v.readTightRect(2, 1)
	if err != nil || img.RGBAAt(1, 0) != red {
		t.Fatal("gradient", err, img)
	}
	img, err = v.readTightRect(2, 2)
	if err != nil || img.RGBAAt(0, 0).R < 200 {
		t.Fatal("jpeg", err, img)
	}
}

func TestRichCursorDecode(t *testing.T) {
	var wire []byte
	wire = append(wire, 0, 0, 255, 255, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	wire = append(wire, 0b10000000, 0)
	v := feedWire(t, wire)
	if err := v.readRichCursor(3, 1, 2, 2); err != nil {
		t.Fatal(err)
	}
	if !v.cursor.visible || v.cursor.hot != image.Pt(3, 1) {
		t.Fatal("cursor hot/visible", v.cursor)
	}
	img, err := png.Decode(bytes.NewReader(v.cursor.png))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, a := img.At(0, 0).RGBA()
	if a == 0 || r < 60000 || g > 1000 || b > 1000 {
		t.Fatal("cursor pixel", r, g, b, a)
	}
	if _, _, _, a2 := img.At(1, 0).RGBA(); a2 != 0 {
		t.Fatal("cursor mask transparency")
	}
}