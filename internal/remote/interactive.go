package remote

import (
	"context"
	"sync"
	"time"

	"github.com/cockroachdb/errors"
	"ramos/internal/apperror"
)

// InteractiveQuestion is one server prompt. Echo=false marks a secret answer
// (OTP/password): the UI masks it and it is never persisted.
type InteractiveQuestion struct {
	Text string `json:"text"`
	Echo bool   `json:"echo"`
}
type InteractiveChallenge struct {
	Name        string                `json:"name"`
	Instruction string                `json:"instruction"`
	Questions   []InteractiveQuestion `json:"questions"`
}

var challengeTimeout = 90 * time.Second

type interactiveResult struct {
	answers []string
	err     error
}
type interactivePrompt struct {
	challenge InteractiveChallenge
	result    chan interactiveResult
}

// interactiveBroker bridges the blocking SSH keyboard-interactive callback and
// the pull-based UI: the callback parks a prompt, the frontend polls it and
// delivers answers through RespondChallenge. One prompt per request at a time;
// multi-round challenges simply park the next prompt after each answer.
type interactiveBroker struct {
	mu      sync.Mutex
	pending *interactivePrompt
}

func (b *interactiveBroker) ask(ctx context.Context, extend func(time.Time), ch InteractiveChallenge) ([]string, error) {
	// RFC 4256 3.3: a challenge with no questions is an informational banner.
	if len(ch.Questions) == 0 {
		return []string{}, nil
	}
	p := &interactivePrompt{challenge: ch, result: make(chan interactiveResult, 1)}
	b.mu.Lock()
	b.pending = p
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		if b.pending == p {
			b.pending = nil
		}
		b.mu.Unlock()
	}()
	// The transport deadline must outlive the user's answer window; the next
	// round or the post-auth clear resets it again.
	extend(time.Now().Add(challengeTimeout + 10*time.Second))
	select {
	case r := <-p.result:
		return r.answers, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(challengeTimeout):
		return nil, apperror.New("challenge_timeout", "Timed out waiting for the verification answer; reconnect and try again")
	}
}

func (b *interactiveBroker) current() *InteractiveChallenge {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil {
		return nil
	}
	ch := b.pending.challenge
	return &ch
}

func (b *interactiveBroker) respond(answers []string) error {
	b.mu.Lock()
	p := b.pending
	if p == nil {
		b.mu.Unlock()
		return errors.New("No verification prompt is pending")
	}
	if len(answers) != len(p.challenge.Questions) {
		b.mu.Unlock()
		return errors.New("The number of answers does not match the verification prompt")
	}
	b.pending = nil
	b.mu.Unlock()
	p.result <- interactiveResult{answers: answers}
	return nil
}