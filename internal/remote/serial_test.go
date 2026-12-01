package remote

import (
	"context"
	"errors"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.bug.st/serial"
	"ramos/internal/connection"
)

type serialReadResult struct {
	data []byte
	err  error
}

type fakeSerialPort struct {
	reads      chan serialReadResult
	closed     chan struct{}
	once       sync.Once
	closeCount atomic.Int32
	writes     []byte
	writeErr   error
	shortWrite bool
	timeout    time.Duration
	timeoutErr error
}

func newFakeSerialPort() *fakeSerialPort {
	return &fakeSerialPort{reads: make(chan serialReadResult, 4), closed: make(chan struct{})}
}

func (f *fakeSerialPort) Read(data []byte) (int, error) {
	select {
	case <-f.closed:
		return 0, io.ErrClosedPipe
	case read := <-f.reads:
		return copy(data, read.data), read.err
	}
}

func (f *fakeSerialPort) Write(data []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	f.writes = append(f.writes, data...)
	if f.shortWrite {
		return 0, nil
	}
	return len(data), nil
}

func (f *fakeSerialPort) Close() error {
	f.closeCount.Add(1)
	f.once.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeSerialPort) SetReadTimeout(timeout time.Duration) error {
	f.timeout = timeout
	return f.timeoutErr
}

func serialTestProfile() connection.Input {
	device := "/dev/ttyUSB0"
	if runtime.GOOS == "windows" {
		device = "COM7"
	}
	return connection.Input{Name: "Serial test", Protocol: connection.Serial, Serial: &connection.SerialOptions{Device: device, BaudRate: 115200, DataBits: 8, StopBits: "1", Parity: "none", FlowControl: "none"}}
}

func attachFakeSerial(t *testing.T, port *fakeSerialPort) *SerialProcess {
	t.Helper()
	process, err := openSerial(context.Background(), serialTestProfile(), func(string, *serial.Mode) (serialPort, error) { return port, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = process.Close() })
	return process
}

func TestSerialConfigurationAndByteStream(t *testing.T) {
	port := newFakeSerialPort()
	var captured serial.Mode
	process, err := openSerial(context.Background(), serialTestProfile(), func(name string, mode *serial.Mode) (serialPort, error) {
		if name != serialTestProfile().Serial.Device {
			t.Errorf("device = %q", name)
		}
		captured = *mode
		return port, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Close()
	if captured.BaudRate != 115200 || captured.DataBits != 8 || captured.Parity != serial.NoParity || captured.StopBits != serial.OneStopBit {
		t.Fatalf("wrong mode: %+v", captured)
	}
	if port.timeout != 200*time.Millisecond {
		t.Fatalf("read timeout = %v", port.timeout)
	}
	// Timeouts are not EOF, and terminal/control bytes remain unchanged.
	port.reads <- serialReadResult{}
	port.reads <- serialReadResult{data: []byte("\x1b[31mready\r\n")}
	buffer := make([]byte, 64)
	n, err := process.Read(buffer)
	if err != nil || string(buffer[:n]) != "\x1b[31mready\r\n" {
		t.Fatalf("Read = %q, %v", buffer[:n], err)
	}
	if _, err = process.Write([]byte("show version\r")); err != nil || string(port.writes) != "show version\r" {
		t.Fatalf("Write = %q, %v", port.writes, err)
	}
	if err = process.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
}

func TestSerialCloseReleasesReadAndWait(t *testing.T) {
	port := newFakeSerialPort()
	process := attachFakeSerial(t, port)
	readDone := make(chan error, 1)
	go func() { _, err := process.Read(make([]byte, 32)); readDone <- err }()
	if err := process.Close(); err != nil {
		t.Fatal(err)
	}
	if err := process.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-readDone:
		if err == nil {
			t.Fatal("read did not end")
		}
	case <-time.After(time.Second):
		t.Fatal("read still blocked after Close")
	}
	if code, err := process.Wait(); code != 0 || err != nil {
		t.Fatalf("Wait = %d, %v", code, err)
	}
	if _, err := process.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write after Close = %v", err)
	}
	if port.closeCount.Load() != 1 {
		t.Fatalf("closed %d times", port.closeCount.Load())
	}
}

func TestSerialRemovalEndsSession(t *testing.T) {
	port := newFakeSerialPort()
	process := attachFakeSerial(t, port)
	removed := errors.New("device removed")
	port.reads <- serialReadResult{err: removed}
	if _, err := process.Read(make([]byte, 32)); !errors.Is(err, removed) {
		t.Fatalf("Read = %v", err)
	}
	if code, err := process.Wait(); code != -1 || !errors.Is(err, removed) {
		t.Fatalf("Wait = %d, %v", code, err)
	}
	if port.closeCount.Load() != 1 {
		t.Fatal("device handle was not released")
	}
}

func TestSerialWriteFailureEndsSession(t *testing.T) {
	for _, short := range []bool{false, true} {
		t.Run(map[bool]string{false: "error", true: "short write"}[short], func(t *testing.T) {
			port := newFakeSerialPort()
			port.shortWrite = short
			if !short {
				port.writeErr = io.ErrClosedPipe
			}
			process := attachFakeSerial(t, port)
			if _, err := process.Write([]byte("hello")); err == nil {
				t.Fatal("write failure ignored")
			}
			if code, err := process.Wait(); code != -1 || err == nil {
				t.Fatalf("Wait = %d, %v", code, err)
			}
		})
	}
}

func TestSerialCancelledOpenClosesLateDevice(t *testing.T) {
	port := newFakeSerialPort()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	opening, release := make(chan struct{}), make(chan struct{})
	result := make(chan error, 1)
	go func() {
		_, err := openSerial(ctx, serialTestProfile(), func(string, *serial.Mode) (serialPort, error) {
			close(opening)
			<-release
			return port, nil
		})
		result <- err
	}()
	<-opening
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Open = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled Open remained blocked")
	}
	close(release)
	select {
	case <-port.closed:
	case <-time.After(time.Second):
		t.Fatal("late-opened device leaked")
	}
}

func TestSerialRejectedSettingsNeverOpenDevice(t *testing.T) {
	for _, field := range []string{"flow", "protocol", "parity", "stop"} {
		t.Run(field, func(t *testing.T) {
			profile := serialTestProfile()
			switch field {
			case "flow":
				profile.Serial.FlowControl = "rtscts"
			case "protocol":
				profile.Protocol = connection.SSH
			case "parity":
				profile.Serial.Parity = "invalid"
			case "stop":
				profile.Serial.StopBits = "3"
			}
			var opened atomic.Bool
			_, err := openSerial(context.Background(), profile, func(string, *serial.Mode) (serialPort, error) {
				opened.Store(true)
				return newFakeSerialPort(), nil
			})
			if err == nil || opened.Load() {
				t.Fatalf("invalid settings used: error=%v opened=%v", err, opened.Load())
			}
		})
	}
}

func TestSerialSetupErrorClosesHandle(t *testing.T) {
	port := newFakeSerialPort()
	port.timeoutErr = errors.New("cannot set read timeout")
	_, err := openSerial(context.Background(), serialTestProfile(), func(string, *serial.Mode) (serialPort, error) { return port, nil })
	if err == nil || port.closeCount.Load() != 1 {
		t.Fatalf("setup error = %v, closes=%d", err, port.closeCount.Load())
	}
}
