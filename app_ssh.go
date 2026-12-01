package main

import (
	"context"
	"github.com/cockroachdb/errors"
	"ramos/internal/connection"
	"ramos/internal/remote"
)

// jumpProfiles returns outermost first. Caller holds a.mu; no credentials are
// included in saved profiles or returned to the webview.
func (a *App) jumpProfiles(p connection.Input) ([]connection.Input, error) {
	if p.Protocol != connection.SSH && p.Protocol != connection.SFTP {
		return nil, nil
	}
	profiles := []connection.Input{}
	seen := map[string]bool{}
	if p.ID != "" {
		seen[p.ID] = true
	}
	for id := p.JumpProfileID; id != ""; {
		if seen[id] {
			return nil, errors.New("The jump configuration contains a cycle")
		}
		if len(profiles) >= 4 {
			return nil, errors.New("At most 4 SSH jump hops are supported")
		}
		seen[id] = true
		hop, _, err := a.store.GetWithCredential(context.Background(), id)
		if err != nil {
			return nil, errors.New("The jump session does not exist; select it again")
		}
		if hop.Protocol != connection.SSH {
			return nil, errors.New("A jump must be a saved SSH session")
		}
		profiles = append(profiles, hop.Input)
		id = hop.JumpProfileID
	}
	for i, j := 0, len(profiles)-1; i < j; i, j = i+1, j-1 {
		profiles[i], profiles[j] = profiles[j], profiles[i]
	}
	return profiles, nil
}

func (a *App) resolveJumps(p connection.Input, s *remote.Service) ([]remote.SSHJump, error) {
	return a.resolveJumpsContext(context.Background(), p, s)
}
func (a *App) resolveJumpsContext(ctx context.Context, p connection.Input, s *remote.Service) ([]remote.SSHJump, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.JumpProfileID == "" {
		return nil, nil
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return nil, err
	}
	profiles, err := a.jumpProfiles(p)
	if err != nil {
		return nil, err
	}
	jumps := make([]remote.SSHJump, 0, len(profiles))
	for _, hop := range profiles {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		secret, err := a.credentials.Resolve(ctx, hop)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			return nil, errors.Newf("Configure credentials for jump '%s' first: %v", hop.Name, err)
		}
		fingerprint := s.TrustedSSH(hop)
		if fingerprint == "" {
			return nil, errors.Newf("Connect to jump '%s' first, then verify and remember its server identity", hop.Name)
		}
		hop.Tunnels = nil
		hop.JumpProfileID = ""
		jumps = append(jumps, remote.SSHJump{Profile: hop, Credentials: remote.Credentials{Password: secret.Password, PrivateKey: secret.PrivateKey, Passphrase: secret.Passphrase, Fingerprint: fingerprint}})
	}
	return jumps, nil
}
