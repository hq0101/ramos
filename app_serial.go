package main

import "ramos/internal/remote"

// ListSerialPorts only enumerates available devices; it never opens a port.
func (a *App) ListSerialPorts() ([]remote.SerialPortInfo, error) {
	return remote.ListSerialPorts()
}
