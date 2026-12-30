package share

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const maxMessages = 2000

// Attachment describes a file, image, or folder attached to a stream message.
type Attachment struct {
	Name      string `json:"name"`
	RelPath   string `json:"relPath"`
	Size      int64  `json:"size"`
	MimeType  string `json:"mimeType"`
	IsDir     bool   `json:"isDir"`
	FileCount int    `json:"fileCount,omitempty"`
	Kind      string `json:"kind"`
}

// Message represents a single card in the live transfer stream.
type Message struct {
	ID          string       `json:"id"`
	Type        string       `json:"type"` // "text" | "file" | "folder" | "mixed"
	Sender      string       `json:"sender"`
	SenderIP    string       `json:"senderIP"`
	ClientID    string       `json:"clientId,omitempty"`
	Text        string       `json:"text,omitempty"`
	Sensitive   bool         `json:"sensitive,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	CreatedAt   time.Time    `json:"createdAt"`
}

// MessageStore manages stream messages in memory with optional atomic disk persistence.
type MessageStore struct {
	mu          sync.RWMutex
	messages    []Message
	persist     bool
	historyFile string
}

// NewMessageStore creates a MessageStore. When persist is true, existing history is loaded.
func NewMessageStore(rootDir string, persist bool) (*MessageStore, error) {
	s := &MessageStore{
		messages:    make([]Message, 0, 64),
		persist:     persist,
		historyFile: filepath.Join(rootDir, MetaDirName, "history.json"),
	}
	if persist {
		raw, err := os.ReadFile(s.historyFile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if len(raw) > 0 {
			var loaded []Message
			if err := json.Unmarshal(raw, &loaded); err == nil {
				if len(loaded) > maxMessages {
					loaded = loaded[len(loaded)-maxMessages:]
				}
				s.messages = loaded
			}
		}
	}
	return s, nil
}

// SetPersistence updates the history file location and persistence flag of an
// existing store so hot config reloads keep the live messages in memory while
// honoring the latest storage root and persist setting.
func (s *MessageStore) SetPersistence(storageRoot string, persist bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	nextFile := filepath.Join(storageRoot, MetaDirName, "history.json")
	changed := s.persist != persist || s.historyFile != nextFile
	s.persist = persist
	s.historyFile = nextFile
	if changed && persist {
		_ = s.saveLocked()
	}
}

// Add appends a message, assigns ID and timestamp if missing, and persists if enabled.
func (s *MessageStore) Add(msg Message) (Message, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if msg.ID == "" {
		msg.ID = randomID(8)
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now()
	}
	s.messages = append(s.messages, msg)
	if len(s.messages) > maxMessages {
		s.messages = append([]Message(nil), s.messages[len(s.messages)-maxMessages:]...)
	}
	if s.persist {
		if err := s.saveLocked(); err != nil {
			return msg, err
		}
	}
	return msg, nil
}

// List returns a copy of all stored messages.
func (s *MessageStore) List() []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Message, len(s.messages))
	copy(out, s.messages)
	return out
}

// Delete removes a single message by ID (does not delete files on disk).
func (s *MessageStore) Delete(id string) bool {
	deleted, _ := s.DeleteOwned(id, func(Message) bool { return true })
	return deleted
}

// DeleteOwned atomically checks ownership before removing a single message.
// exists reports whether the ID was present, so callers can distinguish 404 from 403.
func (s *MessageStore) DeleteOwned(id string, canDelete func(Message) bool) (deleted, exists bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i := range s.messages {
		if s.messages[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, false
	}
	if canDelete == nil || !canDelete(s.messages[idx]) {
		return false, true
	}
	copy(s.messages[idx:], s.messages[idx+1:])
	// Zero vacated tail slot so GC can reclaim strings/attachments immediately.
	s.messages[len(s.messages)-1] = Message{}
	s.messages = s.messages[:len(s.messages)-1]
	if s.persist {
		_ = s.saveLocked()
	}
	return true, true
}

// Clear removes all stream messages (does not delete files on disk).
func (s *MessageStore) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messages = make([]Message, 0, 16)
	if s.persist {
		return s.saveLocked()
	}
	return nil
}

// AllowsPath reports whether cleanRel matches an attachment (or a file inside a folder attachment) in the live stream.
func (s *MessageStore) AllowsPath(cleanRel string) bool {
	target := strings.Trim(path.Clean(strings.ReplaceAll(cleanRel, "\\", "/")), "/")
	if target == "" || target == "." {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, msg := range s.messages {
		for _, att := range msg.Attachments {
			attPath := strings.Trim(path.Clean(strings.ReplaceAll(att.RelPath, "\\", "/")), "/")
			if attPath == "" || attPath == "." {
				continue
			}
			if target == attPath || (att.IsDir && strings.HasPrefix(target, attPath+"/")) {
				return true
			}
		}
	}
	return false
}

func (s *MessageStore) saveLocked() error {
	dir := filepath.Dir(s.historyFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.messages, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "history-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, s.historyFile)
}
