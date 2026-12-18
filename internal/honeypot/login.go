package honeypot

import (
	"net"
	"sync/atomic"
	"time"

	"charm.land/log/v2"
	"github.com/charmbracelet/ssh"
)

// loginGraceTime is how long a connection may take to authenticate before
// it's closed (like OpenSSH's LoginGraceTime). Without it, connections that
// never complete the SSH handshake hold a socket and goroutines forever.
//
// This only applies before login. It's deliberately not the server-wide
// IdleTimeout, which would also cut off logged-in shells that are quiet for
// that long; shells have their own input-based timeout (see idle.go).
const loginGraceTime = 60 * time.Second

const (
	loginGuardCtxKey ctxKey = "login-guard"
	loginRateCtxKey  ctxKey = "login-rate-allowed"
)

type loginGuard struct {
	loggedIn atomic.Bool
}

// guardLogin closes conn if the connection hasn't logged in within grace.
// It must run in the server's connection callback, before the handshake.
func guardLogin(ctx ssh.Context, conn net.Conn, grace time.Duration) {
	g := &loginGuard{}
	ctx.SetValue(loginGuardCtxKey, g)
	time.AfterFunc(grace, func() {
		if !g.loggedIn.Load() {
			log.Debug("Closing connection that didn't log in in time", "remote", conn.RemoteAddr(), "grace", grace)
			conn.Close() // unblocks the handshake; the server tears the connection down
		}
	})
}

// markLoggedIn stops the login timer from closing this connection.
func markLoggedIn(ctx ssh.Context) {
	if g, ok := ctx.Value(loginGuardCtxKey).(*loginGuard); ok {
		g.loggedIn.Store(true)
	}
}

// remoteIP returns the IP part of addr (the real client IP when the
// connection arrived via the PROXY protocol).
func remoteIP(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	s := addr.String()
	if ip, _, err := net.SplitHostPort(s); err == nil {
		return ip
	}
	return s
}

// loginPolicy decides whether a password login may proceed.
type loginPolicy struct {
	limiter        *RateLimiter
	slots          *slotPool
	maxUsers       func() int
	reservationTTL time.Duration
}

func defaultLoginPolicy() loginPolicy {
	return loginPolicy{
		limiter:        GetRateLimiter(),
		slots:          &userSlots,
		maxUsers:       currentMaxUsers,
		reservationTTL: reservationTTL,
	}
}

// allow applies, in order:
//  1. the per-IP rate limit, counted once per connection so a client retrying
//     passwords (e.g. after being refused while the server was full) isn't
//     penalized per attempt, and so banned IPs never reserve a user slot;
//  2. the max-users limit, by reserving a slot (see slots.go).
//
// On success the connection is marked as logged in for the login timer.
func (lp loginPolicy) allow(ctx ssh.Context) bool {
	allowed, checked := ctx.Value(loginRateCtxKey).(bool)
	if !checked {
		ip := remoteIP(ctx.RemoteAddr())
		allowed = lp.limiter.Check(ip)
		ctx.SetValue(loginRateCtxKey, allowed)
		if !allowed {
			log.Warn("Login refused: rate limit exceeded", "ip", ip, "until", lp.limiter.BannedUntil(ip))
		}
	}
	if !allowed {
		return false
	}

	if !reserveConnSlot(ctx, lp.slots, lp.maxUsers(), ctx.Done(), lp.reservationTTL) {
		return false
	}

	markLoggedIn(ctx)
	return true
}
