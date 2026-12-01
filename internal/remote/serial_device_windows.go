package remote

import (
	"strings"

	"github.com/cockroachdb/errors"
)

func validateSerialDevice(device string) error {
	device = strings.TrimPrefix(strings.ToUpper(device), `\\.\`)
	if !strings.HasPrefix(device, "COM") || len(device) <= 3 {
		return errors.New("Windows serial devices must be COM ports")
	}
	for _, digit := range device[3:] {
		if digit < '0' || digit > '9' {
			return errors.New("Windows serial devices must be COM ports")
		}
	}
	return nil
}
