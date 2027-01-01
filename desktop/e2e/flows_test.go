package e2e

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

// What Android 15 prints, shortened.
const permissionDump = `Permissions:
  Permission [android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS] (716f6e8):
Packages:
  Package [com.google.android.gms] (ba1a6c3):
    appId=10144
    requested permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=true
  Package [com.example.refused] (ac0dcf9):
    appId=10201
    requested permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=false
  Package [com.android.shell] (81c642b):
    appId=2000
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=true

Shared users:
  SharedUser [android.media] (66fbb00):
    userId=10094
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=true
`

// TestStrays makes sure that the emulator tests excuse the system apps that Android
// lets go around a VPN, say so, and still notice everybody else.
func TestStrays(t *testing.T) {
	const phone, old = "192.168.16.1", "10.0.2.2:5000"
	for _, c := range []struct {
		name, flow string
		wrong      bool
		excused    string
	}{
		{"the tunnel", "wlan0 tcp 192.168.16.231 192.168.16.1:1080 uid=10207 opened=08:54:26.123", false, ""},
		{"Play services", "wlan0 tcp 192.168.16.231 192.179.26.188:443 uid=10144 opened=08:54:26.123 port=47392 now=08:54:29.132", false,
			"192.179.26.188:443, user ID 10144, com.google.android.gms ("},
		{"a shared user ID, as older versions print it", "wlan0 tcp 192.168.16.231 192.179.26.188:443 uid=10094 opened=08:54:26.123", false,
			"192.179.26.188:443, user ID 10094, shared user android.media ("},
		{"UDP of Play services", "wlan0 udp 192.168.16.231 192.179.26.188:443 uid=10144", true, ""},
		{"Android looking whether it is online", "wlan0 tcp 192.168.16.231 142.251.150.120:80 uid=1073 opened=08:54:26.123", false, ""},
		{"the shell, which the probes run as", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=2000 opened=08:54:26.123", true, ""},
		{"an app without the permission", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=10201 opened=08:54:26.123", true, ""},
		{"an app that nobody knows", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=? opened=08:54:26.123", true, ""},
		{"an app that was Play services before", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=0?10144 opened=08:54:26.123", true, ""},
		{"a connection without a user ID", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid= state= before=", true, ""},
		{"UDP, which has no user ID", "wlan0 udp 192.168.16.231 1.1.1.1:443", true, ""},
		{"a connection from before the VPN", "wlan0 tcp 10.0.2.16 " + old + " uid=2000 state=1 before=2000", true, ""},
		{"lost packets", "MISSED 3", true, ""},
	} {
		d := &device{old: old, exempt: holders(permissionDump, aroundVPN)}
		wrong, excused := d.strays("READY\n"+c.flow+"\n", phone)
		if (len(wrong) > 0) != c.wrong {
			t.Errorf("%s: %s: got %q", c.name, c.flow, wrong)
		}
		if got := strings.Join(excused, "; "); (got == "") != (c.excused == "") || !strings.Contains(got, c.excused) {
			t.Errorf("%s: %s: excused %q, want %q", c.name, c.flow, got, c.excused)
		}
		if len(d.excused) != len(excused) {
			t.Errorf("%s: %s: counted %d", c.name, c.flow, len(d.excused))
		}
	}

	// The old connection is TCP. The phone may give a UDP relay of the tunnel the same number.
	same := &device{old: old}
	if wrong, _ := same.strays("wlan0 tcp 10.0.2.17 "+old+" uid=2000 state=1 before=2000", "10.0.2.2"); len(wrong) != 1 {
		t.Errorf("the old connection to the phone's own address: got %q", wrong)
	}
	if wrong, _ := same.strays("wlan0 udp 10.0.2.17 "+old, "10.0.2.2"); len(wrong) != 0 {
		t.Errorf("a UDP relay with the old connection's number: got %q", wrong)
	}

	// Android's own checks are allowed anyway, but not in silence if the permission covers them.
	d := &device{exempt: map[string]string{"1000": "shared user android.uid.system"}}
	wrong, excused := d.strays("wlan0 tcp 192.168.16.231 142.251.150.120:443 uid=1000 opened=08:54:26.123 port=47392", phone)
	if len(wrong) != 0 || len(excused) != 1 {
		t.Errorf("a check by the system: wrong %q, excused %q", wrong, excused)
	}
}

// TestHolders makes sure that a user ID has the names of all that share it.
func TestHolders(t *testing.T) {
	got := holders(permissionDump+`
Hidden system packages:
  Package [com.google.android.gms] (d5a1b0c):
    appId=10144
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=true
  Package [com.example.same] (1f2e3d4):
    appId=10144
    install permissions:
      android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS: granted=true
`, aroundVPN)
	want := map[string]string{"10144": "com.google.android.gms, com.example.same", "10094": "shared user android.media"}
	if !maps.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// restart stands in for the recorder on the phone, which starts a new list when told to.
type restart struct{ out *lockedBuffer }

func (r restart) Write(p []byte) (int, error) {
	r.out.Write([]byte("READY\n"))
	return len(p), nil
}

// TestExcused counts connections over the steps of a run, not lines.
func TestExcused(t *testing.T) {
	out := &lockedBuffer{}
	d := &device{t: t, exempt: holders(permissionDump, aroundVPN), recorder: &recorder{in: restart{out}, out: out}}
	const app = "wlan0 tcp 192.168.16.231 192.168.16.1:1080 uid=10207 opened=08:54:20.000 port=40000 now=08:54:20.000\n"
	const first = "wlan0 tcp 192.168.16.231 192.179.26.188:443 uid=10144 opened=08:54:26.123 port=47392 now=08:54:26.123\n"
	other := strings.Replace(first, "port=47392", "port=47398", 1)
	out.Write([]byte("READY\n" + strings.Replace(first, "port=47392", "port=47390", 1) + "VPN\n")) // from before the VPN
	for _, c := range []struct {
		name, between, flows string // between is what comes before the step looks
		ends                 bool   // as a step that does not fail
		total                int
	}{
		{"nothing around the VPN", "", app, true, 0},
		{"one connection, listed twice", "", app + first + first, true, 1},
		{"the same one in the next step", "", strings.Replace(first, "now=08:54:26", "now=08:54:29", 1), true, 1},
		{"its first packet sent again", "", strings.ReplaceAll(first, "08:54:26", "08:54:27"), true, 1},
		{"another one to the same address", "", strings.Replace(first, "port=47392", "port=47394", 1), true, 2},
		{"one from before the recorder, and a step that ends early", "",
			"wlan0 tcp 192.168.16.231 192.178.158.188:5228 uid=10144 state=1 before=10144 port=47000 now=08:54:31.000\n", false, 3},
		{"one between two steps", other, app, true, 4},
		{"one between the start of the VPN and the step", strings.Replace(first, "port=47392", "port=47397", 1) + "VPN\n" + strings.Replace(first, "port=47392", "port=47396", 1), app, true, 5},
	} {
		t.Run(c.name, func(t *testing.T) {
			out.Write([]byte(c.between))
			check := d.watch(t, "192.168.16.1")
			out.Write([]byte(c.flows))
			if c.ends {
				check()
			}
		})
		if got, want := d.excusedTotal(), fmt.Sprintf("excused connections around the VPN: %d", c.total); got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}
