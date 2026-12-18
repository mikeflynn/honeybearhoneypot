package entity

import (
	"sync"
	"testing"

	"github.com/mikeflynn/honeybearhoneypot/internal/db"
)

func setupOptionDB(t *testing.T) {
	t.Helper()
	resetOptionCache()
	db.Initialize(t.TempDir(), OptionInitialization())
	t.Cleanup(func() {
		db.Close()
		resetOptionCache()
	})
}

func TestOptionGetServesFromCache(t *testing.T) {
	setupOptionDB(t)
	OptionSet("k", "v1")

	// Change the row behind the cache's back: OptionGet must not re-query.
	if err := db.MakeWrite("UPDATE options SET value = 'external' WHERE name = 'k'"); err != nil {
		t.Fatal(err)
	}
	if got := OptionGet("k"); got != "v1" {
		t.Fatalf("OptionGet = %q, want cached %q", got, "v1")
	}
}

func TestOptionSetUpdatesCacheImmediately(t *testing.T) {
	setupOptionDB(t)
	if got := OptionGet("max"); got != "" {
		t.Fatalf("unset option = %q, want empty", got)
	}
	// Unset value is cached as "", and OptionSet must replace it.
	OptionSet("max", "25")
	if got := OptionGetInt("max"); got != 25 {
		t.Fatalf("OptionGetInt after set = %d, want 25", got)
	}
	OptionSet("max", "30")
	if got := OptionGetInt("max"); got != 30 {
		t.Fatalf("OptionGetInt after second set = %d, want 30", got)
	}

	// The database agrees with the cache.
	o := &Option{Name: "max"}
	if err := o.Load(); err != nil || o.Value != "30" {
		t.Fatalf("stored value = %q (err %v), want 30", o.Value, err)
	}
}

func TestOptionCacheLoadsExistingRowsOnFirstRead(t *testing.T) {
	setupOptionDB(t)
	if err := db.MakeWrite("INSERT INTO options (name, value) VALUES ('pin', '1234')"); err != nil {
		t.Fatal(err)
	}
	if got := OptionGet("pin"); got != "1234" {
		t.Fatalf("OptionGet = %q, want 1234", got)
	}
}

func TestOptionFailedSaveDoesNotUpdateCache(t *testing.T) {
	setupOptionDB(t)
	OptionSet("k", "good")
	db.Close() // force the next write to fail
	OptionSet("k", "bad")
	if got := OptionGet("k"); got != "good" {
		t.Fatalf("OptionGet after failed save = %q, want %q", got, "good")
	}
}

func TestOptionCacheConcurrentAccess(t *testing.T) {
	setupOptionDB(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(2)
		go func() { defer wg.Done(); OptionSet("c", "x") }()
		go func() { defer wg.Done(); _ = OptionGet("c") }()
	}
	wg.Wait()
	if got := OptionGet("c"); got != "x" {
		t.Fatalf("OptionGet = %q, want x", got)
	}
}
