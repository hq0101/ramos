package apperror

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorRendersCodePrefix(t *testing.T) {
	e := New("connection_refused", "dial tcp 127.0.0.1:1: refused")
	if e.Error() != "connection_refused: dial tcp 127.0.0.1:1: refused" {
		t.Fatal(e.Error())
	}
	wrapped := Wrap("key_invalid", errors.New("ssh: no key found"))
	if wrapped.Error() != "key_invalid: ssh: no key found" {
		t.Fatal(wrapped.Error())
	}
	var target *Error
	if !errors.As(fmt.Errorf("outer: %w", wrapped), &target) || target.Code != "key_invalid" || target.Detail != "ssh: no key found" {
		t.Fatal("errors.As lost the apperror code or detail")
	}
}
