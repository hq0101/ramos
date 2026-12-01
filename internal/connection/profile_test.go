package connection

import "testing"

func TestNormalize(t *testing.T) {
	base := Input{Name: "开发", Protocol: SSH, Host: "[2001:db8::1]", Port: 22, Username: "deploy"}
	got, err := Normalize(base)
	if err != nil || got.Host != "2001:db8::1" || got.Group != "未分组" {
		t.Fatalf("normalization: %#v %v", got, err)
	}
	for _, host := range []string{"https://example.org", "user:password@host", "host:22", "a\nb", "-bad.host", "a..b", ""} {
		t.Run(host, func(t *testing.T) {
			bad := base
			bad.Host = host
			if _, err := Normalize(bad); err == nil {
				t.Fatal("invalid host accepted")
			}
		})
	}
	for _, port := range []int{0, -1, 65536} {
		bad := base
		bad.Port = port
		if _, err := Normalize(bad); err == nil {
			t.Fatalf("accepted port %d", port)
		}
	}
	bad := base
	bad.Protocol = "Unsupported"
	if _, err := Normalize(bad); err == nil {
		t.Fatal("unknown protocol accepted")
	}
	bad = base
	bad.Username = ""
	if _, err := Normalize(bad); err == nil {
		t.Fatal("missing username accepted")
	}
}
