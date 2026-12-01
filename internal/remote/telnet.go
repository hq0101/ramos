package remote

import (
	"context"
	"github.com/cockroachdb/errors"
	"io"
	"net"
	"sync"
	"time"
	"ramos/internal/connection"
)

const (
	tnSE   = 240
	tnSB   = 250
	tnWILL = 251
	tnWONT = 252
	tnDO   = 253
	tnDONT = 254
	tnIAC  = 255
)

// Telnet is an interactive stream. Login prompts are rendered unchanged;
// credentials are never guessed, automatically injected, or logged.
type Telnet struct {
	conn           net.Conn
	mu             sync.Mutex
	write          sync.Mutex
	local, remote  [256]bool
	requested      [256]bool
	state, command byte
	sub, out       []byte
	cr             bool
	cols, rows     int
	done           chan struct{}
	once           sync.Once
	result         error
}

func OpenTelnet(ctx context.Context, p connection.Input, cols, rows int) (*Telnet, error) {
	if cols < 2 || cols > 500 || rows < 1 || rows > 300 {
		return nil, errors.New("Invalid terminal size")
	}
	c, err := (&net.Dialer{Timeout: 12 * time.Second}).DialContext(ctx, "tcp", Address(p))
	if err != nil {
		return nil, transportError(err)
	}
	t := &Telnet{conn: c, cols: cols, rows: rows, done: make(chan struct{})}
	t.requested[24], t.requested[31] = true, true
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	err = t.send([]byte{tnIAC, tnWILL, 24, tnIAC, tnWILL, 31})
	stop()
	if err != nil || ctx.Err() != nil {
		c.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return t, nil
}
func escapeTelnet(data []byte) []byte {
	out := make([]byte, 0, len(data))
	for _, b := range data {
		out = append(out, b)
		if b == tnIAC {
			out = append(out, b)
		}
	}
	return out
}
func (t *Telnet) send(b []byte) error {
	t.write.Lock()
	defer t.write.Unlock()
	_ = t.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	defer t.conn.SetWriteDeadline(time.Time{})
	for len(b) > 0 {
		n, err := t.conn.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func (t *Telnet) subneg(data []byte) error {
	return t.send(append(append([]byte{tnIAC, tnSB}, escapeTelnet(data)...), tnIAC, tnSE))
}
func (t *Telnet) window() error {
	return t.subneg([]byte{31, byte(t.cols >> 8), byte(t.cols), byte(t.rows >> 8), byte(t.rows)})
}
func (t *Telnet) option(command, option byte) error {
	switch command {
	case tnDO:
		if option != 0 && option != 3 && option != 24 && option != 31 {
			return t.send([]byte{tnIAC, tnWONT, option})
		}
		if t.local[option] {
			return nil
		}
		t.local[option] = true
		if !t.requested[option] {
			if err := t.send([]byte{tnIAC, tnWILL, option}); err != nil {
				return err
			}
		}
		t.requested[option] = false
		if option == 31 {
			return t.window()
		}
	case tnDONT:
		t.requested[option] = false
		if t.local[option] {
			t.local[option] = false
			return t.send([]byte{tnIAC, tnWONT, option})
		}
	case tnWILL:
		if option != 0 && option != 1 && option != 3 {
			return t.send([]byte{tnIAC, tnDONT, option})
		}
		if !t.remote[option] {
			t.remote[option] = true
			return t.send([]byte{tnIAC, tnDO, option})
		}
	case tnWONT:
		if t.remote[option] {
			t.remote[option] = false
			return t.send([]byte{tnIAC, tnDONT, option})
		}
	}
	return nil
}
func (t *Telnet) data(b byte) {
	if !t.remote[0] && t.cr && b == 0 {
		t.cr = false
		return
	}
	t.cr = !t.remote[0] && b == '\r'
	t.out = append(t.out, b)
}
func (t *Telnet) feed(b []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, c := range b {
		switch t.state {
		case 0:
			if c == tnIAC {
				t.state = 1
			} else {
				t.data(c)
			}
		case 1:
			switch c {
			case tnIAC:
				t.data(c)
				t.state = 0
			case tnDO, tnDONT, tnWILL, tnWONT:
				t.command = c
				t.state = 2
			case tnSB:
				t.sub = t.sub[:0]
				t.state = 3
			default:
				t.state = 0
			}
		case 2:
			t.state = 0
			if err := t.option(t.command, c); err != nil {
				return err
			}
		case 3:
			if c == tnIAC {
				t.state = 4
			} else {
				t.sub = append(t.sub, c)
			}
		case 4:
			if c == tnIAC {
				t.sub = append(t.sub, c)
				t.state = 3
			} else if c == tnSE {
				t.state = 0
				if len(t.sub) == 2 && t.sub[0] == 24 && t.sub[1] == 1 && t.local[24] {
					if err := t.subneg(append([]byte{24, 0}, []byte("xterm-256color")...)); err != nil {
						return err
					}
				}
				t.sub = t.sub[:0]
			} else {
				return errors.New("Invalid Telnet subnegotiation format")
			}
		}
		if len(t.sub) > 4096 {
			return errors.New("The Telnet subnegotiation is too long")
		}
	}
	return nil
}
func (t *Telnet) finish(err error) {
	t.once.Do(func() {
		if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
			t.result = err
		}
		close(t.done)
	})
}
func (t *Telnet) Read(b []byte) (int, error) {
	for len(t.out) == 0 {
		var input [4096]byte
		n, err := t.conn.Read(input[:])
		if n > 0 {
			if e := t.feed(input[:n]); e != nil {
				t.finish(e)
				return 0, e
			}
		}
		if err != nil {
			t.finish(err)
			if len(t.out) == 0 {
				return 0, err
			}
		}
	}
	n := copy(b, t.out)
	t.out = t.out[n:]
	return n, nil
}
func (t *Telnet) Write(b []byte) (int, error) {
	t.mu.Lock()
	binary := t.local[0]
	t.mu.Unlock()
	data := b
	if !binary {
		data = make([]byte, 0, len(b)*2)
		for _, c := range b {
			data = append(data, c)
			if c == '\r' {
				data = append(data, 0)
			}
		}
	}
	if err := t.send(escapeTelnet(data)); err != nil {
		return 0, err
	}
	return len(b), nil
}
func (t *Telnet) Resize(cols, rows int) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cols, t.rows = cols, rows
	if t.local[31] {
		return t.window()
	}
	return nil
}
func (t *Telnet) Wait() (int, error) {
	<-t.done
	if t.result != nil {
		return -1, t.result
	}
	return 0, nil
}
func (t *Telnet) Close() error { err := t.conn.Close(); t.finish(nil); return err }
