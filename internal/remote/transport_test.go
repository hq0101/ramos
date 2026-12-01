package remote

import (
	"context"
	"errors"
	"io"
	"testing"

	"ramos/internal/apperror"
)

func TestTransportErrorClassifiesPeerEOF(t *testing.T) {
	for _, err := range []error{io.EOF, errors.New("ssh: handshake failed: EOF"), errors.New("read frame: unexpected EOF")} {
		var ae *apperror.Error
		if !errors.As(transportError(err), &ae) || ae.Code != "connection_eof" {
			t.Fatalf("%v classified as %v", err, transportError(err))
		}
	}
	var ae *apperror.Error
	if !errors.As(transportError(errors.New("dial tcp 127.0.0.1:1: connectex: No connection could be made because the target machine actively refused it.")), &ae) || ae.Code != "connection_refused" {
		t.Fatal("refused classification changed")
	}
	if transportError(context.DeadlineExceeded) != context.DeadlineExceeded {
		t.Fatal("deadline must stay unwrapped for timeout handling")
	}
}
