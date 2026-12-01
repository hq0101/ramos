package remote

import (
	"io"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"go.bug.st/serial"
)

type abortableSerialPort interface {
	serialPort
	ResetInputBuffer() error
	ResetOutputBuffer() error
}

// go.bug.st/serial v1.8.0's Windows Close resets its handle field while Read and
// Write access it without the library mutex. Keep that field stable for the
// entire operation, including calls which abort overlapped I/O.
type windowsSerialGuard struct {
	port         abortableSerialPort
	gate         sync.RWMutex
	closing      chan struct{}
	closeOnce    sync.Once
	closeErr     error
	closeTimeout time.Duration
	failureMu    sync.Mutex
	abortFailure error
}

func protectSerialPort(port serial.Port) serialPort {
	return newWindowsSerialGuard(port, 2*time.Second)
}

func newWindowsSerialGuard(port abortableSerialPort, closeTimeout time.Duration) *windowsSerialGuard {
	return &windowsSerialGuard{port: port, closing: make(chan struct{}), closeTimeout: closeTimeout}
}

func (s *windowsSerialGuard) isClosing() bool {
	select {
	case <-s.closing:
		return true
	default:
		return false
	}
}

func (s *windowsSerialGuard) Read(data []byte) (int, error) {
	s.gate.RLock()
	defer s.gate.RUnlock()
	if s.isClosing() {
		return 0, io.ErrClosedPipe
	}
	return s.port.Read(data)
}

func (s *windowsSerialGuard) Write(data []byte) (int, error) {
	s.gate.RLock()
	defer s.gate.RUnlock()
	if s.isClosing() {
		return 0, io.ErrClosedPipe
	}
	return s.port.Write(data)
}

func (s *windowsSerialGuard) SetReadTimeout(timeout time.Duration) error {
	s.gate.RLock()
	defer s.gate.RUnlock()
	if s.isClosing() {
		return io.ErrClosedPipe
	}
	return s.port.SetReadTimeout(timeout)
}

func (s *windowsSerialGuard) cancellationFailure() error {
	s.failureMu.Lock()
	defer s.failureMu.Unlock()
	return s.abortFailure
}

func (s *windowsSerialGuard) release() error {
	start := time.Now()
	for {
		if s.gate.TryLock() {
			// The driver has no in-flight Read, Write or Reset operation here.
			err := s.port.Close()
			s.gate.Unlock()
			return errors.Join(s.cancellationFailure(), err)
		}
		s.gate.RLock()
		// Windows implements these as PurgeComm with RXABORT and TXABORT.
		// It cancels pending I/O without modifying the library's handle.
		err := errors.Join(s.port.ResetInputBuffer(), s.port.ResetOutputBuffer())
		s.gate.RUnlock()
		if err != nil {
			s.failureMu.Lock()
			if s.abortFailure == nil {
				s.abortFailure = errors.Wrap(err, "The serial driver failed to cancel pending I/O")
			}
			s.failureMu.Unlock()
		}
		// Retry cancellation: an operation may have passed isClosing just
		// before Close and submitted its I/O after the first PurgeComm call.
		delay := 10 * time.Millisecond
		if time.Since(start) >= s.closeTimeout {
			delay = 100 * time.Millisecond
		}
		time.Sleep(delay)
	}
}

func (s *windowsSerialGuard) Close() error {
	s.closeOnce.Do(func() {
		close(s.closing)
		result := make(chan error, 1)
		go func() { result <- s.release() }()
		timer := time.NewTimer(s.closeTimeout)
		defer timer.Stop()
		select {
		case s.closeErr = <-result:
		case <-timer.C:
			// Broken drivers cannot safely be force-closed while a library
			// operation still accesses the handle. Report the failure promptly;
			// the worker retains ownership and closes once the driver returns.
			s.closeErr = errors.Join(errors.New("The serial driver did not finish I/O in time; further input is blocked and device release is still waiting for the driver"), s.cancellationFailure())
		}
	})
	return s.closeErr
}
