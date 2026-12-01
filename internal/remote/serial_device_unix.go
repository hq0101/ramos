//go:build !windows

package remote

import (
	"os"

	"github.com/cockroachdb/errors"
	"ramos/internal/apperror"
)

func validateSerialDevice(device string) error {
	info, err := os.Stat(device)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return apperror.Wrap("permission_denied", err)
		}
		return errors.Wrap(err, "The serial device is not accessible")
	}
	if info.Mode()&os.ModeCharDevice == 0 {
		return errors.New("The serial path must point to a character device, not a regular file or directory")
	}
	return nil
}
