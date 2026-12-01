package remote

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
	"ramos/internal/connection"
	"ramos/internal/terminal"
)

func TestRealMixedRemoteSessions(t *testing.T) {
	if os.Getenv("RAMOS_MIXED_TEST") != "1" {
		t.Skip("opt-in mixed sessions")
	}
	password, vncPassword := os.Getenv("RAMOS_TEST_PASSWORD"), os.Getenv("RAMOS_VNC_PASSWORD")
	if password == "" || vncPassword == "" {
		t.Fatal("test credentials missing")
	}
	trust, err := NewTrust(filepath.Join(t.TempDir(), "trust.json"))
	if err != nil {
		t.Fatal(err)
	}
	manager := terminal.NewManager()
	service := NewService(trust, manager)
	defer manager.CloseAll()
	defer service.CloseAll()
	profiles := []connection.Input{
		realTestProfile(t, connection.SSH),
		realTestProfile(t, connection.SFTP),
		realTestProfile(t, connection.RDP),
		realTestProfile(t, connection.VNC),
		realTestProfile(t, connection.Telnet),
	}
	infos := make([]SessionInfo, len(profiles))
	errs := make([]error, len(profiles))
	var wg sync.WaitGroup
	for i, p := range profiles {
		wg.Add(1)
		go func(i int, p connection.Input) {
			defer wg.Done()
			c := Credentials{Password: password}
			if p.Protocol == connection.VNC {
				c.Password = vncPassword
			}
			if p.Protocol == connection.SSH || p.Protocol == connection.SFTP || p.Protocol == connection.RDP {
				identity, err := service.Probe("probe-"+p.ID, p)
				if err != nil {
					errs[i] = err
					return
				}
				c.Fingerprint = identity.Fingerprint
			}
			infos[i], errs[i] = service.Connect(ConnectRequest{RequestID: "connect-" + p.ID, Profile: p, Credentials: c, Cols: 100, Rows: 30})
		}(i, p)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("%s: %v", profiles[i].Protocol, err)
		}
	}
	unique := map[string]bool{}
	for _, info := range infos {
		if info.ID == "" || unique[info.ID] {
			t.Fatal("session identity collision")
		}
		unique[info.ID] = true
	}
	if _, err = service.ListFiles(infos[1].ID, ""); err != nil {
		t.Fatal(err)
	}
	if err = manager.Write(infos[0].ID, base64.StdEncoding.EncodeToString([]byte("printf 'mixed-%s\\n' ok\n"))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	for _, i := range []int{2, 3} {
		d, err := service.desktop(infos[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		received := false
		for ctx.Err() == nil {
			frame, err := d.frame(ctx, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(frame) > 0 {
				received = true
				break
			}
		}
		if !received {
			t.Fatal("mixed desktop frame timed out")
		}
	}
	if err = service.Close(infos[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err = service.ListFiles(infos[1].ID, ""); err != nil {
		t.Fatal("closing SSH interrupted independent SFTP:", err)
	}
	service.CloseAll()
	if retained, active := manager.Counts(); retained != 0 || active != 0 {
		t.Fatal("remote terminals retained after service shutdown", retained, active)
	}
	manager.CloseAll()
	if len(service.files) != 0 || len(service.desktops) != 0 {
		t.Fatal("sessions retained after shutdown")
	}
	t.Log("Five protocols opened concurrently; distinct sessions, desktop frames, SFTP isolation and shutdown passed")
}
