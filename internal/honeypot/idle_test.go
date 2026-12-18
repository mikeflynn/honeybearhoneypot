package honeypot

import (
	"io"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/bubbletea"
	"github.com/charmbracelet/ssh"
	"github.com/mikeflynn/honeybearhoneypot/internal/config"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/filesystem"
	gossh "golang.org/x/crypto/ssh"
)

type sentMsgs struct {
	mu   sync.Mutex
	msgs []tea.Msg
}

func (s *sentMsgs) send(m tea.Msg) { s.mu.Lock(); s.msgs = append(s.msgs, m); s.mu.Unlock() }
func (s *sentMsgs) list() []tea.Msg {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]tea.Msg(nil), s.msgs...)
}

func runWatch(act *activity, timeout time.Duration, alive func() bool, done chan struct{}) (*sentMsgs, chan struct{}) {
	sent := &sentMsgs{}
	exited := make(chan struct{})
	go func() {
		watchIdle(act, timeout, alive, sent.send, done)
		close(exited)
	}()
	return sent, exited
}

func waitClosed(t *testing.T, ch chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func TestWatchIdleQuitsAfterTimeout(t *testing.T) {
	sent, exited := runWatch(newActivity(), 200*time.Millisecond, func() bool { return true }, make(chan struct{}))
	waitClosed(t, exited, "watchdog to fire")

	msgs := sent.list()
	if len(msgs) != 2 {
		t.Fatalf("sent %d msgs, want 2 (notice + quit): %#v", len(msgs), msgs)
	}
	if _, ok := msgs[0].(filesystem.OutputMsg); !ok {
		t.Errorf("first msg = %T, want OutputMsg", msgs[0])
	}
	if _, ok := msgs[1].(tea.QuitMsg); !ok {
		t.Errorf("second msg = %T, want QuitMsg", msgs[1])
	}
}

func TestWatchIdleInputKeepsSessionAlive(t *testing.T) {
	act := newActivity()
	done := make(chan struct{})
	sent, exited := runWatch(act, 200*time.Millisecond, func() bool { return true }, done)

	// Keep typing for 3x the timeout.
	for end := time.Now().Add(600 * time.Millisecond); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		act.touch()
	}
	if n := len(sent.list()); n != 0 {
		t.Fatalf("watchdog fired on an active session (%d msgs)", n)
	}

	// Then go idle: it fires.
	waitClosed(t, exited, "watchdog to fire after input stops")
	close(done)
}

func TestWatchIdleStopsWhenSessionEndsOrConnectionCloses(t *testing.T) {
	var alive atomic.Bool
	alive.Store(true)
	// 2s timeout => checks every 200ms, and won't fire during this test.
	sent, exited := runWatch(newActivity(), 2*time.Second, alive.Load, make(chan struct{}))
	alive.Store(false)
	waitClosed(t, exited, "watchdog to stop after session end")

	done := make(chan struct{})
	sent2, exited2 := runWatch(newActivity(), 2*time.Second, func() bool { return true }, done)
	close(done)
	waitClosed(t, exited2, "watchdog to stop on connection close")

	if len(sent.list())+len(sent2.list()) != 0 {
		t.Fatal("stopped watchdog sent messages")
	}
}

func TestIsUserInput(t *testing.T) {
	for _, m := range []tea.Msg{tea.KeyPressMsg{}, tea.PasteMsg{}, tea.MouseClickMsg{}} {
		if !isUserInput(m) {
			t.Errorf("%T should count as input", m)
		}
	}
	for _, m := range []tea.Msg{tea.WindowSizeMsg{}, filesystem.OutputMsg("x"), tea.QuitMsg{}} {
		if isUserInput(m) {
			t.Errorf("%T should not count as input", m)
		}
	}
}

// startShellServer runs a real wish server with the honeypot's interactive
// shell (teaProgramHandler, registry, idle watchdog, slots), for end-to-end
// tests. It returns the address and the slot pool.
func startShellServer(t *testing.T, maxUsers int) (string, *slotPool) {
	t.Helper()
	config.Active = &config.Config{}
	filesystem.Initialize()

	pool := &slotPool{}
	srv, err := wish.NewServer(
		// Keep the generated host key out of the source tree.
		wish.WithHostKeyPath(filepath.Join(t.TempDir(), "id_ed25519")),
		wish.WithPasswordAuth(func(ctx ssh.Context, _ string) bool {
			return reserveConnSlot(ctx, pool, maxUsers, ctx.Done(), time.Minute)
		}),
		wish.WithMiddleware(
			bubbletea.MiddlewareWithProgramHandler(teaProgramHandler),
			func(next ssh.Handler) ssh.Handler {
				return func(s ssh.Session) {
					next(s)
					unregisterSession(s)
				}
			},
			activeterm.Middleware(),
			func(next ssh.Handler) ssh.Handler {
				return sessionSlotHandler(pool, func() int { return maxUsers }, next)
			},
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return l.Addr().String(), pool
}

// openShell starts a PTY shell session on c and returns it with its stdin and
// a channel closed when the session ends.
func openShell(t *testing.T, c *gossh.Client) (*gossh.Session, io.WriteCloser, chan struct{}) {
	t.Helper()
	s, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RequestPty("xterm-256color", 40, 120, gossh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	stdin, err := s.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	s.Stdout = io.Discard
	if err := s.Shell(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { s.Wait(); close(done) }()
	return s, stdin, done
}

// End to end with the real shell UI: an idle shell is disconnected and frees
// its slot; a shell that keeps typing stays connected past the timeout.
func TestIdleShellDisconnectedEndToEnd(t *testing.T) {
	const timeout = 500 * time.Millisecond
	SetShellIdleTimeout(timeout)
	t.Cleanup(func() { SetShellIdleTimeout(DefaultShellIdleTimeout) })
	addr, pool := startShellServer(t, 5)

	// Active shell: keep typing for 3x the timeout.
	activeClient, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer activeClient.Close()
	_, activeIn, activeDone := openShell(t, activeClient)

	// Idle shell: never types.
	idleClient, err := dial(addr)
	if err != nil {
		t.Fatal(err)
	}
	defer idleClient.Close()
	_, _, idleDone := openShell(t, idleClient)

	waitFor(t, "both shells to hold slots", func() bool { return pool.inUse() == 2 })

	for end := time.Now().Add(3 * timeout); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if _, err := activeIn.Write([]byte("a")); err != nil {
			t.Fatalf("typing into active shell: %v", err)
		}
	}

	select {
	case <-idleDone:
	default:
		t.Fatal("idle shell still connected after 3x the timeout")
	}
	select {
	case <-activeDone:
		t.Fatal("active shell was disconnected while typing")
	default:
	}
	waitFor(t, "idle shell's slot to be freed", func() bool { return pool.inUse() == 1 })

	// Once the active shell stops typing, it's disconnected too.
	waitClosed(t, activeDone, "active shell to time out after input stops")
	waitFor(t, "all slots freed", func() bool { return pool.inUse() == 0 })
}
