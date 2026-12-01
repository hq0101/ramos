package remote

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
	"ramos/internal/connection"
)

func TestDesktopBinaryFrameAndAuthorization(t *testing.T) {
	d, _ := newDesktop()
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	img.SetRGBA(2, 3, color.RGBA{R: 255, A: 255})
	d.snapshot = func() *image.RGBA { return img }
	d.mark(img.Bounds())
	s := &Service{desktops: map[string]*Desktop{"test": d}}
	req := httptest.NewRequest("GET", "/desktop-frame/test?after=0", nil)
	res := httptest.NewRecorder()
	s.ServeFrame(res, req)
	if res.Code != 404 {
		t.Fatal("frame accessible without token")
	}
	req.Header.Set("Authorization", "Bearer "+d.token)
	res = httptest.NewRecorder()
	s.ServeFrame(res, req)
	if res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}
	b := res.Body.Bytes()
	if string(b[:4]) != "XD01" || binary.BigEndian.Uint32(b[4:]) != 20 {
		t.Fatal("bad envelope")
	}
	cursorLen := int(binary.BigEndian.Uint32(b[28:]))
	decoded, err := png.Decode(bytes.NewReader(b[32+cursorLen:]))
	if err != nil || decoded.Bounds().Dx() != 20 {
		t.Fatal("bad PNG")
	}
	d.mark(image.Rect(2, 3, 3, 4))
	b, err = d.frame(context.Background(), 1)
	if err != nil || binary.BigEndian.Uint32(b[12:]) != 2 {
		t.Fatal("dirty region not coalesced")
	}
	b, err = d.frame(context.Background(), 0)
	if err != nil || binary.BigEndian.Uint32(b[12:]) != 0 {
		t.Fatal("stale client did not receive full snapshot")
	}
}
func TestVNCHextileAndMalformedBounds(t *testing.T) {
	// Solid blue background with a red 2x2 subrectangle.
	data := []byte{2 | 4 | 8, 255, 0, 0, 0, 0, 0, 255, 0, 1, 0x12, 0x11}
	img, err := readVNCHextile(bytes.NewReader(data), 16, 16)
	if err != nil {
		t.Fatal(err)
	}
	if img.RGBAAt(1, 2).R != 255 || img.RGBAAt(0, 0).B != 255 {
		t.Fatal("pixel colors incorrect")
	}
	data[len(data)-1] = 0xff
	if _, err = readVNCHextile(bytes.NewReader(data), 16, 16); err == nil {
		t.Fatal("out of bounds subrectangle accepted")
	}
	if _, err = readVNCHextile(bytes.NewReader([]byte{0}), 16, 16); err == nil {
		t.Fatal("missing background accepted")
	}
}
func TestRealDesktops(t *testing.T) {
	if os.Getenv("RAMOS_DESKTOP_TEST") != "1" {
		t.Skip("opt-in desktop test")
	}
	password := os.Getenv("RAMOS_TEST_PASSWORD")
	if password == "" {
		t.Fatal("test password missing")
	}
	for _, p := range []connection.Input{realTestProfile(t, connection.RDP), realTestProfile(t, connection.VNC)} {
		t.Run(string(p.Protocol), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			c := Credentials{Password: password}
			var d *Desktop
			var err error
			if p.Protocol == connection.RDP {
				i, e := ProbeRDP(ctx, p)
				if e != nil {
					t.Fatal(e)
				}
				c.Fingerprint = i.Fingerprint
				t.Log("Observed certificate SHA-256:", i.Fingerprint)
				d, err = OpenRDP(ctx, p, c)
			} else {
				c.Password = realTestValue(t, "RAMOS_VNC_PASSWORD")
				d, err = OpenVNC(ctx, p, c, DefaultVNCOptions())
			}
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			for ctx.Err() == nil {
				b, err := d.frame(ctx, 0)
				if err != nil {
					t.Fatal(err)
				}
				if len(b) == 0 {
					continue
				}
				img, err := png.Decode(bytes.NewReader(b[28:]))
				if err != nil {
					t.Fatal(err)
				}
				if img.Bounds().Empty() {
					t.Fatal("empty frame")
				}
				t.Logf("received %dx%d desktop frame, PNG payload %d bytes", binary.BigEndian.Uint32(b[4:]), binary.BigEndian.Uint32(b[8:]), len(b)-28)
				if err = d.Input(DesktopInput{Kind: "move", X: 10, Y: 10}); err != nil {
					t.Fatal(err)
				}
				return
			}
			t.Fatal("first frame timed out")
		})
	}
}
