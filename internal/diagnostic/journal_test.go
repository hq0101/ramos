package diagnostic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"ramos/internal/apperror"
)

func TestNoSensitivePayloadCanReachJournal(t *testing.T) {
	j := New()
	secret := "password=fixture-secret PRIVATE KEY /home/alice/private 192.0.2.99 clipboard-content"
	j.Record("connect", secret, secret, errors.New(secret), time.Second)
	j.Record(secret, "SSH", secret, nil, 0)
	j.Record("probe", "SSH", secret, fmt.Errorf("%s: %w", secret, context.DeadlineExceeded), 0)
	s := j.Snapshot()
	data, _ := json.Marshal(s)
	for _, word := range strings.Fields(secret) {
		if strings.Contains(string(data), word) {
			t.Fatalf("sensitive field leaked: %q", word)
		}
	}
	if len(s.Events) != 2 || s.Events[0].Protocol != "App" || s.Events[0].Code != "key_invalid" || s.Events[1].Code != "timeout" {
		t.Fatal(s)
	}
	if s.Events[0].Reference == "" || s.Events[0].Reference != s.Events[1].Reference {
		t.Fatal("correlation was lost")
	}
	other := New()
	other.Record("probe", "SSH", secret, nil, 0)
	if other.Snapshot().Events[0].Reference == s.Events[0].Reference {
		t.Fatal("references should change on restart")
	}
}

func TestBoundedConcurrentJournalAndSnapshotIsolation(t *testing.T) {
	j := New()
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 150 {
				j.Record("connect", "SSH", "test", nil, time.Millisecond)
			}
		}()
	}
	wg.Wait()
	s := j.Snapshot()
	if len(s.Events) != Capacity || s.Dropped != 700 {
		t.Fatal(len(s.Events), s.Dropped)
	}
	for i, e := range s.Events {
		if e.Sequence != uint64(701+i) {
			t.Fatal("events out of order")
		}
	}
	s.Events[0].Message = "mutated"
	if j.Snapshot().Events[0].Message == "mutated" {
		t.Fatal("snapshot aliases live storage")
	}
}

func TestErrorCategories(t *testing.T) {
	for _, tt := range []struct {
		err  error
		code string
	}{
		{nil, "ok"}, {context.Canceled, "cancelled"}, {context.DeadlineExceeded, "timeout"}, {io.EOF, "connection_closed"}, {net.ErrClosed, "connection_closed"},
		{errors.New("ssh: unable to authenticate"), "authentication_failed"}, {apperror.New("identity_rejected", "host fingerprint mismatch"), "identity_rejected"},
		{errors.New("dial: connection refused"), "connection_refused"},
	} {
		if code, _ := classify(tt.err); code != tt.code {
			t.Fatal(tt, code)
		}
	}
}

func TestClassifyPrefersAppErrorCode(t *testing.T) {
	for _, tt := range []struct {
		code string
		want string
	}{
		{"authentication_failed", "authentication_failed"},
		{"connection_refused", "connection_refused"},
		{"connection_timeout", "timeout"},
		{"connection_closed", "connection_closed"},
		{"identity_rejected", "identity_rejected"},
		{"fingerprint_required", "identity_rejected"},
		{"key_invalid", "key_invalid"},
		{"permission_denied", "permission_denied"},
		{"credential_unavailable", "operation_failed"},
	} {
		err := fmt.Errorf("wrapped: %w", apperror.New(tt.code, "detail"))
		if code, _ := classify(err); code != tt.want {
			t.Fatal(tt.code, code)
		}
	}
	if code, message := classify(apperror.New("connection_timeout", "detail")); code != "timeout" || message != "Timed out waiting for a response; check the network or service" {
		t.Fatal(code, message)
	}
	j := New()
	j.Record("connect", "SSH", "ref", context.Canceled, 0)
	if e := j.Snapshot().Events[0]; e.Code != "cancelled" || e.Message != "Cancelled" {
		t.Fatal(e)
	}
}
