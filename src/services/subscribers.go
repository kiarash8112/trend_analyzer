package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

type subscriberRecord struct {
	ChatID   int64  `json:"chat_id"`
	LastSlot string `json:"last_slot"`
}

// subscribersFile is the file's layout. The count is only there for people reading the file:
// reading ignores it and every write recomputes it.
type subscribersFile struct {
	SubscriberCount int                `json:"subscriber_count"`
	Subscribers     []subscriberRecord `json:"subscribers"`
}

// Subscribers is a JSON file of the chats that get the daily reminder.
// Each chat maps to the reminder slot it last received, so a restart never sends a slot twice.
// The file is the only copy: every call reads it, and every change rewrites it.
type Subscribers struct {
	mu   sync.Mutex // The poll and reminder loops both use the file.
	path string
}

// OpenSubscribers checks the file at path, creating it if it does not exist yet. Creating it
// now means it can be read right away, and a disk the bot cannot write to stops it at startup
// instead of failing the first /start.
func OpenSubscribers(path string) (*Subscribers, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s := &Subscribers{path: path}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		if err := s.write(map[int64]string{}); err != nil {
			return nil, err
		}
	}
	if _, err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

// Add subscribes a chat, counting slot as already received. Existing chats are left alone.
func (s *Subscribers) Add(chatID int64, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := chats[chatID]; ok {
		return nil
	}
	chats[chatID] = slot
	return s.write(chats)
}

// Remove unsubscribes a chat.
func (s *Subscribers) Remove(chatID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := chats[chatID]; !ok {
		return nil
	}
	delete(chats, chatID)
	return s.write(chats)
}

// Has reports whether a chat is subscribed.
func (s *Subscribers) Has(chatID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	if err != nil {
		return false, err
	}
	_, ok := chats[chatID]
	return ok, nil
}

// Count returns the number of subscribed chats.
func (s *Subscribers) Count() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	return len(chats), err
}

// Due returns the chats that have not received slot yet.
func (s *Subscribers) Due(slot string) ([]int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	if err != nil {
		return nil, err
	}
	var out []int64
	for _, id := range slices.Sorted(maps.Keys(chats)) {
		if chats[id] != slot {
			out = append(out, id)
		}
	}
	return out, nil
}

// MarkReminded records that a chat received slot. A chat that unsubscribed meanwhile stays out.
func (s *Subscribers) MarkReminded(chatID int64, slot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats, err := s.read()
	if err != nil {
		return err
	}
	if _, ok := chats[chatID]; !ok {
		return nil
	}
	chats[chatID] = slot
	return s.write(chats)
}

// read returns an error for a file it cannot parse, so a bad edit is never overwritten.
func (s *Subscribers) read() (map[int64]string, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil, err
	}
	var file subscribersFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("read %s: %w", s.path, err)
	}
	chats := make(map[int64]string, len(file.Subscribers))
	for _, r := range file.Subscribers {
		chats[r.ChatID] = r.LastSlot
	}
	return chats, nil
}

// write replaces the file in one step and syncs it, so a crash or power cut leaves either the
// old list or the new one, never part of a file.
func (s *Subscribers) write(chats map[int64]string) error {
	file := subscribersFile{SubscriberCount: len(chats), Subscribers: make([]subscriberRecord, 0, len(chats))}
	for _, id := range slices.Sorted(maps.Keys(chats)) {
		file.Subscribers = append(file.Subscribers, subscriberRecord{ChatID: id, LastSlot: chats[id]})
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}

	tmp := s.path + ".tmp"
	if err := writeSynced(tmp, append(data, '\n')); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(s.path))
}

// writeSynced creates the file for the bot's user only, because chat IDs are private.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// syncDir makes a rename survive a power cut.
func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
