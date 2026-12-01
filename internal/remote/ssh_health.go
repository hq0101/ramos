package remote

import (
	"golang.org/x/crypto/ssh"
	"net"
	"time"
)

// Bound packet writes (including channel close) so shutdown cannot wait forever
// on a peer that stops reading. SSH serializes writes on the underlying wire.
type sshWire struct{ net.Conn }

func (c sshWire) Write(data []byte) (int, error) {
	_ = c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer c.SetWriteDeadline(time.Time{})
	return c.Conn.Write(data)
}

// A negative reply still proves the server is alive. No automatic reconnect or
// command replay is performed; closing the transport unblocks all its channels.
func monitorSSH(client *ssh.Client, interval, timeout time.Duration) <-chan struct{} {
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		done := make(chan struct{})
		go func() { _ = client.Wait(); close(done) }()
		tick := time.NewTicker(interval)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			reply := make(chan error, 1)
			go func() { _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); reply <- err }()
			timer := time.NewTimer(timeout)
			select {
			case <-done:
				timer.Stop()
				return
			case err := <-reply:
				timer.Stop()
				if err != nil {
					_ = client.Close()
					return
				}
			case <-timer.C:
				_ = client.Close()
				return
			}
		}
	}()
	return finished
}
