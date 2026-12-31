package e2e

import (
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
// lets go around a VPN, and still notice everybody else.
func TestStrays(t *testing.T) {
	exempt := holders(permissionDump, aroundVPN)
	const phone, old = "192.168.16.1", "10.0.2.2:5000"
	for _, c := range []struct {
		name, flow string
		wrong      bool
	}{
		{"the tunnel", "wlan0 tcp 192.168.16.231 192.168.16.1:1080 uid=10207 opened=08:54:26.123", false},
		{"Play services", "wlan0 tcp 192.168.16.231 192.179.26.188:443 uid=10144 opened=08:54:26.123 port=47392 now=08:54:29.132", false},
		{"a shared user ID, as older versions print it", "wlan0 tcp 192.168.16.231 192.179.26.188:443 uid=10094 opened=08:54:26.123", false},
		{"the shell, which the probes run as", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=2000 opened=08:54:26.123", true},
		{"an app without the permission", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=10201 opened=08:54:26.123", true},
		{"an app that nobody knows", "wlan0 tcp 192.168.16.231 1.1.1.1:443 uid=? opened=08:54:26.123", true},
		{"UDP, which has no user ID", "wlan0 udp 192.168.16.231 1.1.1.1:443", true},
		{"a connection from before the VPN", "wlan0 tcp 10.0.2.16 " + old + " uid=2000 state=1 before=2000", true},
		{"lost packets", "MISSED 3", true},
	} {
		if wrong := strays("READY\n"+c.flow+"\n", phone, old, exempt); (len(wrong) > 0) != c.wrong {
			t.Errorf("%s: %s: got %q", c.name, c.flow, strings.Join(wrong, "; "))
		}
	}
}
