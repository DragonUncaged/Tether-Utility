// Package settings is the desktop app's small JSON store: saved servers (the
// last 10), language, mode, keep-running, analytics, install id.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxServers is the vendor's cap ("the app saves the server (your last 10)").
const MaxServers = 10

// Server is one saved sharing device.
type Server struct {
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

// Settings is the persisted document.
type Settings struct {
	Version     int      `json:"version"`
	Servers     []Server `json:"servers"`
	Language    string   `json:"language,omitempty"`
	Mode        string   `json:"mode,omitempty"`
	KeepRunning bool     `json:"keepRunning,omitempty"`
	Analytics   bool     `json:"analytics,omitempty"`
	InstallID   string   `json:"installId,omitempty"`
}

// Store reads and writes the settings file atomically (temp file + rename).
type Store struct {
	Path string
	mu   sync.Mutex
}

// DefaultPath is os.UserConfigDir()/tetherlinkutility/settings.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tetherlinkutility", "settings.json"), nil
}

// Load returns the stored settings or a zero Settings when the file is missing.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var st Settings
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return Settings{Version: 1}, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		// A corrupted file must not brick the app: start fresh, keep the file for support.
		return Settings{Version: 1}, nil
	}
	st.migrate()
	return st, nil
}

// Save writes st atomically.
func (s *Store) Save(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	st.migrate()
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path) // atomic on POSIX and on Windows same-volume
}

// Remember saves a server: dedupe by host:port, move to front, cap at 10.
func (s *Settings) Remember(host string, port int, now time.Time) {
	out := make([]Server, 0, MaxServers)
	out = append(out, Server{Host: host, Port: port, LastUsedAt: now})
	for _, srv := range s.Servers {
		if srv.Host == host && srv.Port == port {
			continue
		}
		out = append(out, srv)
		if len(out) == MaxServers {
			break
		}
	}
	s.Servers = out
}

// Forget removes one server.
func (s *Settings) Forget(host string, port int) {
	out := s.Servers[:0]
	for _, srv := range s.Servers {
		if srv.Host == host && srv.Port == port {
			continue
		}
		out = append(out, srv)
	}
	s.Servers = out
}

// Last returns the most recently used server.
func (s *Settings) Last() (Server, bool) {
	if len(s.Servers) == 0 {
		return Server{}, false
	}
	return s.Servers[0], true
}

func (s *Settings) migrate() {
	if s.Version == 0 {
		s.Version = 1
	}
}
