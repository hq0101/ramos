//go:build !windows && !linux

package remote

// The macOS detailed USB enumerator requires CGO/IOKit. Basic serial device
// enumeration remains available through serial.GetPortsList without CGO.
func serialPortDescriptions() map[string]string { return nil }
