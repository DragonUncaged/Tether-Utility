package netguard

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSavePendingClear(t *testing.T) {
	st := &Store{Path: filepath.Join(t.TempDir(), "network-restore.txt")}

	// Nothing pending yet.
	p, err := st.Pending()
	if err != nil || p != nil {
		t.Fatalf("Pending on empty = %+v, %v", p, err)
	}

	want := State{
		Platform:    "linux",
		Interface:   "wlan0",
		DNSServers:  []string{"192.168.1.1"},
		DNSMode:     "resolved",
		IPv6Enabled: true,
		TUNName:     "tun0",
	}
	if err := st.Save(want); err != nil {
		t.Fatal(err)
	}

	got, err := st.Pending()
	if err != nil || got == nil {
		t.Fatalf("Pending after Save = %+v, %v", got, err)
	}
	if got.Platform != want.Platform || got.Interface != want.Interface || got.DNSMode != want.DNSMode ||
		!got.IPv6Enabled || got.TUNName != want.TUNName || len(got.DNSServers) != 1 || got.DNSServers[0] != "192.168.1.1" {
		t.Fatalf("round trip mismatch: %+v", got)
	}

	// A second Save must refuse to overwrite the pending state.
	if err := st.Save(State{Platform: "linux"}); !errors.Is(err, ErrPending) {
		t.Fatalf("second Save = %v, want ErrPending", err)
	}

	// Clear, then it can be saved again.
	if err := st.Clear(); err != nil {
		t.Fatal(err)
	}
	if p, err := st.Pending(); err != nil || p != nil {
		t.Fatalf("Pending after Clear = %+v, %v", p, err)
	}
	if err := st.Save(want); err != nil {
		t.Fatalf("Save after Clear: %v", err)
	}
	if err := st.Clear(); err != nil {
		t.Fatal(err)
	}
}

func TestClearMissingIsOK(t *testing.T) {
	st := &Store{Path: filepath.Join(t.TempDir(), "missing.txt")}
	if err := st.Clear(); err != nil {
		t.Fatalf("Clear on missing file: %v", err)
	}
}
