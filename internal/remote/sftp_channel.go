package remote

import (
	"golang.org/x/crypto/ssh"
	"io"
	"sync"
	"time"
)

type sftpChannel struct {
	ssh.Channel
	parent *ssh.Client
	ended  chan struct{}
	once   sync.Once
}

func newSFTPChannel(client *ssh.Client, channel ssh.Channel, requests <-chan *ssh.Request) *sftpChannel {
	c := &sftpChannel{Channel: channel, parent: client, ended: make(chan struct{})}
	go func() { defer close(c.ended); ssh.DiscardRequests(requests) }()
	go func() { _, _ = io.Copy(io.Discard, channel.Stderr()) }()
	return c
}

func (c *sftpChannel) Close() error {
	c.once.Do(func() {
		// A conforming server acknowledges channel-close and other SSH channels
		// survive. A broken peer cannot keep cancelled SFTP goroutines forever.
		go func() {
			timer := time.NewTimer(3 * time.Second)
			defer timer.Stop()
			select {
			case <-c.ended:
			case <-timer.C:
				_ = c.parent.Close()
			}
		}()
		_ = c.Channel.Close()
	})
	return nil
}
