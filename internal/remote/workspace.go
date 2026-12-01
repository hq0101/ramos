package remote

import (
	"context"
	"github.com/cockroachdb/errors"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"time"
)

func (s *Service) HasActive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) > 0 {
		return true
	}
	for _, d := range s.desktops {
		d.mu.Lock()
		active := !d.ended
		d.mu.Unlock()
		if active {
			return true
		}
	}
	for _, f := range s.files {
		if f.Status().Connected {
			return true
		}
	}
	return false
}

// OpenSessionFiles adds a subsystem to an already authenticated SSH connection.
// It never copies credentials into the frontend or starts another SSH login.
func (s *Service) OpenSessionFiles(id string) (err error) {
	started := time.Now()
	defer func() { s.journal.Record("files", "SFTP", id, err, time.Since(started)) }()
	ctx, done, err := s.operation("files-" + id)
	if err != nil {
		return err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	s.mu.Lock()
	old := s.files[id]
	if old != nil && old.Status().Connected {
		s.mu.Unlock()
		return nil
	}
	delete(s.files, id)
	client := s.sshClients[id]
	s.mu.Unlock()
	// Closing a subsystem must never hold the service-wide lock.
	if old != nil {
		_ = old.Close()
	}
	if client == nil {
		return errors.New("The SSH session is closed; reconnect")
	}
	sc, err := openSFTPContext(ctx, client)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = sc.Close() })
	home, err := sc.Getwd()
	stop()
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = sc.Close()
		return err
	}
	f := &Files{client: sc, ssh: client, jobs: map[string]*transferJob{}, home: home}
	f.watch()
	s.mu.Lock()
	if s.closed || ctx.Err() != nil || s.sshClients[id] != client {
		s.mu.Unlock()
		_ = f.Close()
		return errors.New("The SSH session is closed or the file panel was cancelled")
	}
	s.files[id] = f
	s.mu.Unlock()
	s.observeFiles(id, f)
	return nil
}

// Opening an SSH channel has no cancellable API. If the peer never acknowledges
// that channel, close the transport; once a channel exists, cancel only that
// subsystem, with a fallback for peers that also ignore SSH channel-close.
func openSFTPContext(ctx context.Context, client *ssh.Client) (*sftp.Client, error) {
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	channel, requests, err := client.OpenChannel("session", nil)
	stop()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	owned := newSFTPChannel(client, channel, requests)
	stop = context.AfterFunc(ctx, func() { _ = owned.Close() })
	defer stop()
	if ctx.Err() != nil {
		_ = owned.Close()
		return nil, ctx.Err()
	}
	ok, err := channel.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"}))
	if err == nil && !ok {
		err = errors.New("The server does not provide the SFTP subsystem")
	}
	var sc *sftp.Client
	if err == nil {
		sc, err = sftp.NewClientPipe(owned, owned)
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		_ = owned.Close()
		return nil, err
	}
	return sc, nil
}

func (s *Service) FileStatus(id string) (FileStatus, error) {
	f, err := s.file(id)
	if err != nil {
		return FileStatus{}, err
	}
	return f.Status(), nil
}
func (s *Service) FileOperation(id, action, dir, name, target string) error {
	f, err := s.file(id)
	if err != nil {
		return err
	}
	return f.Operation(action, dir, name, target)
}
