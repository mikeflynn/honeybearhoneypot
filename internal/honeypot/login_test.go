package honeypot

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/charmbracelet/ssh"
	gossh "golang.org/x/crypto/ssh"
)

// Two shells on one SSH connection must be registered independently: ending
// one must not unregister the other (which would also stop its idle
// watchdog and hide it from admin broadcasts).
func TestRegistryTwoShellsOnOneConnection(t *testing.T) {
	SetShellIdleTimeout(time.Second)
	t.Cleanup(func() { SetShellIdleTimeout(DefaultShellIdleTimeout) })
	addr, _ := startShellServer(t, 5)
	base := SessionCount()

	c, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	_, inA, doneA := openShell(t, c)
	_, _, doneB := openShell(t, c)
	waitFor(t, "both shells registered", func() bool { return SessionCount() == base+2 })

	// End shell A by typing exit; keep A's input flowing so it can't time out first.
	if _, err := inA.Write([]byte("exit\r")); err != nil {
		t.Fatal(err)
	}
	waitClosed(t, doneA, "shell A to exit")
	waitFor(t, "only shell B registered", func() bool { return SessionCount() == base+1 })

	// B's idle watchdog must still be running: B is disconnected for idleness.
	waitClosed(t, doneB, "shell B to be disconnected by its idle watchdog")
	waitFor(t, "registry empty", func() bool { return SessionCount() == base })
}

// startLoginServer runs a server with the honeypot's connection setup (login
// timer) and login policy. Sessions run an exec-style no-op.
func startLoginServer(t *testing.T, lp loginPolicy, grace time.Duration) string {
	t.Helper()
	srv := &ssh.Server{
		Handler: func(s ssh.Session) { io.WriteString(s, "ok\n") },
		PasswordHandler: func(ctx ssh.Context, _ string) bool {
			return lp.allow(ctx)
		},
	}
	if err := srv.SetOption(withConnSetup(grace)); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return l.Addr().String()
}

func testLimiter(max int) *RateLimiter {
	return &RateLimiter{
		limits:      make(map[string]*clientState),
		window:      time.Minute,
		maxRequests: max,
		banDuration: time.Minute,
	}
}

func TestLoginRateLimitRefusesAndHoldsNoSlot(t *testing.T) {
	pool := &slotPool{}
	lp := loginPolicy{limiter: testLimiter(2), slots: pool, maxUsers: func() int { return 10 }, reservationTTL: time.Minute}
	addr := startLoginServer(t, lp, time.Minute)

	for i := range 2 {
		c, err := dial(addr)
		if err != nil {
			t.Fatalf("login %d: %v", i+1, err)
		}
		defer c.Close()
	}
	if _, err := dial(addr); err == nil {
		t.Fatal("third login from the same IP should be rate limited")
	}
	if n := pool.inUse(); n != 2 {
		t.Fatalf("inUse = %d, want 2 (a rate-limited login must not reserve a slot)", n)
	}
	if lp.limiter.BannedUntil("127.0.0.1").IsZero() {
		t.Fatal("IP should be banned after exceeding the limit")
	}
}

// A client retrying passwords on one connection (here because the server is
// full) counts once toward the rate limit, not once per attempt.
func TestLoginRateLimitCountsOncePerConnection(t *testing.T) {
	rl := testLimiter(100)
	lp := loginPolicy{limiter: rl, slots: &slotPool{}, maxUsers: func() int { return 0 }, reservationTTL: time.Minute}
	addr := startLoginServer(t, lp, time.Minute)

	_, err := gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User:            "bot",
		Auth:            []gossh.AuthMethod{gossh.RetryableAuthMethod(gossh.Password("pw"), 5)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
	if err == nil {
		t.Fatal("login should fail while the server is full")
	}
	rl.mu.Lock()
	count := rl.limits["127.0.0.1"].count
	rl.mu.Unlock()
	if count != 1 {
		t.Fatalf("rate limit count = %d after 5 password attempts on one connection, want 1", count)
	}
}

// A connection that never logs in is closed after the grace period.
func TestLoginGraceClosesConnectionsThatNeverLogIn(t *testing.T) {
	lp := loginPolicy{limiter: testLimiter(100), slots: &slotPool{}, maxUsers: func() int { return 10 }, reservationTTL: time.Minute}
	addr := startLoginServer(t, lp, 300*time.Millisecond)

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Never send anything. The server must hang up on its own.
	closed := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, conn) // returns when the server closes
		closed <- err
	}()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("server kept a connection open that never logged in")
	}
}

// A connection that logged in is unaffected by the grace period.
func TestLoginGraceDoesNotAffectLoggedInConnections(t *testing.T) {
	lp := loginPolicy{limiter: testLimiter(100), slots: &slotPool{}, maxUsers: func() int { return 10 }, reservationTTL: time.Minute}
	addr := startLoginServer(t, lp, 200*time.Millisecond)

	c, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	time.Sleep(600 * time.Millisecond) // 3x the grace period
	s, err := c.NewSession()
	if err != nil {
		t.Fatalf("logged-in connection was closed by the login timer: %v", err)
	}
	out, err := s.Output("whoami")
	if err != nil || string(out) != "ok\n" {
		t.Fatalf("session after grace period: out=%q err=%v", out, err)
	}
}
