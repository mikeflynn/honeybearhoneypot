package entity

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"charm.land/log/v2"
	"github.com/mikeflynn/honeybearhoneypot/internal/db"
)

const (
	KeyAdminPIN        = "gui_pin"
	KeyPotSSHPort      = "pot_ssh_port"
	KeyPotMaxUsers     = "pot_max_users"
	KeyRateLimitWindow = "pot_rate_limit_window"
	KeyRateLimitMax    = "pot_rate_limit_max"
	KeyRateLimitBan    = "pot_rate_limit_ban"
)

func OptionInitialization() string {
	return `
		CREATE TABLE IF NOT EXISTS options (
			name TEXT PRIMARY KEY,
			value TEXT,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
		);`
}

// optionCache holds option values in memory so hot paths (every SSH password
// attempt, the GUI's 2s update loop) don't hit SQLite. Unset options are
// cached as "" too. Option.Save keeps it current, so every write made through
// this package (admin panel, config at startup, PIN reset) is visible
// immediately. Edits made to the database by an external tool while the app
// is running aren't seen until restart.
var (
	optionCacheMu sync.RWMutex
	optionCache   = map[string]string{}
)

func OptionGet(name string) string {
	optionCacheMu.RLock()
	val, ok := optionCache[name]
	optionCacheMu.RUnlock()
	if ok {
		return val
	}

	o := &Option{Name: name}
	if err := o.Load(); err != nil {
		// Don't cache failures; the next call retries the database.
		log.Error("OptionGet Error", "name", name, "error", err)
		return ""
	}

	optionCacheMu.Lock()
	// A concurrent Save may have cached a newer value while we were reading;
	// don't overwrite it with what we loaded.
	if cur, ok := optionCache[name]; ok {
		o.Value = cur
	} else {
		optionCache[name] = o.Value
	}
	optionCacheMu.Unlock()

	return o.Value
}

// resetOptionCache empties the cache (for tests that swap databases).
func resetOptionCache() {
	optionCacheMu.Lock()
	optionCache = map[string]string{}
	optionCacheMu.Unlock()
}

func OptionGetInt(name string) int {
	val := OptionGet(name)
	if val == "" {
		return 0
	}

	intval, err := strconv.Atoi(val)
	if err != nil {
		log.Error("OptionGetInt Error", "name", name, "error", err)
		return 0
	}

	return intval
}

func OptionSet(name, value string) {
	o := &Option{Name: name, Value: value}
	err := o.Save()
	if err != nil {
		log.Error("OptionSet Error", "name", name, "val", value, "error", err)
	}
}

type Option struct {
	Name      string    `json:"name"`
	Value     string    `json:"value"`
	Timestamp time.Time `json:"timestamp"`
}

func (o *Option) Save() error {
	query := `
		INSERT INTO options (name, value)
		VALUES (?, ?)
		ON CONFLICT(name)
		DO UPDATE SET value = excluded.value, timestamp = CURRENT_TIMESTAMP;
	`
	if err := db.MakeWrite(query, o.Name, o.Value); err != nil {
		return err // leave the cache as-is; the stored value didn't change
	}

	optionCacheMu.Lock()
	optionCache[o.Name] = o.Value
	optionCacheMu.Unlock()
	return nil
}

func (o *Option) Load() error {
	if o.Name == "" {
		return fmt.Errorf("name is required")
	}

	query := `SELECT name, value, timestamp FROM options WHERE name = ?;`
	rows, err := db.MakeQuery(query, o.Name)
	if err != nil {
		return err
	}

	defer rows.Close()
	if rows.Next() {
		err = rows.Scan(&o.Name, &o.Value, &o.Timestamp)
		if err != nil {
			return err
		}
	}

	return nil
}

func OptionsAll() ([]*Option, error) {
	query := `SELECT name, value, timestamp FROM options;`
	rows, err := db.MakeQuery(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var options []*Option
	for rows.Next() {
		o := &Option{}
		err = rows.Scan(&o.Name, &o.Value, &o.Timestamp)
		if err != nil {
			return nil, err
		}
		options = append(options, o)
	}
	return options, nil
}
