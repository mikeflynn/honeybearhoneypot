package honeypot

import (
	"testing"
	"time"

	"github.com/mikeflynn/honeybearhoneypot/internal/config"
)

func TestRateLimiter(t *testing.T) {
	// Mock config
	config.Active = &config.Config{
		RateLimitWindow: 1,
		RateLimitMax:    2,
		RateLimitBan:    2,
	}

	// Just directly create a limiter for testing to avoid global state mess if possible,
	// but GetRateLimiter uses global config. So we set config above.
	// Let's just create a new RateLimiter manually for testing logic.

	rl := &RateLimiter{
		limits:      make(map[string]*clientState),
		window:      1 * time.Second,
		maxRequests: 2,
		banDuration: 2 * time.Second,
	}

	ip := "127.0.0.1"

	// 1. First request - Allowed
	if !rl.Check(ip) {
		t.Errorf("First request should be allowed")
	}

	// 2. Second request - Allowed
	if !rl.Check(ip) {
		t.Errorf("Second request should be allowed")
	}

	// 3. Third request - Blocked (Max is 2)
	if rl.Check(ip) {
		t.Errorf("Third request should be blocked")
	}

	// 4. Fourth request - Still Blocked
	if rl.Check(ip) {
		t.Errorf("Fourth request should be blocked")
	}

	// Wait for ban to expire
	time.Sleep(2100 * time.Millisecond)

	// 5. Fifth request - Allowed (Ban expired)
	if !rl.Check(ip) {
		t.Errorf("Request after ban should be allowed")
	}
}

func TestRateLimiterWindowReset(t *testing.T) {
	rl := &RateLimiter{
		limits:      make(map[string]*clientState),
		window:      1 * time.Second,
		maxRequests: 2,
		banDuration: 5 * time.Second,
	}

	ip := "192.168.1.1"

	// 1. Request
	rl.Check(ip)
	// 2. Request
	rl.Check(ip)

	// Wait for window to expire (but not ban, as we didn't hit limit yet)
	time.Sleep(1100 * time.Millisecond)

	// 3. Request - Should be allowed and reset count
	if !rl.Check(ip) {
		t.Errorf("Request after window should be allowed")
	}

	// Internal check
	rl.mu.Lock()
	if rl.limits[ip].count != 1 {
		t.Errorf("Count should be reset to 1, got %d", rl.limits[ip].count)
	}
	rl.mu.Unlock()
}

func TestRateLimiterSweepsExpiredEntries(t *testing.T) {
	rl := &RateLimiter{
		limits:      make(map[string]*clientState),
		window:      time.Second,
		maxRequests: 1,
		banDuration: time.Hour,
	}
	now := time.Now()
	rl.limits["expired"] = &clientState{count: 1, firstSeen: now.Add(-time.Minute)}
	rl.limits["active"] = &clientState{count: 1, firstSeen: now}
	rl.limits["banned"] = &clientState{count: 5, firstSeen: now.Add(-time.Minute), bannedUntil: now.Add(time.Hour)}
	rl.limits["ban-over"] = &clientState{count: 5, firstSeen: now.Add(-time.Hour), bannedUntil: now.Add(-time.Second)}

	// lastSweep is zero, so the next Check sweeps.
	rl.Check("new")

	for _, ip := range []string{"expired", "ban-over"} {
		if _, ok := rl.limits[ip]; ok {
			t.Errorf("%s should have been swept", ip)
		}
	}
	for _, ip := range []string{"active", "banned", "new"} {
		if _, ok := rl.limits[ip]; !ok {
			t.Errorf("%s should have been kept", ip)
		}
	}

	// Sweeping must not lift an active ban.
	if rl.Check("banned") {
		t.Errorf("banned IP should still be blocked after sweep")
	}
	if got := rl.BannedUntil("banned"); !got.After(now) {
		t.Errorf("BannedUntil(banned) = %v, want a future time", got)
	}
	if got := rl.BannedUntil("unknown"); !got.IsZero() {
		t.Errorf("BannedUntil(unknown) = %v, want zero", got)
	}
}
