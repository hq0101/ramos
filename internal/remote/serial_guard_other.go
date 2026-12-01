//go:build !windows

package remote

import "go.bug.st/serial"

// The Unix implementation keeps its descriptor immutable and coordinates
// pending readers with its own close signal and lock.
func protectSerialPort(port serial.Port) serialPort { return port }
