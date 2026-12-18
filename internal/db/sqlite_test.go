package db

import "testing"

func TestInitializeEnablesWALAndBusyTimeout(t *testing.T) {
	Initialize(t.TempDir(), "CREATE TABLE IF NOT EXISTS t (x INTEGER);")
	t.Cleanup(Close)

	var mode string
	if err := client.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}

	var timeout int
	if err := client.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil {
		t.Fatal(err)
	}
	if timeout != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", timeout)
	}
}
