package services

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // Pure Go driver, so the bot builds and deploys without cgo.
)

// WAL keeps readers and the writer out of each other's way. synchronous(FULL) syncs every
// commit to disk, so a subscriber the bot has saved survives a process crash or a power cut.
const subscribersPragmas = "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"

const subscribersSchema = `CREATE TABLE IF NOT EXISTS subscribers (
	chat_id   INTEGER PRIMARY KEY,
	last_slot TEXT NOT NULL
)`

// Subscribers is a SQLite table of the chats that get the daily reminder.
// Each chat maps to the reminder slot it last received, so a restart never sends a slot twice.
type Subscribers struct {
	db *sql.DB
}

// OpenSubscribers opens the database at path, creating it if it does not exist yet.
func OpenSubscribers(path string) (*Subscribers, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// Create the file first: chat IDs are private, and SQLite's WAL files copy its mode.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", path+subscribersPragmas)
	if err != nil {
		return nil, err
	}
	// One connection: the bot has little traffic and this rules out write contention.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(subscribersSchema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Subscribers{db: db}, nil
}

// Close closes the database.
func (s *Subscribers) Close() error {
	return s.db.Close()
}

// Add subscribes a chat, counting slot as already received. Existing chats are left alone.
func (s *Subscribers) Add(chatID int64, slot string) error {
	_, err := s.db.Exec(`INSERT INTO subscribers (chat_id, last_slot) VALUES (?, ?)
		ON CONFLICT (chat_id) DO NOTHING`, chatID, slot)
	return err
}

// Remove unsubscribes a chat.
func (s *Subscribers) Remove(chatID int64) error {
	_, err := s.db.Exec(`DELETE FROM subscribers WHERE chat_id = ?`, chatID)
	return err
}

// Has reports whether a chat is subscribed.
func (s *Subscribers) Has(chatID int64) (bool, error) {
	var has bool
	err := s.db.QueryRow(`SELECT EXISTS (SELECT 1 FROM subscribers WHERE chat_id = ?)`, chatID).Scan(&has)
	return has, err
}

// Count returns the number of subscribed chats.
func (s *Subscribers) Count() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM subscribers`).Scan(&n)
	return n, err
}

// Due returns the chats that have not received slot yet.
func (s *Subscribers) Due(slot string) ([]int64, error) {
	rows, err := s.db.Query(`SELECT chat_id FROM subscribers WHERE last_slot <> ? ORDER BY chat_id`, slot)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// MarkReminded records that a chat received slot. A chat that unsubscribed meanwhile stays out.
func (s *Subscribers) MarkReminded(chatID int64, slot string) error {
	_, err := s.db.Exec(`UPDATE subscribers SET last_slot = ? WHERE chat_id = ?`, slot, chatID)
	return err
}
