package wrapper

import (
	"errors"
	"testing"
	"time"
)

func TestHappyPath(t *testing.T) {
	s := NewSession()
	if s.State != StateClosed || s.IsOpen() {
		t.Fatalf("new session = %+v", s)
	}
	if err := s.BeginOpen("192.168.43.1", 1080, ModeTunnel); err != nil {
		t.Fatal(err)
	}
	if s.State != StateOpening || !s.Busy() {
		t.Fatalf("after BeginOpen: %+v", s)
	}
	now := time.Now()
	if err := s.Opened(now); err != nil {
		t.Fatal(err)
	}
	if !s.IsOpen() || s.Since.IsZero() || s.Error != ErrNone {
		t.Fatalf("after Opened: %+v", s)
	}
	if err := s.BeginClose(); err != nil {
		t.Fatal(err)
	}
	if s.State != StateClosing {
		t.Fatalf("after BeginClose: %+v", s)
	}
	s.Closed()
	if s.State != StateClosed || s.IsOpen() {
		t.Fatalf("after Closed: %+v", s)
	}
}

func TestBadTransitions(t *testing.T) {
	s := NewSession()
	// closed -> close without open
	if err := s.BeginClose(); !errors.Is(err, ErrBadTransition) {
		t.Errorf("BeginClose on closed: %v", err)
	}
	// closed -> open twice
	if err := s.BeginOpen("10.0.0.1", 1080, ModeLocal); err != nil {
		t.Fatal(err)
	}
	if err := s.BeginOpen("10.0.0.1", 1080, ModeLocal); !errors.Is(err, ErrBadTransition) {
		t.Errorf("second BeginOpen: %v", err)
	}
	// opening -> Opened twice
	if err := s.Opened(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.Opened(time.Now()); !errors.Is(err, ErrBadTransition) {
		t.Errorf("second Opened: %v", err)
	}
}

func TestBadAddress(t *testing.T) {
	s := NewSession()
	if err := s.BeginOpen("", 1080, ModeTunnel); !errors.Is(err, ErrBadAddress) {
		t.Errorf("empty host: %v", err)
	}
	if err := s.BeginOpen("10.0.0.1", 0, ModeTunnel); !errors.Is(err, ErrBadAddress) {
		t.Errorf("port 0: %v", err)
	}
	if err := s.BeginOpen("10.0.0.1", 70000, ModeTunnel); !errors.Is(err, ErrBadAddress) {
		t.Errorf("port 70000: %v", err)
	}
	if err := s.BeginOpen("10.0.0.1", 1080, Mode("bogus")); !errors.Is(err, ErrBadTransition) {
		t.Errorf("bad mode: %v", err)
	}
}

// Fail() from any state must land in closed with the code visible to the UI.
func TestFailFromOpening(t *testing.T) {
	s := NewSession()
	s.BeginOpen("10.0.0.1", 1080, ModeTunnel)
	s.Fail(ErrAdminCancelled)
	if s.State != StateClosed || s.Error != ErrAdminCancelled {
		t.Fatalf("after Fail: %+v", s)
	}
}

func TestLostAndStoppedOnlyWhileOpen(t *testing.T) {
	s := NewSession()
	s.MarkLost(true)
	s.MarkStopped(true)
	if s.Lost || s.Stopped {
		t.Fatalf("flags set while closed: %+v", s)
	}
	s.BeginOpen("10.0.0.1", 1080, ModeTunnel)
	s.Opened(time.Now())
	s.MarkLost(true)
	if !s.Lost || !s.IsOpen() {
		t.Fatalf("lost flag not set (tunnel should stay open): %+v", s)
	}
	s.MarkLost(false)
	s.MarkStopped(true)
	if s.Lost || !s.Stopped {
		t.Fatalf("stopped flag: %+v", s)
	}
	// Closing clears the flags.
	s.BeginClose()
	s.Closed()
	if s.Lost || s.Stopped || !s.Since.IsZero() {
		t.Fatalf("flags not cleared by Closed: %+v", s)
	}
}
