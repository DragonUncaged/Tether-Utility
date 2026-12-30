package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
)

// systemDir holds what whole-computer mode needs across restarts. It is one
// fixed place, whoever runs the command, and only an admin can write to it: the
// engine started from here runs with admin rights, and "restore" trusts the
// saved settings.
func systemDir() string {
	if d := os.Getenv(brand.EnvPrefix + "STATE_DIR"); d != "" {
		return d
	}
	switch runtime.GOOS {
	case "darwin":
		return "/Library/Application Support/" + brand.ID
	case "windows":
		return filepath.Join(os.Getenv("ProgramFiles"), brand.ID)
	}
	return "/var/lib/" + brand.ID
}

// userDir holds the engine and the session records of local mode.
func userDir() (string, error) {
	if d := os.Getenv(brand.EnvPrefix + "CACHE_DIR"); d != "" {
		return d, nil
	}
	d, err := os.UserCacheDir()
	return filepath.Join(d, brand.ID), err
}

func stateStore() *netguard.Store {
	return &netguard.Store{Path: filepath.Join(systemDir(), "network-restore.json")}
}

func lockPath() string { return filepath.Join(systemDir(), "tunnel.lock") }

func tunnelSessionPath() string { return filepath.Join(systemDir(), "session.json") }

// session describes a running connection for "status" and "restore". It holds
// no username and no password.
type session struct {
	Mode      string    `json:"mode"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	LocalPort int       `json:"localPort,omitempty"`
	PID       int       `json:"pid"`
	EnginePID int       `json:"enginePid"`
	Engine    string    `json:"engine"`
	Since     time.Time `json:"since"`
}

func (s session) write(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func readSession(path string) (*session, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s session
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", path, err)
	}
	return &s, nil
}

func (s session) engineRunning() bool { return s.EnginePID > 0 && proc.Runs(s.EnginePID, s.Engine) }
