package remote

import (
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This fake deliberately has the upstream library's unsynchronized handle
// field. Read/Write/Reset use it, Close mutates it, and -race verifies that the
// wrapper prevents those accesses from overlapping.
type serialGuardDriver struct {
	handle       int
	mu           sync.Mutex
	readAbort    chan struct{}
	writeAbort   chan struct{}
	readStarted  chan struct{}
	writeStarted chan struct{}
	firstPurge   chan struct{}
	closed       chan struct{}
	readOnce     sync.Once
	writeOnce    sync.Once
	purgeOnce    sync.Once
	closeCount   atomic.Int32
	purgeCount   atomic.Int32
	lateWrite    <-chan struct{}
	purgeErr     error
}

func newSerialGuardDriver() *serialGuardDriver {
	return &serialGuardDriver{handle: 7, readStarted: make(chan struct{}), writeStarted: make(chan struct{}), firstPurge: make(chan struct{}), closed: make(chan struct{})}
}

func (d *serialGuardDriver) Read([]byte) (int, error) {
	if d.handle != 7 {
		return 0, errors.New("Read used a closed handle")
	}
	d.mu.Lock()
	abort := make(chan struct{})
	d.readAbort = abort
	d.mu.Unlock()
	d.readOnce.Do(func() { close(d.readStarted) })
	<-abort
	if d.handle != 7 {
		return 0, errors.New("Close changed the handle during Read")
	}
	return 0, io.ErrClosedPipe
}

func (d *serialGuardDriver) Write([]byte) (int, error) {
	if d.handle != 7 {
		return 0, errors.New("Write used a closed handle")
	}
	d.writeOnce.Do(func() { close(d.writeStarted) })
	if d.lateWrite != nil {
		<-d.lateWrite
	}
	d.mu.Lock()
	abort := make(chan struct{})
	d.writeAbort = abort
	d.mu.Unlock()
	<-abort
	if d.handle != 7 {
		return 0, errors.New("Close changed the handle during Write")
	}
	return 0, io.ErrClosedPipe
}

func (d *serialGuardDriver) ResetInputBuffer() error {
	if d.handle != 7 {
		return errors.New("ResetInputBuffer used a closed handle")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.purgeErr != nil {
		return d.purgeErr
	}
	if d.readAbort != nil {
		close(d.readAbort)
		d.readAbort = nil
	}
	return nil
}

func (d *serialGuardDriver) ResetOutputBuffer() error {
	if d.handle != 7 {
		return errors.New("ResetOutputBuffer used a closed handle")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.purgeCount.Add(1)
	d.purgeOnce.Do(func() { close(d.firstPurge) })
	if d.purgeErr != nil {
		return d.purgeErr
	}
	if d.writeAbort != nil {
		close(d.writeAbort)
		d.writeAbort = nil
	}
	return nil
}

func (d *serialGuardDriver) SetReadTimeout(time.Duration) error {
	if d.handle != 7 {
		return errors.New("SetReadTimeout used a closed handle")
	}
	return nil
}

func (d *serialGuardDriver) Close() error {
	d.handle = 0
	if d.closeCount.Add(1) != 1 {
		return errors.New("driver closed twice")
	}
	close(d.closed)
	return nil
}

func (d *serialGuardDriver) finishPending() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.readAbort != nil {
		close(d.readAbort)
		d.readAbort = nil
	}
	if d.writeAbort != nil {
		close(d.writeAbort)
		d.writeAbort = nil
	}
}

func waitSerialSignal(t *testing.T, ch <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal(message)
	}
}

func TestSerialWindowsGuardClosesConcurrentReadWrite(t *testing.T) {
	for iteration := 0; iteration < 20; iteration++ {
		driver := newSerialGuardDriver()
		guard := newWindowsSerialGuard(driver, time.Second)
		errorsOut := make(chan error, 2)
		go func() { _, err := guard.Read(make([]byte, 10)); errorsOut <- err }()
		go func() { _, err := guard.Write([]byte("hello")); errorsOut <- err }()
		waitSerialSignal(t, driver.readStarted, "read did not start")
		waitSerialSignal(t, driver.writeStarted, "write did not start")
		if err := guard.Close(); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if err := <-errorsOut; !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("driver was not safely interrupted: %v", err)
			}
		}
		if err := guard.Close(); err != nil || driver.closeCount.Load() != 1 {
			t.Fatalf("close = %v; driver closed %d times", err, driver.closeCount.Load())
		}
		if _, err := guard.Read(make([]byte, 1)); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("Read after Close = %v", err)
		}
		if _, err := guard.Write([]byte("x")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("Write after Close = %v", err)
		}
		if err := guard.SetReadTimeout(time.Second); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("SetReadTimeout after Close = %v", err)
		}
	}
}

func TestSerialWindowsGuardCancelsWriteSubmittedAfterFirstPurge(t *testing.T) {
	driver := newSerialGuardDriver()
	submit := make(chan struct{})
	driver.lateWrite = submit
	guard := newWindowsSerialGuard(driver, time.Second)
	writeDone := make(chan error, 1)
	go func() { _, err := guard.Write([]byte("hello")); writeDone <- err }()
	waitSerialSignal(t, driver.writeStarted, "write did not enter the driver")
	closed := make(chan error, 1)
	go func() { closed <- guard.Close() }()
	waitSerialSignal(t, driver.firstPurge, "first cancellation was not attempted")
	close(submit) // I/O reaches the driver after the initial cancellation.
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("late write kept Close blocked")
	}
	if err := <-writeDone; !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write was not cancelled: %v", err)
	}
	if driver.purgeCount.Load() < 2 {
		t.Fatal("cancellation was not retried")
	}
}

func TestSerialWindowsGuardReportsUnresponsiveDriverAndCleansUpLater(t *testing.T) {
	driver := newSerialGuardDriver()
	driver.purgeErr = errors.New("driver refused cancellation")
	guard := newWindowsSerialGuard(driver, 30*time.Millisecond)
	process := &SerialProcess{port: guard, done: make(chan struct{})}
	readDone := make(chan struct{})
	go func() { _, _ = process.Read(make([]byte, 10)); close(readDone) }()
	waitSerialSignal(t, driver.readStarted, "read did not start")
	start := time.Now()
	err := process.Close()
	if err == nil || !strings.Contains(err.Error(), "driver refused cancellation") {
		t.Fatalf("missing actionable cleanup failure: %v", err)
	}
	if time.Since(start) >= time.Second {
		t.Fatal("unresponsive driver kept Close blocked")
	}
	if code, err := process.Wait(); code != -1 || err == nil {
		t.Fatalf("cleanup failure hidden from session state: %d, %v", code, err)
	}
	if driver.closeCount.Load() != 0 {
		t.Fatal("handle closed while driver still uses it")
	}
	driver.finishPending() // Driver eventually finishes independently of Purge.
	waitSerialSignal(t, readDone, "read did not eventually finish")
	waitSerialSignal(t, driver.closed, "late handle was not eventually closed")
}
