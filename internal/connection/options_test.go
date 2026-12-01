package connection

import "testing"

func TestSerialOptionsAreNormalizedWithoutMutatingSnapshot(t *testing.T) {
	original := &SerialOptions{Device: " COM7 "}
	p, err := Normalize(Input{Name: "console", Protocol: Serial, Serial: original, Host: "stale.example", Port: 22, Username: "stale", JumpProfileID: "stale", FTPSMode: "implicit"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Host != "COM7" || p.Port != 0 || p.Username != "" || p.JumpProfileID != "" || p.FTPSMode != "" || p.Serial.BaudRate != 115200 {
		t.Fatalf("bad serial config: %+v", p)
	}
	if original.Device != " COM7 " || original.BaudRate != 0 {
		t.Fatal("original snapshot mutated")
	}
	for _, device := range []string{"", "file.txt", "/tmp/serial", "/dev/../etc/passwd", "COMx"} {
		p.Serial = &SerialOptions{Device: device}
		if _, err := Normalize(p); err == nil {
			t.Fatalf("accepted device %q", device)
		}
	}
}

func TestTunnelSafetyAndProtocolIsolation(t *testing.T) {
	tunnels := []Tunnel{{Kind: "dynamic", BindHost: "localhost", BindPort: 1080, TargetHost: "stale", TargetPort: 22}}
	base := Input{ID: "target", Name: "target", Protocol: SSH, Host: "example.test", Port: 22, Username: "user", Tunnels: tunnels}
	p, err := Normalize(base)
	if err != nil || p.Tunnels[0].BindHost != "127.0.0.1" || p.Tunnels[0].TargetHost != "" {
		t.Fatal(p, err)
	}
	if tunnels[0].BindHost != "localhost" || tunnels[0].TargetHost != "stale" {
		t.Fatal("tunnel snapshot mutated")
	}
	for _, host := range []string{"0.0.0.0", "::", "192.0.2.1", "example.test"} {
		q := base
		q.Tunnels = []Tunnel{{Kind: "dynamic", BindHost: host, BindPort: 1080}}
		if _, err := Normalize(q); err == nil {
			t.Fatalf("accepted public binding %s", host)
		}
	}
	q := base
	q.JumpProfileID = "target"
	if _, err := Normalize(q); err == nil {
		t.Fatal("self jump accepted")
	}
	q = base
	q.Protocol = FTP
	q.JumpProfileID = "other"
	q.Serial = &SerialOptions{Device: "COM1"}
	p, err = Normalize(q)
	if err != nil || p.JumpProfileID != "" || len(p.Tunnels) > 0 || p.Serial != nil {
		t.Fatal("cross protocol options retained", p, err)
	}
}

func TestFTPSRequiresTLSModeAndUser(t *testing.T) {
	p := Input{Name: "files", Protocol: FTPS, Host: "files.example", Port: 21, Username: "user"}
	got, err := Normalize(p)
	if err != nil || got.FTPSMode != "explicit" {
		t.Fatal(got, err)
	}
	p.FTPSMode = "plain"
	if _, err = Normalize(p); err == nil {
		t.Fatal("insecure TLS mode accepted")
	}
	p.FTPSMode = "implicit"
	p.Username = ""
	if _, err = Normalize(p); err == nil {
		t.Fatal("missing FTP username accepted")
	}
}
