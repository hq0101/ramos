package preference

import "testing"

func TestDefaultsIncludeInteractionAndClipboardPolicies(t *testing.T) {
	v := Defaults()
	if !v.URLLinks || !v.VNCAutoClipboard || !v.RDPAutoClipboard {
		t.Fatal("auto-sync and url defaults must be on")
	}
	if v.DesktopKeys != "fullscreen" || v.DesktopResolution != "session" {
		t.Fatal("mstsc-parity defaults")
	}
	if err := v.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsUnknownPolicies(t *testing.T) {
	v := Defaults()
	v.DesktopKeys = "sometimes"
	if err := v.Validate(); err == nil {
		t.Fatal("unknown key policy accepted")
	}
	v = Defaults()
	v.DesktopResolution = "monitor"
	if err := v.Validate(); err == nil {
		t.Fatal("unknown resolution source accepted")
	}
}