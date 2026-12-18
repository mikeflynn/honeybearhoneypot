package entity

import (
	"sync"
	"time"

	"github.com/mikeflynn/honeybearhoneypot/internal/db"
)

const (
	EventSourceSystem = "system"
	EventSourceUser   = "user"
)

var (
	eventSubscriptionsMu sync.RWMutex
	EventSubscriptions   = map[string]chan *Event{}
)

func EventInitialization() string {
	return `
		PRAGMA user_version = 1;
		CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
	    user TEXT NOT NULL,
	    host TEXT NOT NULL,
			app TEXT NOT NULL,
	    source TEXT NOT NULL,
	    type TEXT NOT NULL,
	    action TEXT NOT NULL,
	    timestamp DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		`
}

func EventSubscribe(name string) chan *Event {
	c := make(chan *Event, 10)
	eventSubscriptionsMu.Lock()
	EventSubscriptions[name] = c
	eventSubscriptionsMu.Unlock()
	return c
}

func EventUnsubscribe(name string) {
	eventSubscriptionsMu.Lock()
	if ch, ok := EventSubscriptions[name]; ok {
		close(ch)
		delete(EventSubscriptions, name)
	}
	eventSubscriptionsMu.Unlock()
}

// EventIndexes speeds up the stats queries, which all filter events by type
// and most by a timestamp range (all-time login count, GUI graphs, geo map).
// IF NOT EXISTS makes it safe to run on every startup; the first run builds
// the index over existing rows without changing them.
const EventIndexes = `CREATE INDEX IF NOT EXISTS idx_events_type_ts ON events(type, timestamp);`

type Event struct {
	ID        int       `json:"id"`
	User      string    `json:"user"`
	Host      string    `json:"host"`
	App       string    `json:"app"`
	Source    string    `json:"source"` // EventSource*
	Type      string    `json:"type"`
	Action    string    `json:"action"`
	Timestamp time.Time `json:"timestamp"`
}

func (e *Event) Save() error {
	insertStmt := `INSERT INTO events (user, host, app, source, type, action) VALUES (?, ?, ?, ?, ?, ?);`
	return db.MakeWrite(insertStmt, e.User, e.Host, e.App, e.Source, e.Type, e.Action)
}

// Publish fans e out to subscribers without blocking. If a subscriber's
// buffer is full the event is dropped for that subscriber (subscribers are
// UI notifications, and events are persisted separately via Save), so a slow
// consumer can never stall SSH sessions.
func (e *Event) Publish() {
	eventSubscriptionsMu.RLock()
	defer eventSubscriptionsMu.RUnlock()
	for _, c := range EventSubscriptions {
		select {
		case c <- e:
		default:
		}
	}
}

func EventQuery(query string, values ...any) ([]*Event, error) {
	rows, err := db.MakeQuery(query, values...)
	if err != nil {
		return nil, err
	}

	ret := []*Event{}

	defer rows.Close()
	for rows.Next() {
		e := &Event{}
		err = rows.Scan(&e.ID, &e.User, &e.Host, &e.App, &e.Source, &e.Type, &e.Action, &e.Timestamp)
		if err != nil {
			return nil, err
		}
		ret = append(ret, e)
	}

	return ret, nil
}

type EventCount struct {
	Value string
	Count int
}

func EventCountQuery(query string, values ...any) ([]*EventCount, error) {
	rows, err := db.MakeQuery(query, values...)
	if err != nil {
		return nil, err
	}

	ret := []*EventCount{}

	defer rows.Close()
	for rows.Next() {
		e := &EventCount{}
		err = rows.Scan(&e.Value, &e.Count)
		if err != nil {
			return nil, err
		}

		ret = append(ret, e)
	}

	return ret, nil
}
