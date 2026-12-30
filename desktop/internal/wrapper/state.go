// Package wrapper is the session state machine that sits between the UI and
// the engine/helper. The UI is only allowed to render one of these states, and
// every error the user sees is one of the ErrorCode values below (matching the
// vendor's error.* i18n keys).
package wrapper

import (
	"errors"
	"time"
)

// Mode mirrors engine.Mode without importing it (keep the layering clean).
type Mode string

const (
	ModeTunnel Mode = "tunnel"
	ModeSystem Mode = "system"
	ModeLocal  Mode = "local"
)

// State is what the big button shows.
type State string

const (
	StateClosed  State = "closed"
	StateOpening State = "opening"
	StateOpen    State = "open"
	StateClosing State = "closing"
)

// ErrorCode mirrors the UI's error.<code> i18n keys.
type ErrorCode string

const (
	ErrNone             ErrorCode = ""
	ErrNoServers        ErrorCode = "no_servers"
	ErrNotFound         ErrorCode = "not_found"
	ErrBadAddress       ErrorCode = "bad_address"
	ErrProxyFailed      ErrorCode = "proxy_failed"
	ErrProxyUnsupported ErrorCode = "proxy_unsupported"
	ErrAdminCancelled   ErrorCode = "admin_cancelled"
	ErrTunnelFailed     ErrorCode = "tunnel_failed"
	ErrEngineFailed     ErrorCode = "engine_failed"
	ErrEngineStopped    ErrorCode = "engine_stopped"
	ErrTunnelStopped    ErrorCode = "tunnel_stopped"
	ErrRestoreFailed    ErrorCode = "restore_failed"
	ErrCancelled        ErrorCode = "cancelled"
	ErrUnknown          ErrorCode = "unknown"
)

// Error lets an ErrorCode travel as a normal Go error (errors.Is compares by value).
func (c ErrorCode) Error() string { return string(c) }

// ErrBadTransition is returned when the UI tries an illegal state change.
var ErrBadTransition = errors.New("wrapper: bad state transition")

// Session is the serialisable status the UI polls (Status()).
type Session struct {
	State   State     `json:"state"`
	Mode    Mode      `json:"mode"`
	Host    string    `json:"host,omitempty"`
	Port    int       `json:"port,omitempty"`
	Lost    bool      `json:"lost,omitempty"`    // phone stopped answering; tunnel still up
	Stopped bool      `json:"stopped,omitempty"` // engine died; tunnel objects still held
	Since   time.Time `json:"since,omitempty"`   // when Opened() happened -> "Open for"
	Error   ErrorCode `json:"errorCode,omitempty"`
}

// NewSession returns a closed session.
func NewSession() *Session { return &Session{State: StateClosed} }

// IsOpen reports whether the tunnel is up (lost/stopped are sub-states of open).
func (s *Session) IsOpen() bool { return s.State == StateOpen }

// Busy reports opening/closing (UI disables the controls).
func (s *Session) Busy() bool { return s.State == StateOpening || s.State == StateClosing }

// BeginOpen: closed -> opening. Validates the address the same way probe does.
func (s *Session) BeginOpen(host string, port int, mode Mode) error {
	if s.State != StateClosed {
		return ErrBadTransition
	}
	if host == "" || port < 1 || port > 65535 {
		return ErrBadAddress
	}
	if mode != ModeTunnel && mode != ModeSystem && mode != ModeLocal {
		return ErrBadTransition
	}
	s.State = StateOpening
	s.Mode, s.Host, s.Port = mode, host, port
	s.Lost, s.Stopped = false, false
	s.Error = ErrNone
	s.Since = time.Time{}
	return nil
}

// Opened: opening -> open.
func (s *Session) Opened(now time.Time) error {
	if s.State != StateOpening {
		return ErrBadTransition
	}
	s.State = StateOpen
	s.Since, s.Error = now, ErrNone
	return nil
}

// Fail ends an in-flight open (or an open tunnel) with an error code and
// returns to closed. It is safe to call in any state.
func (s *Session) Fail(code ErrorCode) {
	s.State = StateClosed
	s.Lost, s.Stopped = false, false
	s.Since = time.Time{}
	s.Error = code
}

// MarkLost sets the "phone is not answering" sub-state; only meaningful while
// open — the tunnel stays up and traffic stops (no fallback).
func (s *Session) MarkLost(v bool) {
	if s.State == StateOpen {
		s.Lost = v
	}
}

// MarkStopped sets the "engine died" sub-state while open.
func (s *Session) MarkStopped(v bool) {
	if s.State == StateOpen {
		s.Stopped = v
	}
}

// BeginClose: open/opening -> closing (the UI disables the button until Closed).
func (s *Session) BeginClose() error {
	if s.State != StateOpen && s.State != StateOpening {
		return ErrBadTransition
	}
	s.State = StateClosing
	return nil
}

// Closed: closing -> closed.
func (s *Session) Closed() {
	s.State = StateClosed
	s.Lost, s.Stopped = false, false
	s.Since = time.Time{}
}
