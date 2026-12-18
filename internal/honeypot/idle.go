package honeypot

import (
	"fmt"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"
	"github.com/charmbracelet/ssh"
	"github.com/mikeflynn/honeybearhoneypot/internal/honeypot/filesystem"
)

// Interactive shells are disconnected after a period with no user input, so
// abandoned sessions can't hold user slots indefinitely.
//
// This deliberately tracks keyboard/mouse/paste input in the shell rather than
// using the SSH server's IdleTimeout, which resets on any traffic in either
// direction: a running animation (matrix, celebrate) or a client's SSH
// keepalives would keep an abandoned session alive forever.

// DefaultShellIdleTimeout applies when no idle timeout is configured.
const DefaultShellIdleTimeout = 10 * time.Minute

var shellIdleTimeout atomic.Int64 // time.Duration; <= 0 disables

func init() { shellIdleTimeout.Store(int64(DefaultShellIdleTimeout)) }

// SetShellIdleTimeout sets how long an interactive shell may go without input
// before it's disconnected. Zero or negative disables the timeout.
func SetShellIdleTimeout(d time.Duration) {
	shellIdleTimeout.Store(int64(d))
}

func getShellIdleTimeout() time.Duration {
	return time.Duration(shellIdleTimeout.Load())
}

// activity records when a shell last received user input.
type activity struct {
	last atomic.Int64 // unix nanos
}

func newActivity() *activity {
	a := &activity{}
	a.touch()
	return a
}

func (a *activity) touch() {
	if a != nil {
		a.last.Store(time.Now().UnixNano())
	}
}

func (a *activity) idleFor(now time.Time) time.Duration {
	return now.Sub(time.Unix(0, a.last.Load()))
}

// isUserInput reports whether msg comes from the person at the keyboard.
func isUserInput(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseMsg:
		return true
	}
	return false
}

// idleCheckInterval picks how often to check: often enough that a session is
// closed within ~10% of the timeout, without busy-polling.
func idleCheckInterval(timeout time.Duration) time.Duration {
	return min(max(timeout/10, 50*time.Millisecond), 10*time.Second)
}

// watchIdle ends the session (via send) once it has had no input for timeout.
// It returns after doing so, when done is closed (connection closed), or once
// alive reports false (the session ended normally).
func watchIdle(act *activity, timeout time.Duration, alive func() bool, send func(tea.Msg), done <-chan struct{}) {
	t := time.NewTicker(idleCheckInterval(timeout))
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		if !alive() {
			return
		}
		if act.idleFor(time.Now()) >= timeout {
			send(filesystem.OutputMsg(fmt.Sprintf("Disconnected after %s of inactivity.", timeout)))
			send(tea.Quit())
			return
		}
	}
}

// startIdleWatch starts the idle watchdog for a registered interactive
// session, if the timeout is enabled.
func startIdleWatch(sess ssh.Session, p *tea.Program, act *activity, user, host string, done <-chan struct{}) {
	timeout := getShellIdleTimeout()
	if timeout <= 0 {
		return
	}
	go watchIdle(act, timeout,
		func() bool { return sessionIs(sess, p) },
		func(msg tea.Msg) {
			if _, ok := msg.(tea.QuitMsg); ok {
				log.Info("Disconnecting idle shell", "user", user, "host", host, "timeout", timeout)
			}
			p.Send(msg)
		},
		done)
}
