package remote

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"ramos/internal/connection"
)

// Real-host tests are opt-in. Never fall back to a developer's private network.
func realTestValue(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("set %s before enabling real-host tests", name)
	}
	return value
}

func realTestProfile(t *testing.T, protocol connection.Protocol) connection.Input {
	t.Helper()
	prefix := "RAMOS_" + strings.ToUpper(string(protocol))
	port := 22
	switch protocol {
	case connection.SFTP:
		prefix = "RAMOS_SSH"
	case connection.RDP:
		port = 3389
	case connection.VNC:
		port = 5900
	case connection.Telnet:
		port = 23
	}
	if raw := os.Getenv(prefix + "_PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 65535 {
			t.Fatalf("invalid %s_PORT", prefix)
		}
		port = parsed
	}
	p := connection.Input{ID: strings.ToLower(string(protocol)), Name: string(protocol) + " smoke", Protocol: protocol, Host: realTestValue(t, prefix+"_HOST"), Port: port}
	if protocol == connection.SSH || protocol == connection.SFTP || protocol == connection.RDP {
		p.Username = realTestValue(t, prefix+"_USER")
	}
	return p
}

func TestRealTestProfileUsesExplicitEnvironment(t *testing.T) {
	t.Setenv("RAMOS_SSH_HOST", "ssh.example.test")
	t.Setenv("RAMOS_SSH_USER", "fixture")
	t.Setenv("RAMOS_SSH_PORT", "2222")
	p := realTestProfile(t, connection.SFTP)
	if p.Host != "ssh.example.test" || p.Username != "fixture" || p.Port != 2222 || p.Protocol != connection.SFTP {
		t.Fatal("SFTP did not use the explicit SSH test target")
	}
}
