package honeypot

import (
	"fmt"
	"sync"
	"time"

	"github.com/charmbracelet/ssh"
	"github.com/mikeflynn/honeybearhoneypot/internal/entity"
)

// The max-users limit is enforced with slots. A slot is reserved atomically at
// password auth so a burst of simultaneous logins can't all pass the check
// (auth used to compare the active-user count to the max, and the user was
// only added later by the session middleware).
//
// Lifecycle of the slot reserved at auth:
//   - an interactive session claims it and releases it when the session ends;
//   - an exec session releases it immediately (exec has never counted toward
//     the max; it's only held for the instant between auth and session start);
//   - if no session claims it within reservationTTL, or the connection closes
//     first, it's released. Without the TTL, idle authenticated connections
//     that never open a session could hold every slot indefinitely.
//
// The limit is also enforced when an interactive session starts: if the
// connection has no claimable reservation (it expired, or this is a second
// session on the connection), the session must acquire a free slot or is
// refused.

const slotCtxKey ctxKey = "user-slot"

// reservationTTL is how long a slot reserved at auth waits for a session.
// Real clients open their session within milliseconds of authenticating.
const reservationTTL = 10 * time.Second

type slotPool struct {
	mu   sync.Mutex
	used int
}

var userSlots slotPool

// tryAcquire takes a slot if fewer than max are in use.
func (p *slotPool) tryAcquire(max int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used >= max {
		return false
	}
	p.used++
	return true
}

func (p *slotPool) release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.used > 0 {
		p.used--
	}
}

func (p *slotPool) inUse() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.used
}

type slotState int

const (
	slotReserved slotState = iota // held, waiting for a session
	slotClaimed                   // held by a running session
	slotReleased                  // returned to the pool
)

// slot is one place taken from a pool. Transitions are guarded so the pool is
// released exactly once no matter which path (session end, expiry, connection
// close) gets there first.
type slot struct {
	pool  *slotPool
	mu    sync.Mutex
	state slotState
}

func newSlot(pool *slotPool, state slotState) *slot {
	return &slot{pool: pool, state: state}
}

// claim hands a reserved slot to a session. It fails if the slot was already
// claimed by another session or has been released (expired / disconnected).
func (s *slot) claim() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != slotReserved {
		return false
	}
	s.state = slotClaimed
	return true
}

// release returns the slot to the pool; repeated calls are no-ops.
func (s *slot) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == slotReleased {
		return
	}
	s.state = slotReleased
	s.pool.release()
}

// releaseIfUnclaimed releases the slot only if no session has claimed it.
func (s *slot) releaseIfUnclaimed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state != slotReserved {
		return
	}
	s.state = slotReleased
	s.pool.release()
}

func currentMaxUsers() int {
	if m := entity.OptionGetInt(entity.KeyPotMaxUsers); m > 0 {
		return m
	}
	return defaultMaxUsers
}

// reserveConnSlot reserves a slot for an authenticating connection. Unless a
// session claims it, it's released after ttl or when done is closed
// (connection close), whichever comes first. It returns false if the
// honeypot is full. Repeated auth calls on one connection reuse its slot.
func reserveConnSlot(ctx ssh.Context, pool *slotPool, max int, done <-chan struct{}, ttl time.Duration) bool {
	if _, ok := ctx.Value(slotCtxKey).(*slot); ok {
		return true
	}
	if !pool.tryAcquire(max) {
		return false
	}
	s := newSlot(pool, slotReserved)
	ctx.SetValue(slotCtxKey, s)
	go func() {
		timer := time.NewTimer(ttl)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-done:
		}
		// A claimed slot belongs to its session, which releases it at the end.
		s.releaseIfUnclaimed()
	}()
	return true
}

// slotMiddleware ties the connection's slot to the session (see above). It
// must be the outermost middleware so it covers every session type.
func slotMiddleware(next ssh.Handler) ssh.Handler {
	return sessionSlotHandler(&userSlots, currentMaxUsers, next)
}

func sessionSlotHandler(pool *slotPool, maxUsers func() int, next ssh.Handler) ssh.Handler {
	return func(sess ssh.Session) {
		connSlot, _ := sess.Context().Value(slotCtxKey).(*slot)

		if sess.RawCommand() != "" {
			// Exec sessions don't count toward the max.
			if connSlot != nil {
				connSlot.releaseIfUnclaimed()
			}
			next(sess)
			return
		}

		s := connSlot
		if s == nil || !s.claim() {
			// No claimable reservation (expired, or another session on this
			// connection already holds it): enforce the limit now.
			if !pool.tryAcquire(maxUsers()) {
				fmt.Fprintln(sess, "Too many users are connected. Please try again later.")
				sess.Exit(1)
				return
			}
			s = newSlot(pool, slotClaimed)
		}
		defer s.release()
		next(sess)
	}
}
