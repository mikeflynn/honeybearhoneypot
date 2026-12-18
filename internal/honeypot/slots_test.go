package honeypot

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/ssh"
	gossh "golang.org/x/crypto/ssh"
)

// startSlotServer runs a real SSH server wired the same way as the honeypot:
// slots reserved at password auth and tied to sessions by sessionSlotHandler.
// Sessions block until release is closed.
func startSlotServer(t *testing.T, pool *slotPool, max int) (addr string, release chan struct{}, running *atomic.Int32) {
	return startSlotServerTTL(t, pool, max, time.Minute)
}

func startSlotServerTTL(t *testing.T, pool *slotPool, max int, ttl time.Duration) (addr string, release chan struct{}, running *atomic.Int32) {
	t.Helper()
	release = make(chan struct{})
	running = &atomic.Int32{}

	srv := &ssh.Server{
		Handler: sessionSlotHandler(pool, func() int { return max }, func(s ssh.Session) {
			running.Add(1)
			defer running.Add(-1)
			<-release
		}),
		PasswordHandler: func(ctx ssh.Context, _ string) bool {
			return reserveConnSlot(ctx, pool, max, ctx.Done(), ttl)
		},
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
		srv.Close()
	})
	return l.Addr().String(), release, running
}

func dial(addr string) (*gossh.Client, error) {
	return gossh.Dial("tcp", addr, &gossh.ClientConfig{
		User:            "bot",
		Auth:            []gossh.AuthMethod{gossh.Password("pw")},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A burst of simultaneous logins must not exceed the max.
func TestSlotsConcurrentLoginsCappedAtMax(t *testing.T) {
	pool := &slotPool{}
	addr, _, _ := startSlotServer(t, pool, 3)

	var wg sync.WaitGroup
	var mu sync.Mutex
	var clients []*gossh.Client
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, err := dial(addr); err == nil {
				mu.Lock()
				clients = append(clients, c)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	defer func() {
		for _, c := range clients {
			c.Close()
		}
	}()

	if len(clients) != 3 {
		t.Fatalf("%d logins succeeded, want 3", len(clients))
	}
	if n := pool.inUse(); n != 3 {
		t.Fatalf("inUse = %d, want 3", n)
	}
}

// A connection that authenticates but never opens a session must give its
// slot back when it disconnects.
func TestSlotsReleasedWhenConnectionClosesWithoutSession(t *testing.T) {
	pool := &slotPool{}
	addr, _, _ := startSlotServer(t, pool, 1)

	c1, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dial(addr); err == nil {
		t.Fatal("second login should be refused while full")
	}

	c1.Close()
	waitFor(t, "slot release on disconnect", func() bool { return pool.inUse() == 0 })

	c2, err := dial(addr)
	if err != nil {
		t.Fatalf("login after release: %v", err)
	}
	c2.Close()
}

// An interactive session holds its slot until it ends; a second interactive
// session on the same connection needs a slot of its own.
func TestSlotsInteractiveSessionHoldsSlot(t *testing.T) {
	pool := &slotPool{}
	addr, release, running := startSlotServer(t, pool, 1)

	c, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	s1, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s1.Shell(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "first session to start", func() bool { return running.Load() == 1 })
	if n := pool.inUse(); n != 1 {
		t.Fatalf("inUse during session = %d, want 1", n)
	}

	// Second shell on the same connection: no free slot, so it's refused.
	s2, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.Shell(); err != nil {
		t.Fatal(err)
	}
	werr := s2.Wait()
	if exitErr, ok := werr.(*gossh.ExitError); !ok || exitErr.ExitStatus() != 1 {
		t.Fatalf("second session result = %v, want exit status 1", werr)
	}
	if running.Load() != 1 {
		t.Fatalf("refused session ran the handler")
	}

	// Ending the session frees the slot even though the connection stays open.
	close(release)
	s1.Wait()
	waitFor(t, "slot release at session end", func() bool { return pool.inUse() == 0 })
}

// Exec sessions don't count toward the max: their slot is returned as soon
// as the session starts.
func TestSlotsExecSessionDoesNotHoldSlot(t *testing.T) {
	pool := &slotPool{}
	addr, release, running := startSlotServer(t, pool, 1)

	c, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start("uname -a"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "exec session to start", func() bool { return running.Load() == 1 })
	if n := pool.inUse(); n != 0 {
		t.Fatalf("inUse during exec = %d, want 0", n)
	}

	// The freed slot is usable by another login while the exec still runs.
	c2, err := dial(addr)
	if err != nil {
		t.Fatalf("login during exec: %v", err)
	}
	c2.Close()
	close(release)
	s.Wait()
}

// Idle authenticated connections that never open a session must not hold
// slots indefinitely: unclaimed reservations expire after the TTL, even while
// the connections stay open.
func TestSlotsIdleConnectionsCannotExhaustSlots(t *testing.T) {
	pool := &slotPool{}
	addr, _, _ := startSlotServerTTL(t, pool, 2, 200*time.Millisecond)

	// An attacker fills every slot with idle, open connections.
	idle1, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idle1.Close()
	idle2, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idle2.Close()
	if _, err := dial(addr); err == nil {
		t.Fatal("login should be refused while reservations are live")
	}

	waitFor(t, "unclaimed reservations to expire", func() bool { return pool.inUse() == 0 })

	// A real user can now log in and start a shell.
	c, err := dial(addr)
	if err != nil {
		t.Fatalf("login after expiry: %v", err)
	}
	defer c.Close()
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "shell to hold a slot", func() bool { return pool.inUse() == 1 })
}

// A session opened after its connection's reservation expired is still
// subject to the limit: it gets a slot only if one is free.
func TestSlotsSessionAfterExpiryMustAcquireSlot(t *testing.T) {
	pool := &slotPool{}
	addr, _, running := startSlotServerTTL(t, pool, 1, 100*time.Millisecond)

	late, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	waitFor(t, "reservation to expire", func() bool { return pool.inUse() == 0 })

	// Someone else takes the only slot with a real shell.
	other, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	otherSess, err := other.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := otherSess.Shell(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "other shell to start", func() bool { return running.Load() == 1 })

	// The late connection's shell is refused: the server is full.
	ls, err := late.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := ls.Shell(); err != nil {
		t.Fatal(err)
	}
	werr := ls.Wait()
	if exitErr, ok := werr.(*gossh.ExitError); !ok || exitErr.ExitStatus() != 1 {
		t.Fatalf("late session result = %v, want exit status 1", werr)
	}
	if n := pool.inUse(); n != 1 {
		t.Fatalf("inUse = %d, want 1", n)
	}
}

// A claimed slot must survive the reservation TTL: expiry only applies to
// reservations no session has taken.
func TestSlotsClaimedSlotNotReleasedByExpiry(t *testing.T) {
	pool := &slotPool{}
	addr, release, running := startSlotServerTTL(t, pool, 1, 100*time.Millisecond)

	c, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "shell to start", func() bool { return running.Load() == 1 })

	time.Sleep(300 * time.Millisecond) // well past the TTL
	if n := pool.inUse(); n != 1 {
		t.Fatalf("inUse after TTL with live shell = %d, want 1", n)
	}
	if _, err := dial(addr); err == nil {
		t.Fatal("login should be refused while the shell holds the only slot")
	}

	close(release)
	s.Wait()
	waitFor(t, "slot release at session end", func() bool { return pool.inUse() == 0 })
}
