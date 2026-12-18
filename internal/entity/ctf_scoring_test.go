package entity

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/mikeflynn/honeybearhoneypot/internal/db"
)

func setupCTFDB(t *testing.T) {
	t.Helper()
	db.Initialize(t.TempDir(), CTFUserInit, CTFUserTaskInit)
	t.Cleanup(db.Close)
}

func storedPoints(t *testing.T, username string) int {
	t.Helper()
	u := &CTFUser{Username: username}
	if err := u.Load(); err != nil {
		t.Fatal(err)
	}
	return u.Points
}

func TestCompleteTaskAwardsOnce(t *testing.T) {
	setupCTFDB(t)
	u := &CTFUser{Username: "alice", Password: "pw"}
	if err := u.Create(); err != nil {
		t.Fatal(err)
	}

	if err := u.CompleteTask("t1", 50); err != nil {
		t.Fatal(err)
	}
	if u.Points != 50 {
		t.Fatalf("u.Points = %d, want 50", u.Points)
	}
	if err := u.CompleteTask("t1", 50); err == nil || err.Error() != "task already completed" {
		t.Fatalf("duplicate CompleteTask err = %v, want 'task already completed'", err)
	}
	if got := storedPoints(t, "alice"); got != 50 {
		t.Fatalf("stored points = %d, want 50", got)
	}
}

// Two sessions for the same player (separate CTFUser values, as in two SSH
// sessions) solving different tasks concurrently must not lose points.
func TestCompleteTaskConcurrentSessionsDontLosePoints(t *testing.T) {
	setupCTFDB(t)
	if err := (&CTFUser{Username: "bob", Password: "pw"}).Create(); err != nil {
		t.Fatal(err)
	}

	const tasks = 20
	var wg sync.WaitGroup
	errs := make(chan error, tasks)
	for i := range tasks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session := &CTFUser{Username: "bob"}
			if err := session.Load(); err != nil {
				errs <- err
				return
			}
			errs <- session.CompleteTask(fmt.Sprintf("task-%d", i), 10)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("CompleteTask: %v", err)
		}
	}
	if got := storedPoints(t, "bob"); got != tasks*10 {
		t.Fatalf("stored points = %d, want %d", got, tasks*10)
	}
}

// The same task submitted concurrently from several sessions is credited once.
func TestCompleteTaskConcurrentSameTaskCreditedOnce(t *testing.T) {
	setupCTFDB(t)
	if err := (&CTFUser{Username: "carol", Password: "pw"}).Create(); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := &CTFUser{Username: "carol"}
			if err := s.CompleteTask("flag", 100); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("task credited %d times, want 1", successes)
	}
	if got := storedPoints(t, "carol"); got != 100 {
		t.Fatalf("stored points = %d, want 100", got)
	}
}

func TestCreateNeverOverwritesExistingUser(t *testing.T) {
	setupCTFDB(t)
	first := &CTFUser{Username: "dave", Password: "first"}
	if err := first.Create(); err != nil {
		t.Fatal(err)
	}
	if err := first.CompleteTask("t1", 30); err != nil {
		t.Fatal(err)
	}

	second := &CTFUser{Username: "dave", Password: "second"}
	if err := second.Create(); !errors.Is(err, ErrUsernameTaken) {
		t.Fatalf("second Create err = %v, want ErrUsernameTaken", err)
	}

	got := &CTFUser{Username: "dave"}
	if err := got.Load(); err != nil {
		t.Fatal(err)
	}
	if got.Password != "first" || got.Points != 30 {
		t.Fatalf("existing user modified: password=%q points=%d", got.Password, got.Points)
	}
}
