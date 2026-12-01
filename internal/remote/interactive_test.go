package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/cockroachdb/errors"
	"golang.org/x/crypto/ssh"
	"ramos/internal/apperror"
	"ramos/internal/connection"
)

func startAuthTestServer(t *testing.T, configure func(*ssh.ServerConfig)) (connection.Input, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	config := &ssh.ServerConfig{}
	config.AddHostKey(signer)
	configure(config)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				srv, chans, reqs, err := ssh.NewServerConn(c, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					ch.Reject(ssh.UnknownChannelType, "auth test server")
				}
				srv.Close()
			}(conn)
		}
	}()
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	n, _ := strconv.Atoi(port)
	return connection.Input{Name: "auth-fixture", Protocol: connection.SSH, Host: host, Port: n, Username: "tester"}, ssh.FingerprintSHA256(signer.PublicKey())
}

func testPrivateKeyPEM(t *testing.T) string {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func challengeCredentials(ctx context.Context, broker *interactiveBroker, fp string) Credentials {
	return Credentials{Fingerprint: fp, Challenge: func(ch InteractiveChallenge, extend func(time.Time)) ([]string, error) {
		return broker.ask(ctx, extend, ch)
	}}
}

// answerLoop plays the UI: it polls the parked prompt and answers every question
// from the expected map, mirroring the frontend poll/respond cycle.
func answerLoop(t *testing.T, ctx context.Context, broker *interactiveBroker, expected map[string]string, seen chan<- InteractiveChallenge) {
	t.Helper()
	go func() {
		for {
			if ctx.Err() != nil {
				return
			}
			ch := broker.current()
			if ch == nil {
				time.Sleep(2 * time.Millisecond)
				continue
			}
			if seen != nil {
				select {
				case seen <- *ch:
				default:
				}
			}
			answers := make([]string, 0, len(ch.Questions))
			for _, q := range ch.Questions {
				answers = append(answers, expected[q.Text])
			}
			if err := broker.respond(answers); err != nil {
				t.Error(err)
				return
			}
		}
	}()
}

func otpChallenge(code string) func(ssh.ConnMetadata, ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
	return func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
		answers, err := client("OTP", "Enter the verification code from your authenticator", []string{"Verification code:"}, []bool{false})
		if err != nil {
			return nil, err
		}
		if len(answers) != 1 || answers[0] != code {
			return nil, errors.New("wrong verification code")
		}
		return nil, nil
	}
}

func TestKeyboardInteractiveOnlyAuth(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.KeyboardInteractiveCallback = otpChallenge("123456")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Interactive = true
	seen := make(chan InteractiveChallenge, 1)
	answerLoop(t, ctx, broker, map[string]string{"Verification code:": "123456"}, seen)
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	select {
	case ch := <-seen:
		if ch.Name != "OTP" || len(ch.Questions) != 1 || ch.Questions[0].Echo || ch.Questions[0].Text != "Verification code:" {
			t.Fatalf("prompt = %+v", ch)
		}
	default:
		t.Fatal("no challenge was parked for the UI")
	}
}

func TestPublicKeyPartialSuccessThenOTP(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PublicKeyCallback = func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
			return nil, &ssh.PartialSuccessError{Next: ssh.ServerAuthCallbacks{KeyboardInteractiveCallback: otpChallenge("654321")}}
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.PrivateKey = testPrivateKeyPEM(t)
	answerLoop(t, ctx, broker, map[string]string{"Verification code:": "654321"}, nil)
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
}

func TestMultiRoundChallenges(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			first, err := client("Login", "", []string{"Password:"}, []bool{false})
			if err != nil || len(first) != 1 || first[0] != "pw" {
				return nil, errors.New("bad password round")
			}
			second, err := client("OTP", "", []string{"Token:", "PIN:"}, []bool{false, true})
			if err != nil || len(second) != 2 || second[0] != "654321" || second[1] != "42" {
				return nil, errors.New("bad token round")
			}
			return nil, nil
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Interactive = true
	seen := make(chan InteractiveChallenge, 4)
	answerLoop(t, ctx, broker, map[string]string{"Password:": "pw", "Token:": "654321", "PIN:": "42"}, seen)
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if len(seen) != 2 {
		t.Fatalf("rounds parked = %d, want 2", len(seen))
	}
	round := <-seen
	if len(round.Questions) != 1 || round.Questions[0].Echo {
		t.Fatalf("round1 = %+v", round)
	}
	round = <-seen
	if len(round.Questions) != 2 || round.Questions[0].Echo || !round.Questions[1].Echo {
		t.Fatalf("round2 echo flags = %+v", round)
	}
}

func TestZeroQuestionBannerNeedsNoPrompt(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, client ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			answers, err := client("Notice", "Authenticated by policy", nil, nil)
			if err != nil || len(answers) != 0 {
				return nil, errors.New("banner round failed")
			}
			return nil, nil
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Interactive = true
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if broker.current() != nil {
		t.Fatal("a zero-question banner parked a UI prompt")
	}
}

func TestChallengeCancelledByContext(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.KeyboardInteractiveCallback = otpChallenge("123456")
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Interactive = true
	go func() {
		for broker.current() == nil && ctx.Err() == nil {
			time.Sleep(2 * time.Millisecond)
		}
		cancel()
	}()
	_, err := connectSSH(ctx, p, c, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestChallengeTimeout(t *testing.T) {
	old := challengeTimeout
	challengeTimeout = 100 * time.Millisecond
	defer func() { challengeTimeout = old }()
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.KeyboardInteractiveCallback = otpChallenge("123456")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Interactive = true
	_, err := connectSSH(ctx, p, c, nil)
	var ae *apperror.Error
	if !errors.As(err, &ae) || ae.Code != "challenge_timeout" {
		t.Fatalf("err = %v, want challenge_timeout", err)
	}
}

func TestPasswordServerNeverParksPrompt(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if string(password) != "pw" {
				return nil, errors.New("wrong password")
			}
			return nil, nil
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Password = "pw"
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	if broker.current() != nil {
		t.Fatal("a password-only server parked a challenge")
	}
}

func TestWrongPasswordFallsBackToInteractive(t *testing.T) {
	p, fp := startAuthTestServer(t, func(cfg *ssh.ServerConfig) {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			return nil, errors.New("password rejected; use OTP")
		}
		cfg.KeyboardInteractiveCallback = otpChallenge("123456")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	broker := &interactiveBroker{}
	c := challengeCredentials(ctx, broker, fp)
	c.Password = "not-the-password"
	seen := make(chan InteractiveChallenge, 1)
	answerLoop(t, ctx, broker, map[string]string{"Verification code:": "123456"}, seen)
	client, err := connectSSH(ctx, p, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	select {
	case <-seen:
	default:
		t.Fatal("keyboard-interactive fallback never prompted")
	}
}

func TestBrokerRespondValidatesAnswerCount(t *testing.T) {
	broker := &interactiveBroker{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan []string, 1)
	go func() {
		answers, err := broker.ask(ctx, func(time.Time) {}, InteractiveChallenge{Questions: []InteractiveQuestion{{Text: "OTP:"}, {Text: "PIN:"}}})
		if err != nil {
			t.Error(err)
			return
		}
		result <- answers
	}()
	for broker.current() == nil {
		time.Sleep(time.Millisecond)
	}
	if err := broker.respond([]string{"only-one"}); err == nil {
		t.Fatal("mismatched answer count accepted")
	}
	if broker.current() == nil {
		t.Fatal("a rejected response dropped the pending prompt")
	}
	if err := broker.respond([]string{"123456", "42"}); err != nil {
		t.Fatal(err)
	}
	select {
	case answers := <-result:
		if len(answers) != 2 || answers[0] != "123456" || answers[1] != "42" {
			t.Fatalf("answers = %v", answers)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("answers never delivered")
	}
	if err := broker.respond([]string{"late"}); err == nil {
		t.Fatal("responding with no pending prompt succeeded")
	}
}