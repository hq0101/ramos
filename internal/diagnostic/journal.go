// Package diagnostic records only a fixed vocabulary, never application payloads.
// The bounded journal belongs to this process and is written only on explicit export.
package diagnostic

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"ramos/internal/apperror"
)

const Capacity = 500

type Event struct {
	Sequence   uint64 `json:"sequence"`
	Time       string `json:"time"`
	Operation  string `json:"operation"`
	Protocol   string `json:"protocol"`
	Reference  string `json:"reference"`
	Result     string `json:"result"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	DurationMS int64  `json:"durationMS"`
}

type Snapshot struct {
	StartedAt string  `json:"startedAt"`
	Capacity  int     `json:"capacity"`
	Dropped   uint64  `json:"dropped"`
	Events    []Event `json:"events"`
}

type Journal struct {
	mu        sync.Mutex
	salt      [32]byte
	anonymous bool
	started   time.Time
	sequence  uint64
	events    []Event
}

func New() *Journal {
	j := &Journal{started: time.Now(), events: make([]Event, 0, Capacity)}
	_, err := rand.Read(j.salt[:])
	j.anonymous = err == nil
	return j
}

// Record deliberately accepts no message, address, path, credential, or payload.
// Even errors and caller-controlled identifiers are reduced before storage.
func (j *Journal) Record(operation, protocol, reference string, err error, elapsed time.Duration) {
	if j == nil {
		return
	}
	switch operation {
	case "startup", "probe", "connect", "cancel", "close", "ended", "files", "transfer", "shutdown", "identity-once", "identity-replace":
	default:
		return
	}
	switch protocol {
	case "SSH", "SFTP", "RDP", "VNC", "Telnet", "Serial", "FTP", "FTPS", "Local", "App":
	default:
		protocol = "App"
	}
	alias := ""
	if reference != "" && j.anonymous {
		mac := hmac.New(sha256.New, j.salt[:])
		_, _ = mac.Write([]byte(reference))
		alias = hex.EncodeToString(mac.Sum(nil)[:6])
	}
	code, message := classify(err)
	result := "success"
	if err != nil {
		result = "failed"
	}
	if errors.Is(err, context.Canceled) || operation == "cancel" {
		result, code, message = "cancelled", "cancelled", "Cancelled"
	}
	if elapsed < 0 {
		elapsed = 0
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.sequence++
	e := Event{j.sequence, time.Now().Format(time.RFC3339Nano), operation, protocol, alias, result, code, message, elapsed.Milliseconds()}
	if len(j.events) == Capacity {
		copy(j.events, j.events[1:])
		j.events[len(j.events)-1] = e
	} else {
		j.events = append(j.events, e)
	}
}

func (j *Journal) Snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	events := append([]Event{}, j.events...)
	return Snapshot{j.started.Format(time.RFC3339Nano), Capacity, j.sequence - uint64(len(events)), events}
}

func classify(err error) (string, string) {
	if err == nil {
		return "ok", "Operation completed"
	}
	var ae *apperror.Error
	if errors.As(err, &ae) {
		switch ae.Code {
		case "authentication_failed":
			return "authentication_failed", "Authentication failed; check the account or credentials"
		case "connection_refused":
			return "connection_refused", "Connection refused; check the port and service"
		case "connection_eof":
			return "connection_eof", "Remote closed the connection without responding; host may be off or service down"
		case "connection_timeout":
			return "timeout", "Timed out waiting for a response; check the network or service"
		case "connection_closed":
			return "connection_closed", "Connection ended"
		case "identity_rejected", "fingerprint_required":
			return "identity_rejected", "Server identity verification failed; verify the fingerprint"
		case "key_invalid":
			return "key_invalid", "Private key format or passphrase is invalid"
		case "permission_denied":
			return "permission_denied", "Permission denied"
		case "credential_unavailable":
			return "operation_failed", "Operation did not complete; see the session for details"
		}
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled", "Cancelled"
	}
	var n net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &n) && n.Timeout()) {
		return "timeout", "Timed out waiting for a response; check the network or service"
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, net.ErrClosed) {
		return "connection_closed", "Connection ended"
	}
	if errors.Is(err, os.ErrPermission) {
		return "permission_denied", "Permission denied"
	}
	// Text is inspected only to choose a fixed category; it never reaches the journal.
	text := strings.ToLower(err.Error())
	switch {
	case strings.Contains(text, "certificate"):
		return "identity_rejected", "Server identity verification failed; verify the fingerprint"
	case strings.Contains(text, "unable to authenticate"), strings.Contains(text, "authentication failed"):
		return "authentication_failed", "Authentication failed; check the account or credentials"
	case strings.Contains(text, "private key"):
		return "key_invalid", "Private key format or passphrase is invalid"
	case strings.Contains(text, "connection refused"), strings.Contains(text, "actively refused"):
		return "connection_refused", "Connection refused; check the port and service"
	case strings.Contains(text, "connection reset"), strings.Contains(text, "forcibly closed"):
		return "connection_reset", "Connection interrupted; check the network or remote state"
	default:
		return "operation_failed", "Operation did not complete; see the session for details"
	}
}
