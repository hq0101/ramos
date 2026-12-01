package remote

import (
	"context"
	"testing"
	"time"

	"github.com/cockroachdb/errors"
)

func TestShutdownAfterPumpWaitsForPumpAndBoundsContext(t *testing.T) {
	done := make(chan struct{})
	called := make(chan time.Duration, 1)
	go func() {
		time.Sleep(40 * time.Millisecond)
		close(done)
	}()
	start := time.Now()
	err := shutdownAfterPump(done, func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Error("shutdown context has no deadline")
		}
		if remaining := time.Until(deadline); remaining > 2*time.Second || remaining < 1500*time.Millisecond {
			t.Errorf("shutdown budget = %v, want ~2s", remaining)
		}
		called <- time.Since(start)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if waited := <-called; waited < 35*time.Millisecond {
		t.Fatalf("shutdown ran after %v, before the pump exited", waited)
	}
}

func TestShutdownAfterPumpStalledPumpStillBounded(t *testing.T) {
	stalled := make(chan struct{})
	start := time.Now()
	err := shutdownAfterPump(stalled, func(ctx context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 450*time.Millisecond || elapsed > 1500*time.Millisecond {
		t.Fatalf("stalled-pump fallback took %v, want ~500ms", elapsed)
	}
}

func TestShutdownAfterPumpPropagatesFailure(t *testing.T) {
	done := make(chan struct{})
	close(done)
	sentinel := errors.New("shutdown denied path failed")
	if err := shutdownAfterPump(done, func(context.Context) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Fatalf("err = %v, want sentinel", err)
	}
}