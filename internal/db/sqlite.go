package db

import (
	"database/sql"
	"errors"
	"log"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3" // SQLite driver
)

var ErrNotInitialized = errors.New("db: not initialized")

const (
	dbFilename = "database.db"

	// dsnParams configures every pooled connection:
	//   - WAL lets readers (GUI stats, leaderboard) run alongside the writer
	//     instead of blocking it. The mode is stored in the file, so it is set
	//     once and persists; it adds database.db-wal / -shm files next to it.
	//   - busy_timeout makes concurrent writers wait (up to 5s) for the lock
	//     rather than failing immediately with "database is locked".
	//   - txlock=immediate takes the write lock at BEGIN, so transactions wait
	//     via busy_timeout instead of failing when upgrading from a read.
	dsnParams = "?_journal_mode=WAL&_busy_timeout=5000&_txlock=immediate"
)

var (
	client *sql.DB
	dbPath string
)

func Initialize(appConfigDir string, initQueries ...string) {
	// Initialize the database
	var err error
	dbPath = filepath.Join(appConfigDir, dbFilename)
	client, err = sql.Open("sqlite3", dbPath+dsnParams)
	if err != nil {
		log.Fatal(err)
	}

	// Create the tables / indexes and apply idempotent migrations.
	for _, query := range initQueries {
		if err := MakeWrite(query); err != nil {
			log.Printf("db: init query failed: %v", err)
		}
	}
}

func GetDBPath() string {
	return dbPath
}

func MakeQuery(query string, values ...any) (*sql.Rows, error) {
	if client == nil {
		return nil, ErrNotInitialized
	}
	rows, err := client.Query(query, values...)
	if err != nil {
		return nil, err
	}

	//defer rows.Close()
	return rows, nil
}

// MakeWriteResult is MakeWrite but returns the sql.Result (e.g. RowsAffected).
func MakeWriteResult(query string, values ...any) (sql.Result, error) {
	if client == nil {
		return nil, ErrNotInitialized
	}
	return client.Exec(query, values...)
}

func MakeWrite(query string, values ...any) error {
	if client == nil {
		return ErrNotInitialized
	}
	_, err := client.Exec(query, values...)
	if err != nil {
		return err
	}

	return nil
}

// Begin starts a transaction. With _txlock=immediate it holds the write lock
// from the start, so read-then-write sequences inside it are atomic.
func Begin() (*sql.Tx, error) {
	if client == nil {
		return nil, ErrNotInitialized
	}
	return client.Begin()
}

// Snapshot writes a consistent, self-contained copy of the live database to
// dstPath using VACUUM INTO. Unlike copying database.db directly, it includes
// writes still in the WAL file and can't capture a half-written page.
// VACUUM INTO refuses to overwrite, so dstPath must not exist.
func Snapshot(dstPath string) error {
	return MakeWrite("VACUUM INTO ?", dstPath)
}

func Close() {
	if client == nil {
		return
	}

	err := client.Close()
	if err != nil {
		log.Fatal(err)
	}
}
