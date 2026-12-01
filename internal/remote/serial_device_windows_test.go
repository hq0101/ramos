package remote

import "testing"

func TestSerialWindowsRejectsNonPortDevices(t *testing.T) {
	for _, device := range []string{`C:\Users\file`, "/dev/ttyUSB0", `\\.\PhysicalDrive0`, "COM7/file", "COM"} {
		if err := validateSerialDevice(device); err == nil {
			t.Fatalf("non-port path accepted: %q", device)
		}
	}
	for _, device := range []string{"COM1", "com25", `\\.\COM1024`} {
		if err := validateSerialDevice(device); err != nil {
			t.Fatalf("COM path rejected: %q: %v", device, err)
		}
	}
}
