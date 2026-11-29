package storage

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
)

type UserURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

type Memory struct {
	mu      sync.RWMutex
	byShort map[string]string    // short id -> original url
	byUser  map[string][]UserURL // user id -> его ссылки
}

func New() *Memory {
	return &Memory{
		byShort: make(map[string]string),
		byUser:  make(map[string][]UserURL),
	}
}

func genID() string {
	b := make([]byte, 3)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Add сохраняет связь и привязывает ссылку к пользователю,
// возвращает полный короткий url.
func (m *Memory) Add(original, userID, base string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	// id не должен пересекаться с существующими
	var id string
	for {
		id = genID()
		if _, ok := m.byShort[id]; !ok {
			break
		}
	}

	short := base + "/" + id
	m.byShort[id] = original
	m.byUser[userID] = append(m.byUser[userID], UserURL{
		ShortURL:    short,
		OriginalURL: original,
	})
	return short
}

func (m *Memory) Lookup(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.byShort[id]
	return u, ok
}

func (m *Memory) ListForUser(userID string) []UserURL {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := m.byUser[userID]
	if len(list) == 0 {
		return nil
	}
	out := make([]UserURL, len(list))
	copy(out, list)
	return out
}