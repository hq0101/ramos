//go:build windows || linux

package remote

import (
	"strings"

	"go.bug.st/serial/enumerator"
)

func serialPortDescriptions() map[string]string {
	result := make(map[string]string)
	// No active-probe filter: scanning must not open or reset an attached board.
	ports, err := enumerator.GetDetailedPortsList()
	if err != nil {
		return result
	}
	for _, port := range ports {
		if port == nil {
			continue
		}
		parts := []string{}
		if port.Product != "" {
			parts = append(parts, port.Product)
		}
		if port.IsUSB && port.VID != "" && port.PID != "" {
			parts = append(parts, "USB "+port.VID+":"+port.PID)
		}
		result[port.Name] = strings.Join(parts, " · ")
	}
	return result
}
