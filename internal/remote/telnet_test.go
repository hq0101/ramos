package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
	"ramos/internal/connection"
	"ramos/internal/terminal"
)

func TestTelnetNegotiationFragmentation(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	tn := &Telnet{conn: a, cols: 255, rows: 40, done: make(chan struct{})}
	received := make(chan []byte, 1)
	go func() {
		var out bytes.Buffer
		buffer := make([]byte, 256)
		for {
			n, err := b.Read(buffer)
			out.Write(buffer[:n])
			if err != nil {
				received <- out.Bytes()
				return
			}
		}
	}()
	input := []byte{tnIAC, tnDO, 31, tnIAC, tnDO, 31, tnIAC, tnDO, 24, tnIAC, tnSB, 24, 1, tnIAC, tnSE, 'A', '\r', 0, tnIAC, tnIAC, 'B', tnIAC, tnWILL, 99}
	for _, v := range input {
		if err := tn.feed([]byte{v}); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(tn.out, []byte{'A', '\r', 255, 'B'}) {
		t.Fatalf("bad terminal bytes: %x", tn.out)
	}
	tn.Close()
	reply := <-received
	if bytes.Count(reply, []byte{tnIAC, tnWILL, 31}) != 1 {
		t.Fatal("NAWS negotiation loop")
	}
	if !bytes.Contains(reply, []byte{tnIAC, tnSB, 31, 0, 255, 255, 0, 40, tnIAC, tnSE}) {
		t.Fatalf("window size not escaped: %x", reply)
	}
	if !bytes.Contains(reply, []byte("xterm-256color")) || !bytes.Contains(reply, []byte{tnIAC, tnDONT, 99}) {
		t.Fatal("terminal type or unknown option response missing")
	}
}

func TestRealTelnetLogin(t *testing.T) {
	if os.Getenv("RAMOS_TELNET_LOGIN_TEST") != "1" {
		t.Skip("opt-in Telnet login")
	}
	user, password := os.Getenv("RAMOS_TELNET_USER"), os.Getenv("RAMOS_TEST_PASSWORD")
	if user == "" || password == "" {
		t.Fatal("credentials not supplied")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p := realTestProfile(t, connection.Telnet)
	process, err := OpenTelnet(ctx, p, 103, 31)
	if err != nil {
		t.Fatal(err)
	}
	manager := terminal.NewManager()
	defer manager.CloseAll()
	session, err := manager.Attach(p.Name, Address(p), process)
	if err != nil {
		t.Fatal(err)
	}
	send := func(s string) {
		t.Helper()
		if err := manager.Write(session.ID, base64.StdEncoding.EncodeToString([]byte(s))); err != nil {
			t.Fatal(err)
		}
	}
	login := regexp.MustCompile(`(?i)(login|username):\s*$`)
	prompt := regexp.MustCompile(`(?m)[#$] ?$`)
	state := 0
	output := ""
	send("\r")
	for deadline := time.Now().Add(50 * time.Second); time.Now().Before(deadline); {
		out, err := manager.Pull(session.ID)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := base64.StdEncoding.DecodeString(out.Data)
		output += string(data)
		if len(output) > 65536 {
			output = output[len(output)-65536:]
		}
		lower := strings.ToLower(output)
		if strings.Contains(lower, "login incorrect") || strings.Contains(lower, "authentication failure") {
			t.Fatal("Telnet account authentication rejected")
		}
		switch state {
		case 0:
			if login.MatchString(output) {
				send(user + "\r")
				state = 1
				output = ""
			}
		case 1:
			if regexp.MustCompile(`(?i)password:\s*$`).MatchString(output) {
				send(password + "\r")
				state = 2
				output = ""
			}
		case 2:
			if prompt.MatchString(output) {
				send("printf 'xterm-telnet-%s\\n' ok; stty size; exit\r")
				state = 3
				output = ""
			}
		case 3:
			if strings.Contains(output, "xterm-telnet-ok") && strings.Contains(output, "31 103") {
				t.Log("Telnet login, terminal command round trip and NAWS passed")
				return
			}
		}
		if out.Exited {
			if state == 3 {
				t.Logf("post-login test output: %q", output)
			}
			t.Fatalf("Telnet closed during stage %d", state)
		}
	}
	t.Fatalf("Telnet timed out during stage %d (0=login prompt, 1=password prompt, 2=shell, 3=round trip)", state)
}
func TestTelnetCloseUnblocksRead(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	tn := &Telnet{conn: a, done: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := io.Copy(io.Discard, tn); done <- err }()
	tn.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("read blocked")
	}
	if _, err := tn.Wait(); err != nil {
		t.Fatal(err)
	}
}
func TestRealTelnet(t *testing.T) {
	if os.Getenv("RAMOS_TELNET_TEST") != "1" {
		t.Skip("opt-in Telnet probe")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p := realTestProfile(t, connection.Telnet)
	process, err := OpenTelnet(ctx, p, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	manager := terminal.NewManager()
	defer manager.CloseAll()
	session, err := manager.Attach(p.Name, Address(p), process)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.Write(session.ID, base64.StdEncoding.EncodeToString([]byte{'\r'})); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(35 * time.Second)
	size := 0
	for time.Now().Before(deadline) {
		out, err := manager.Pull(session.ID)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := base64.StdEncoding.DecodeString(out.Data)
		size += len(data)
		if size > 0 {
			t.Logf("Telnet decoded %d terminal bytes; no credentials sent", size)
			t.Logf("Telnet initial output: %q", data)
			return
		}
		if out.Exited {
			t.Fatalf("service closed before terminal data: %s", out.Error)
		}
	}
	t.Fatal("TCP connected but no Telnet login output within 35 seconds, including terminal negotiation and one empty Enter")
}
