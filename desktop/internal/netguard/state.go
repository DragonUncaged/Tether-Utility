// Package netguard saves, applies, verifies and restores the OS network
// settings a "Whole computer" (TUN) session changes: DNS, IPv6 and (macOS) the
// per-service settings.
//
// The state file is the safety net: it is written BEFORE anything changes and
// only deleted after a verified restore. If the app or the helper dies, the
// next start (or the OS-level recovery task) reads it and puts things back.
//
// This file is platform-neutral; the per-OS command builders live in
// netguard_linux.go / netguard_darwin.go / netguard_windows.go.
package netguard

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ErrPending means a state file from an earlier session still exists.
var ErrPending = errors.New("netguard: a pending restore state already exists")

// State is the snapshot needed to restore the machine.
type State struct {
	Platform    string   `json:"platform"`             // linux | darwin | windows
	Interface   string   `json:"interface"`            // uplink name (en0, Wi-Fi) or GUID (Windows)
	DNSServers  []string `json:"dnsServers,omitempty"` // empty => was DHCP / automatic
	DNSMode     string   `json:"dnsMode,omitempty"`    // linux: "resolved" | "resolvconf"
	IPv6Enabled bool     `json:"ipv6Enabled"`          // was IPv6 on the uplink before we disabled it?
	TUNName     string   `json:"tunName,omitempty"`    // e.g. utun7 / tun0 (needs TUNName for resolvectl revert)
}

// Store persists one pending State (the vendor's network-restore.txt).
type Store struct {
	Path string
}

// Pending returns the saved state, or (nil, nil) when there is none.
func (s *Store) Pending() (*State, error) {
	b, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st State
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

// Save writes the state atomically. It REFUSES to overwrite an existing
// pending state (that file may be the only record of the original settings —
// never clobber it; restore first, then try again).
func (s *Store) Save(st State) error {
	if _, err := os.Stat(s.Path); err == nil {
		return ErrPending
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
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
	return os.Rename(tmp, s.Path)
}

// Clear removes the state file (call ONLY after a verified restore).
func (s *Store) Clear() error {
	err := os.Remove(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
