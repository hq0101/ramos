package remote

import (
	"context"
	"io"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"go.bug.st/serial"
	"ramos/internal/apperror"
	"ramos/internal/connection"
	"ramos/internal/terminal"
)

type SerialPortInfo struct {
	Device      string `json:"device"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ListSerialPorts enumerates ports without opening them or actively probing USB
// devices. Unavailable USB metadata must not hide an otherwise usable port.
func ListSerialPorts() ([]SerialPortInfo, error) {
	names, err := serial.GetPortsList()
	if err != nil {
		return nil, errors.Wrap(err, "Cannot read the serial port list")
	}
	metadata := serialPortDescriptions()
	ports := make([]SerialPortInfo, 0, len(names))
	for _, name := range names {
		ports = append(ports, SerialPortInfo{Device: name, Name: name, Description: metadata[name]})
	}
	sort.Slice(ports, func(i, j int) bool { return ports[i].Device < ports[j].Device })
	return ports, nil
}

// A narrow driver boundary permits deterministic lifecycle tests without
// opening a physical serial device.
type serialPort interface {
	io.ReadWriteCloser
	SetReadTimeout(time.Duration) error
}

type serialOpener func(string, *serial.Mode) (serialPort, error)

type SerialProcess struct {
	port   serialPort
	done   chan struct{}
	once   sync.Once
	result error
	close  error
	write  sync.Mutex
}

var _ terminal.Process = (*SerialProcess)(nil)

func OpenSerial(ctx context.Context, profile connection.Input) (*SerialProcess, error) {
	return openSerial(ctx, profile, func(device string, mode *serial.Mode) (serialPort, error) {
		if err := validateSerialDevice(device); err != nil {
			return nil, err
		}
		port, err := serial.Open(device, mode)
		if err != nil {
			return nil, err
		}
		return protectSerialPort(port), nil
	})
}

func openSerial(ctx context.Context, profile connection.Input, open serialOpener) (*SerialProcess, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if profile.Protocol != connection.Serial {
		return nil, errors.New("This connection is not a serial session")
	}
	profile, err := connection.Normalize(profile)
	if err != nil {
		return nil, err
	}
	mode, err := serialMode(profile.Serial)
	if err != nil {
		return nil, err
	}
	type result struct {
		port serialPort
		err  error
	}
	opened := make(chan result)
	// The OS open operation has no context API. If cancellation wins, the
	// worker closes any subsequently opened handle instead of publishing it.
	go func() {
		port, err := open(profile.Serial.Device, mode)
		if err == nil {
			err = port.SetReadTimeout(200 * time.Millisecond)
		}
		if err != nil && port != nil {
			_ = port.Close()
			port = nil
		}
		select {
		case opened <- result{port, err}:
		case <-ctx.Done():
			if port != nil {
				_ = port.Close()
			}
		}
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case value := <-opened:
		if err := ctx.Err(); err != nil {
			if value.port != nil {
				_ = value.port.Close()
			}
			return nil, err
		}
		if value.err != nil {
			if errors.Is(value.err, os.ErrPermission) {
				return nil, apperror.Wrap("permission_denied", value.err)
			}
			return nil, errors.Wrap(value.err, "Opening the serial port failed; check the device, permissions, and whether another program is using it")
		}
		return &SerialProcess{port: value.port, done: make(chan struct{})}, nil
	}
}

func serialMode(options *connection.SerialOptions) (*serial.Mode, error) {
	if options == nil {
		return nil, errors.New("Configure the serial device and parameters")
	}
	if options.FlowControl != "" && options.FlowControl != "none" {
		return nil, errors.New("The current serial adapter only supports no flow control")
	}
	parities := map[string]serial.Parity{"none": serial.NoParity, "odd": serial.OddParity, "even": serial.EvenParity, "mark": serial.MarkParity, "space": serial.SpaceParity}
	parity, ok := parities[strings.ToLower(options.Parity)]
	if !ok {
		return nil, errors.New("Invalid serial parity")
	}
	stops := map[string]serial.StopBits{"1": serial.OneStopBit, "1.5": serial.OnePointFiveStopBits, "2": serial.TwoStopBits}
	stopBits, ok := stops[options.StopBits]
	if !ok {
		return nil, errors.New("Invalid serial stop bits")
	}
	return &serial.Mode{BaudRate: options.BaudRate, DataBits: options.DataBits, Parity: parity, StopBits: stopBits}, nil
}

func (s *SerialProcess) Read(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	for {
		select {
		case <-s.done:
			return 0, io.EOF
		default:
		}
		n, err := s.port.Read(data)
		if err != nil {
			s.finish(errors.Wrap(err, "Serial read failed or the device disconnected"))
			return n, err
		}
		if n > 0 {
			return n, nil
		}
		// A timed-out read is (0, nil), not a disconnected device.
	}
}

func (s *SerialProcess) Write(data []byte) (int, error) {
	s.write.Lock()
	defer s.write.Unlock()
	select {
	case <-s.done:
		return 0, io.ErrClosedPipe
	default:
	}
	n, err := s.port.Write(data)
	if err == nil && n == 0 && len(data) > 0 {
		err = io.ErrShortWrite
	}
	if err != nil {
		s.finish(errors.Wrap(err, "Serial write failed or the device disconnected"))
	}
	return n, err
}

// Serial has no terminal-size negotiation; resizing only changes the renderer.
func (s *SerialProcess) Resize(int, int) error { return nil }

func (s *SerialProcess) finish(err error) {
	s.once.Do(func() {
		s.result = err
		s.close = s.port.Close()
		if s.result == nil && s.close != nil {
			s.result = errors.Wrap(s.close, "Closing the serial port failed")
		}
		close(s.done)
	})
}

func (s *SerialProcess) Wait() (int, error) {
	<-s.done
	if s.result != nil {
		return -1, s.result
	}
	return 0, nil
}

func (s *SerialProcess) Close() error {
	s.finish(nil)
	return s.close
}
