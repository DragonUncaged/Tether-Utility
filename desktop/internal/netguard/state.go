// Package netguard saves, changes, checks and restores the DNS and IPv6
// settings that whole-computer mode has to touch.
//
// The rule that keeps people's networks working: the original settings are on
// disk before anything changes, a saved state is never overwritten, and it is
// deleted only after the restored settings were read back and match.
//
// Nothing here is guarded by build tags, so the tests for all three systems run
// on any of them.
package netguard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// ErrPending means the settings from an earlier session were never restored.
var ErrPending = errors.New("netguard: the network settings from an earlier session have not been restored yet")

const stateVersion = 1

// State is everything needed to put the network settings back. It holds no
// passwords and no addresses of visited sites.
type State struct {
	Version    int         `json:"version"`
	Platform   string      `json:"platform"`
	SavedAt    time.Time   `json:"savedAt"`
	BootID     string      `json:"bootId,omitempty"` // Linux: to tell whether the computer restarted since
	Links      []Link      `json:"links"`
	ResolvConf *ResolvConf `json:"resolvConf,omitempty"` // Linux without systemd-resolved
}

// Link is one network interface's original settings.
type Link struct {
	Name    string   `json:"name"`              // wlan0, en0, or the Windows adapter name
	Index   int      `json:"index,omitempty"`   // Linux: the interface's number, never reused before a restart
	Service string   `json:"service,omitempty"` // macOS network service, such as "Wi-Fi"
	GUID    string   `json:"guid,omitempty"`    // Windows adapter id, which survives a rename
	DNS     []string `json:"dns,omitempty"`     // servers set by hand; empty means automatic
	IPv6    string   `json:"ipv6,omitempty"`    // the platform's own word for the setting

	Addrs6  []string `json:"addrs6,omitempty"`  // Linux: static addresses, lost when IPv6 is turned off
	Routes6 []string `json:"routes6,omitempty"` // Linux: static routes, likewise
	Manual6 []string `json:"manual6,omitempty"` // macOS: address, prefix length, router
}

// ResolvConf is the original /etc/resolv.conf.
type ResolvConf struct {
	Missing bool   `json:"missing,omitempty"`
	Symlink string `json:"symlink,omitempty"` // the target, when it was a link
	Content []byte `json:"content,omitempty"`
	Mode    uint32 `json:"mode,omitempty"`
}

// Guard is one operating system's implementation.
type Guard interface {
	// Snapshot reads the current settings of the named interfaces. It changes
	// nothing, and fails if it meets something it would not know how to restore.
	Snapshot(ifaces []string) (State, error)
	// Apply points DNS at the tunnel, turns IPv6 off, and reads both back.
	Apply(st State, dns string) error
	// Restore puts st back and reads it back. It can be repeated safely. Where it
	// cannot tell whether an adapter is still the same one, it writes nothing to
	// it and returns an error.
	Restore(st State) error
}

// Runner runs a command and returns its standard output.
type Runner func(name string, args ...string) (string, error)

// New returns the implementation for goos.
func New(goos string, run Runner) (Guard, error) {
	switch goos {
	case "linux":
		return &linuxGuard{root: "/", run: run}, nil
	case "darwin":
		return &macGuard{run: run}, nil
	case "windows":
		return &windowsGuard{run: run}, nil
	}
	return nil, fmt.Errorf("netguard: %s is not supported", goos)
}

func newState(platform string) State {
	return State{Version: stateVersion, Platform: platform, SavedAt: time.Now().UTC().Truncate(time.Second)}
}

// Store keeps one State on disk.
type Store struct{ Path string }

// Pending returns the saved state, or nil when there is none. A file that
// exists but cannot be used is an error, never "nothing to restore".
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
		return nil, fmt.Errorf("netguard: %s is damaged: %w", s.Path, err)
	}
	if st.Version != stateVersion {
		return nil, fmt.Errorf("netguard: %s has unknown version %d", s.Path, st.Version)
	}
	if st.Platform != runtime.GOOS {
		return nil, fmt.Errorf("netguard: %s was written on %s", s.Path, st.Platform)
	}
	return &st, nil
}

// Save writes the state so that it survives a power cut, and returns ErrPending
// instead of replacing an existing one.
func (s *Store) Save(st State) error {
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".restore-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	// Readable by everyone, so "status" works without admin rights.
	err = errors.Join(err, tmp.Chmod(0o644), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	// Unlike a rename, a hard link fails when the name is already taken.
	if err := os.Link(tmp.Name(), s.Path); err != nil {
		if errors.Is(err, os.ErrExist) {
			return ErrPending
		}
		return err
	}
	syncDir(dir)
	return nil
}

// Clear removes the state. Call it only after Restore succeeded.
func (s *Store) Clear() error {
	err := os.Remove(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	syncDir(filepath.Dir(s.Path))
	return err
}

// syncDir makes a new or removed directory entry durable where the system
// supports it. Windows does not, and has no need to.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}
