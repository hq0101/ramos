package remote

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"github.com/hq0101/rdp-go/cliprdr"
	"github.com/hq0101/rdp-go/vchan"
	"strings"
	"testing"
	"time"
)

func TestVNCCutTextEncoding(t *testing.T) {
	b, err := encodeVNCCutText("café\r\nline")
	if err != nil || string(b[:4]) != string([]byte{6, 0, 0, 0}) || int(binary.BigEndian.Uint32(b[4:])) != len(b)-8 || decodeVNCCutText(b[8:]) != "café\nline" {
		t.Fatal("invalid cut text", err)
	}
	for _, v := range []string{"中文", "a\x00b", strings.Repeat("x", clipboardLimit+1)} {
		if _, err := encodeVNCCutText(v); err == nil {
			t.Fatal("unsupported text accepted")
		}
	}
}
func TestRDPClipboardExchangeAndTimeout(t *testing.T) {
	out := make(chan []byte, 20)
	c := &rdpClipboard{send: func(_ context.Context, b []byte) error { out <- b; return nil }, abort: func() { t.Error("unexpected abort") }}
	feed := func(raw []byte) {
		t.Helper()
		for offset := 0; ; {
			packet, last, err := vchan.Chunk(raw, offset, 1600)
			if err != nil {
				t.Fatal(err)
			}
			if err = c.handle(context.Background(), packet); err != nil {
				t.Fatal(err)
			}
			if last {
				return
			}
			offset += 1600
		}
	}
	hx := func(s string) []byte { b, _ := hex.DecodeString(s); return b }
	feed(hx("0100000000000000"))
	<-out
	feed(hx("0300010000000000"))
	result := make(chan clipboardResult, 1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() { s, e := c.exchange(ctx, "publish", "中文\ntext"); result <- clipboardResult{s, e} }()
	<-out
	feed(hx("0300010000000000"))
	if v := <-result; v.err != nil {
		t.Fatal(v.err)
	}
	feed(hx("04000000040000000d000000"))
	reply := <-out
	if text, err := cliprdr.DecodeText(reply[8:]); err != nil || text != "中文\ntext" {
		t.Fatal("publication lost", err)
	}
	offer := append(hx("02000000240000000d000000"), make([]byte, 32)...)
	feed(offer)
	<-out
	go func() { s, e := c.exchange(ctx, "read", ""); result <- clipboardResult{s, e} }()
	<-out
	data, _ := cliprdr.EncodeText(strings.Repeat("远端", 1200))
	packet := binary.LittleEndian.AppendUint32([]byte{5, 0, 1, 0}, uint32(len(data)))
	feed(append(packet, data...))
	if v := <-result; v.err != nil || v.text != strings.Repeat("远端", 1200) {
		t.Fatal("fragmented read failed", v.err)
	}
	short, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	go func() { s, e := c.exchange(short, "read", ""); result <- clipboardResult{s, e} }()
	<-out
	if v := <-result; v.err == nil {
		t.Fatal("missing timeout")
	}
	if _, err := c.exchange(ctx, "read", ""); err == nil {
		t.Fatal("overlapping untagged request")
	}
	feed(append(packet, data...)) // Late response is drained, never applied to another request.
	go func() { s, e := c.exchange(ctx, "read", ""); result <- clipboardResult{s, e} }()
	<-out
	feed(hx("0500020000000000"))
	if v := <-result; v.err == nil {
		t.Fatal("rejection accepted")
	}
}
