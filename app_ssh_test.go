package main

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ramos/internal/connection"
	"ramos/internal/credential"
	"ramos/internal/remote"
)

func newSSHIntegrationApp(t *testing.T) (*App, *remote.Trust) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("RAMOS_DATA_DIR", dir)
	app := NewApp()
	app.startup(context.Background())
	if app.startupErr != nil || app.remoteErr != nil {
		t.Fatal(app.startupErr, app.remoteErr)
	}
	trust, err := remote.NewTrust(filepath.Join(dir, "ssh-fixture-identities.json"))
	if err != nil {
		t.Fatal(err)
	}
	app.remote.CloseAll()
	app.remote = remote.NewService(trust, app.terminals, app.diagnostics)
	t.Cleanup(func() { app.shutdown(context.Background()) })
	return app, trust
}

func saveSSHIntegrationProfile(t *testing.T, app *App, name, host, jump, password string) connection.Input {
	t.Helper()
	p := connection.Input{Name: name, Protocol: connection.SSH, Host: host, Port: 22, Username: "fixture", JumpProfileID: jump}
	u := credential.Update{Action: "keep"}
	if password != "" {
		u = credential.Update{Action: "replace", Scope: "session", Secret: credential.Secret{Method: "password", Password: password}}
	}
	result, err := app.SaveConnectionWithCredential(p, u)
	if err != nil {
		t.Fatal(err)
	}
	return result.Profile.Input
}

func trustSSHIntegrationProfile(t *testing.T, trust *remote.Trust, p connection.Input) {
	t.Helper()
	if err := trust.Remember("ssh", remote.Identity{Address: remote.Address(p), Fingerprint: "SHA256:fixture-" + p.ID}); err != nil {
		t.Fatal(err)
	}
}

func TestAppSSHJumpSaveRejectsCyclesAndMissingProfiles(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	first := saveSSHIntegrationProfile(t, app, "first", "192.0.2.10", "", "")
	second := saveSSHIntegrationProfile(t, app, "second", "192.0.2.11", first.ID, "")
	first.JumpProfileID = second.ID
	if _, err := app.SaveConnection(first); err == nil {
		t.Fatal("cycle accepted")
	}
	stored, _, err := app.store.GetWithCredential(context.Background(), first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.JumpProfileID != "" {
		t.Fatal("failed cycle save changed stored profile")
	}
	first.JumpProfileID = first.ID
	if _, err := app.SaveConnection(first); err == nil {
		t.Fatal("self reference accepted")
	}
	first.JumpProfileID = "missing-profile"
	if _, err := app.SaveConnection(first); err == nil {
		t.Fatal("missing hop accepted")
	}
	other, err := app.SaveConnection(connection.Input{Name: "rdp", Protocol: connection.RDP, Host: "192.0.2.12", Port: 3389, Username: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	first.JumpProfileID = other.ID
	if _, err = app.SaveConnection(first); err == nil {
		t.Fatal("non-SSH jump accepted")
	}
}

func TestAppSSHConcurrentSavesCannotCreateJumpCycle(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	first := saveSSHIntegrationProfile(t, app, "first", "192.0.2.15", "", "")
	second := saveSSHIntegrationProfile(t, app, "second", "192.0.2.16", "", "")
	for range 12 {
		if _, err := app.SaveConnection(first); err != nil {
			t.Fatal(err)
		}
		if _, err := app.SaveConnection(second); err != nil {
			t.Fatal(err)
		}
		a, b := first, second
		a.JumpProfileID, b.JumpProfileID = second.ID, first.ID
		start := make(chan struct{})
		results := make(chan error, 2)
		for _, p := range []connection.Input{a, b} {
			go func() { <-start; _, err := app.SaveConnection(p); results <- err }()
		}
		close(start)
		success := 0
		for range 2 {
			if err := <-results; err == nil {
				success++
			}
		}
		if success != 1 {
			t.Fatal("concurrent reciprocal jump updates should accept exactly one", success)
		}
	}
}

func TestAppSSHJumpDepthBound(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	last := ""
	for i := range 5 {
		p := saveSSHIntegrationProfile(t, app, "chain", "192.0.2.20", last, "")
		last = p.ID
		app.mu.RLock()
		chain, err := app.jumpProfiles(p)
		app.mu.RUnlock()
		if err != nil || len(chain) != i {
			t.Fatal(len(chain), err)
		}
	}
	if _, err := app.SaveConnection(connection.Input{Name: "too deep", Protocol: connection.SSH, Host: "192.0.2.21", Port: 22, Username: "fixture", JumpProfileID: last}); err == nil {
		t.Fatal("five jump hops accepted")
	}
}

func TestAppSSHJumpResolvesInOrderWithoutMutatingSavedProfiles(t *testing.T) {
	app, trust := newSSHIntegrationApp(t)
	first := saveSSHIntegrationProfile(t, app, "outer", "192.0.2.30", "", "outer-private-secret")
	second := saveSSHIntegrationProfile(t, app, "inner", "192.0.2.31", first.ID, "inner-private-secret")
	second.Tunnels = []connection.Tunnel{{ID: "saved-tunnel", Kind: "dynamic", BindHost: "127.0.0.1", BindPort: 1080}}
	saved, err := app.SaveConnection(second)
	if err != nil {
		t.Fatal(err)
	}
	second = saved.Input
	trustSSHIntegrationProfile(t, trust, first)
	trustSSHIntegrationProfile(t, trust, second)
	target := connection.Input{Name: "target", Protocol: connection.SFTP, Host: "192.0.2.32", Port: 22, Username: "fixture", JumpProfileID: second.ID}
	hops, err := app.resolveJumps(target, app.remote)
	if err != nil {
		t.Fatal(err)
	}
	if len(hops) != 2 || hops[0].Profile.ID != first.ID || hops[1].Profile.ID != second.ID {
		t.Fatalf("wrong jump order: %+v", hops)
	}
	if hops[0].Credentials.Password != "outer-private-secret" || hops[1].Credentials.Password != "inner-private-secret" {
		t.Fatal("jump credentials were not independently resolved")
	}
	for _, hop := range hops {
		if hop.Credentials.Fingerprint != "SHA256:fixture-"+hop.Profile.ID {
			t.Fatal("wrong jump identity")
		}
		if len(hop.Credentials.Jumps) != 0 || len(hop.Profile.Tunnels) != 0 || hop.Profile.JumpProfileID != "" {
			t.Fatal("resolved hop retained nested effects")
		}
	}
	stored, _, err := app.store.GetWithCredential(context.Background(), second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.JumpProfileID != first.ID || len(stored.Tunnels) != 1 {
		t.Fatal("jump resolution mutated saved profile")
	}
	profiles, err := app.ListConnections()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(profiles)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private-secret") {
		t.Fatal("jump secrets leaked into profile listing")
	}
}

func TestAppSSHJumpRequiresCredentialsAndTrustBeforeNetwork(t *testing.T) {
	app, trust := newSSHIntegrationApp(t)
	jump := saveSSHIntegrationProfile(t, app, "gateway", "192.0.2.40", "", "")
	target := connection.Input{Name: "target", Protocol: connection.SSH, Host: "192.0.2.41", Port: 22, Username: "fixture", JumpProfileID: jump.ID}
	if _, err := app.resolveJumps(target, app.remote); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatal("missing jump credential not blocked", err)
	}
	result, err := app.SaveConnectionWithCredential(jump, credential.Update{Action: "replace", Scope: "session", Secret: credential.Secret{Method: "password", Password: "jump-private-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	jump = result.Profile.Input
	if _, err := app.resolveJumps(target, app.remote); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatal("untrusted jump not blocked", err)
	}
	trustSSHIntegrationProfile(t, trust, jump)
	if _, err := app.resolveJumps(target, app.remote); err != nil {
		t.Fatal(err)
	}
	jump.Host = "192.0.2.42"
	if _, err := app.SaveConnection(jump); err != nil {
		t.Fatal(err)
	}
	if _, err := app.resolveJumps(target, app.remote); err == nil {
		t.Fatal("changed jump target reused old credential")
	}
}

func TestAppSSHConnectDiscardsInjectedJumps(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan bool, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			accepted <- false
			return
		}
		_ = c.Close()
		accepted <- true
	}()
	p := connection.Input{Name: "direct", Protocol: connection.SSH, Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "fixture"}
	r := remote.ConnectRequest{RequestID: "injected-jump", Profile: p, Credentials: remote.Credentials{Password: "target-fixture", Fingerprint: "SHA256:fixture", Jumps: []remote.SSHJump{{Profile: connection.Input{Protocol: connection.RDP}}}}, Cols: 80, Rows: 24}
	if _, err := app.ConnectRemote(r); err == nil {
		t.Fatal("closed fixture unexpectedly connected")
	}
	select {
	case ok := <-accepted:
		if !ok {
			t.Fatal("direct fixture was not reached")
		}
	case <-time.After(time.Second):
		t.Fatal("caller-supplied jump overrode backend route")
	}
}

func TestAppSSHInjectedJumpCannotBypassSavedHopRequirements(t *testing.T) {
	app, _ := newSSHIntegrationApp(t)
	jump := saveSSHIntegrationProfile(t, app, "missing credential", "192.0.2.50", "", "")
	target := connection.Input{Name: "target", Protocol: connection.SSH, Host: "192.0.2.51", Port: 22, Username: "fixture", JumpProfileID: jump.ID}
	r := remote.ConnectRequest{RequestID: "forged-credentials", Profile: target, Credentials: remote.Credentials{Password: "target-fixture", Fingerprint: "SHA256:fixture", Jumps: []remote.SSHJump{{Profile: jump, Credentials: remote.Credentials{Password: "injected", Fingerprint: "SHA256:injected"}}}}, Cols: 80, Rows: 24}
	if _, err := app.ConnectRemote(r); err == nil || !strings.Contains(err.Error(), "credentials") {
		t.Fatal("injected hop bypassed vault requirements", err)
	}
}
