package e2e

import (
	"bytes"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A password with everything that could trip up the engine's settings file.
const trickyPass = `p"w\ #:{}%'x`

// What the connect screen says while there is no connection.
const idle = "tap “Connect”"

// The way there from the start screen.
const otherPhone = "Use another phone's internet"

// freePorts returns the ports from first to last that nothing listens on.
func freePorts(t *testing.T, first, last int) (free []int) {
	for port := first; port <= last; port++ {
		if l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			l.Close()
			free = append(free, port)
		}
	}
	if len(free) < last-first+1 {
		t.Fatalf("ports %d to %d have to be free, or the app may find something else there", first, last)
	}
	return free
}

// TestAndroidConnect connects the real app on an emulator to a stand-in for the
// sharing phone on this computer, which the emulator sees as 10.0.2.2.
func TestAndroidConnect(t *testing.T) {
	need(t, "android")
	d := newDevice(t, "TETHER_ANDROID")
	t.Cleanup(func() { t.Log(d.excusedTotal()) }) // the first one runs last
	d.install(t)
	d.record(t)

	// This computer is the gateway of the emulator's Wi-Fi, as a phone is on its hotspot.
	ports := freePorts(t, 1080, 1089)
	// Closing it waits for connections that are being made, also to where nobody is.
	dial := func(network, addr string) (net.Conn, error) { return net.DialTimeout(network, addr, 5*time.Second) }
	listen := func(port int) *socks5test.Server {
		s, err := socks5test.Listen(socks5test.Options{
			User: "tu-test", Pass: trickyPass, Addr: fmt.Sprintf("127.0.0.1:%d", port), Dial: dial,
		})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	port := ports[0]
	phone := listen(port)
	defer func() { phone.Close() }()
	asked := func(cmd byte, host string, port int) bool {
		for _, r := range phone.Requests() {
			if r.Cmd == cmd && (host == "" || r.Host == host) && (port == 0 || r.Port == port) {
				return true
			}
		}
		return false
	}
	ok, fails := d.works, d.fails

	d.open()
	d.waitText(20*time.Second, otherPhone)
	d.screenshot("connect-entry")
	d.tap(otherPhone)
	login := func(pass string) { d.fill("tu-test", pass) } // the first two fields then

	whole := t
	step := func(name string, f func(t *testing.T)) {
		if !t.Failed() {
			t.Run(name, func(t *testing.T) { d.t = t; f(t); d.t = t })
			d.t = t
		}
	}

	step("a refused VPN permission is reported", func(t *testing.T) {
		d.waitText(10*time.Second, idle)
		d.screenshot("connect-start")
		for _, s := range d.texts() {
			if slices.Contains([]string{"Username", "Address", "Port"}, s) {
				t.Errorf("it asks for %q, which nobody needs yet", s)
			}
		}
		d.tap("Connect")
		d.waitText(10*time.Second, "Connection request")
		d.screenshot("connect-permission")
		d.tap("Cancel")
		d.waitText(10*time.Second, "Android did not allow the VPN")
	})

	step("a login is asked for once the phone wants one", func(t *testing.T) {
		d.tap("Connect")
		d.waitText(10*time.Second, "Connection request")
		d.tap("OK")
		d.waitText(20*time.Second, "The other phone wants a username and password")
		d.screenshot("connect-login-wanted")
	})

	step("a wrong password is refused", func(t *testing.T) {
		login("wrong")
		d.tap("Connect")
		d.waitText(20*time.Second, "refused the username or password")
		d.screenshot("connect-wrong-password")
		if d.hasTunnel() {
			t.Error("there is a VPN all the same")
		}
	})

	step("everything goes through the other phone", func(t *testing.T) {
		ok(t, "http http://example.com/") // the emulator is online without the VPN
		d.busy(whole)
		before := d.sniff()
		time.Sleep(time.Second)
		if flows := before.stop(); !strings.Contains(flows, d.old) || !strings.Contains(flows, "192.0.2.1:9") {
			t.Errorf("the app that is online is not in the list, so it is worth nothing:\n%s", flows)
		}
		login(trickyPass)
		d.tap("Connect")
		d.waitText(20*time.Second, "All apps on this phone")
		check := d.watch(t, "10.0.2.2")
		d.screenshot("connect-connected")
		if len(d.shell("dumpsys vpn_management | grep -i "+appID)) == 0 {
			t.Error("Android does not know about the VPN")
		}

		ok(t, "http http://example.com/")
		ok(t, "http https://www.wikipedia.org/")
		ok(t, "dns tether-udp-test.example.com 1.0.0.1")
		if !asked(3, "", 0) {
			t.Error("no UDP went through the phone")
		}
		if !asked(1, "", 80) || !asked(1, "", 443) {
			t.Errorf("the phone was asked for %v", phone.Requests())
		}
		// Android's own resolver, which most apps use.
		if out := d.shell("su shell ping -c 1 -W 1 tether-system-test.example.org"); !strings.Contains(out, "nknown host") {
			t.Errorf("a name that does not exist: %s", out)
		}
		if out := d.shell("su shell ping -c 1 -W 1 example.net"); !strings.Contains(out, "PING example.net (") {
			t.Errorf("a name that exists: %s", out)
		}

		fails(t, "send tcp6 [2606:4700:4700::1111]:443")
		fails(t, "send udp6 [2606:4700:4700::1111]:53")
		if flows := check(); !strings.Contains(flows, fmt.Sprintf("10.0.2.2:%d", port)) {
			t.Errorf("the packets to the proxy are not in the list, so it is worth nothing:\n%s", flows)
		}
	})

	step("there is no way to share meanwhile", func(t *testing.T) {
		check := d.watch(t, "10.0.2.2")
		d.shell("input keyevent KEYCODE_HOME")
		d.open()
		d.waitText(10*time.Second, "All apps on this phone")
		for _, s := range d.texts() {
			if slices.Contains([]string{"Start sharing", "Open hotspot settings", "Back"}, s) {
				t.Errorf("it offers %q", s)
			}
		}
		check()
	})

	step("nothing gets out when the other phone disappears", func(t *testing.T) {
		check := d.watch(t, "10.0.2.2")
		phone.Close()
		d.waitText(80*time.Second, "No internet from the other phone") // it looks once a minute
		d.screenshot("connect-blocked")
		fails(t, "http http://example.com/")
		fails(t, "dns tether-lost-test.example.com 1.0.0.1")
		fails(t, "send tcp6 [2606:4700:4700::1111]:443")
		if !d.hasTunnel() {
			t.Error("the VPN is gone, so traffic is free to go elsewhere")
		}
		check()
	})

	step("it continues when the other phone is back", func(t *testing.T) {
		check := d.watch(t, "10.0.2.2")
		phone = listen(ports[1]) // and it had to take another port
		d.waitText(30*time.Second, "All apps on this phone")
		ok(t, "http http://example.com/")
		check()
	})

	step("losing the Wi-Fi does not switch to mobile data", func(t *testing.T) {
		check := d.watch(t, "10.0.2.2")
		d.shell("svc wifi disable")
		d.waitText(30*time.Second, "no longer on the other phone")
		d.needMobileData()
		fails(t, "http http://example.com/")
		fails(t, "dns tether-lost-test.example.com 1.0.0.1")
		d.shell("svc wifi enable")
		d.waitText(60*time.Second, "All apps on this phone")
		ok(t, "http http://example.com/")
		check()
	})

	step("disconnecting gives everything back", func(t *testing.T) {
		d.tap("Disconnect")
		d.waitText(10*time.Second, idle)
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !d.hasTunnel() })
		before := len(phone.Requests())
		ok(t, "http http://example.com/")
		if len(phone.Requests()) != before {
			t.Error("this still went through the other phone")
		}
	})

	step("without a phone or a Wi-Fi it says what to do", func(t *testing.T) {
		phone.Close()
		d.tap("Connect")
		d.waitText(30*time.Second, "No sharing phone found")
		d.screenshot("connect-not-found")
		d.shell("svc wifi disable")
		d.waitText(20*time.Second, "Join the other phone's hotspot")
		d.screenshot("connect-no-wifi")
		d.shell("svc wifi enable")
		d.waitText(60*time.Second, idle)
		phone = listen(port)
	})

	step("the notification has a button to stop", func(t *testing.T) {
		d.tap("Connect")
		d.waitText(20*time.Second, "All apps on this phone")
		d.watch(t, "10.0.2.2")()
		d.shell("cmd statusbar expand-notifications")
		d.waitText(10*time.Second, "Using another phone's internet", "Using another phone’s internet")
		d.screenshot("connect-notification")
		d.tap("Disconnect")
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !d.hasTunnel() })
		d.shell("cmd statusbar collapse")
	})

	step("a phone without a login works too", func(t *testing.T) {
		open, err := socks5test.Listen(socks5test.Options{Mode: socks5test.ModeOpen, Dial: dial})
		if err != nil {
			t.Fatal(err)
		}
		defer open.Close()
		_, port := open.HostPort()
		d.open()
		d.tap("Connection details")
		d.fill("tu-test", "old", "10.0.2.2", fmt.Sprint(port))
		d.screenshot("connect-details")
		d.tap("Connect")
		d.waitText(20*time.Second, "does not ask for a username and password any more")
		d.tap("Remove them")
		d.tap("Connect")
		d.waitText(20*time.Second, "All apps on this phone")
		ok(t, "http https://example.com/")
		ok(t, "dns example.com 8.8.8.8")
		if len(open.Requests()) == 0 {
			t.Error("nothing went through the other phone")
		}
		d.watch(t, "10.0.2.2")()
		d.tap("Disconnect")
		d.waitText(10*time.Second, idle)
		d.tap("Clear")
	})

	// Without this setting, Android lets programs tie a connection to a network
	// card, past any VPN, and lifts the VPN when its app dies.
	step("Android can block everything without the VPN", func(t *testing.T) {
		around := "send tcp4 1.1.1.1:80 wlan0"
		// It has to work now, or else the rest shows nothing. Old kernels never allow it.
		if out := d.user(around); !strings.HasPrefix(out, "OK") && !strings.Contains(out, "not permitted") {
			t.Fatalf("%s: %s", around, out)
		}
		d.vpnSettings()
		d.tap("Always-on VPN")
		d.tap("Block connections without VPN")
		d.waitText(5*time.Second, "Turn on")
		d.tap("Turn on")
		d.shell("am force-stop " + appID)
		fails(t, "http http://example.com/")
		fails(t, around)
		d.open()
		d.tap(otherPhone)
		d.tap("Connect")
		d.waitText(20*time.Second, "The other phone wants a username and password")
		login(trickyPass)
		d.tap("Connect")
		d.waitText(20*time.Second, "All apps on this phone")
		ok(t, "http http://example.com/")
		fails(t, around)
		d.watch(t, "10.0.2.2")()
		d.screenshot("connect-always-on")
		d.vpnSettings()
		d.tap("Always-on VPN") // off again, which makes newer versions end the VPN
		d.open()
		if d.waitText(10*time.Second, idle, "Another VPN app took over", "All apps on this phone") == "All apps on this phone" {
			d.tap("Disconnect")
		}
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !d.hasTunnel() })
		ok(t, "http http://example.com/")
	})

	step("a VPN turned off in the settings is reported", func(t *testing.T) {
		d.open()
		d.tap("Connect")
		d.waitText(20*time.Second, "All apps on this phone")
		d.watch(t, "10.0.2.2")()
		d.shell("am force-stop com.android.settings; am start -W -a android.settings.VPN_SETTINGS")
		d.tap("Tether Utility")
		d.tap("Disconnect")
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !d.hasTunnel() })
		d.open()
		d.waitText(10*time.Second, "Another VPN app took over, or the VPN was turned off")
		d.screenshot("connect-revoked")
	})
}

// watch lists the flows since the VPN took over or the last check, and returns what ends
// and checks the list. A step that fails before that has its list checked too, so no
// excused connection goes unreported.
func (d *device) watch(t *testing.T, phone string) (check func() string) {
	t.Helper()
	s, flows, done := d.sinceVPN(), "", false
	check = func() string {
		t.Helper()
		if !done {
			done = true
			flows = s.stop()
			d.checkFlows(t, flows, phone)
		}
		return flows
	}
	t.Cleanup(func() { check() })
	return check
}

// checkFlows fails for every packet that left the phone other than to the proxy,
// apart from what Android itself and the system apps it exempts may send. What those
// apps sent around the VPN is in the output of the test.
func (d *device) checkFlows(t *testing.T, flows, phone string) {
	t.Helper()
	wrong, excused := d.strays(flows, phone)
	for _, line := range excused {
		t.Log(line)
	}
	if len(wrong) > 0 {
		t.Errorf("%s\nall that left:\n%s", strings.Join(wrong, "\n"), flows)
	}
}

// strays returns what is wrong with a list of flows, and which connections it excuses
// that no earlier list had.
func (d *device) strays(flows, phone string) (wrong, excused []string) {
	for _, line := range strings.Split(strings.TrimSpace(flows), "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && f[0] == "MISSED" {
			wrong = append(wrong, "the list is not complete: "+line)
		}
		if len(f) < 4 { // READY
			continue
		}
		uid := ""
		if f[1] == "tcp" && len(f) > 4 {
			uid = strings.TrimPrefix(f[4], "uid=")
		}
		host, port, _ := net.SplitHostPort(f[3])
		switch {
		case host == phone && port != "53" && !(f[1] == "tcp" && f[3] == d.old): // the tunnel itself
		case strings.HasPrefix(f[1], "icmp"), strings.HasPrefix(f[3], "224."), strings.HasPrefix(f[3], "ff0"),
			strings.HasPrefix(f[3], "[ff0"), port == "67":
			// neighbour discovery, multicast in the local network, DHCP
		case d.exempt[uid] != "": // first, or some of these would pass as Android's own, unseen
			if c := connectionOf(f); !d.excused[c] {
				if d.excused == nil {
					d.excused = map[string]bool{}
				}
				d.excused[c] = true
				excused = append(excused, fmt.Sprintf("excused, went around the VPN: %s, user ID %s, %s (%s)", f[3], uid, d.exempt[uid], line))
			}
		case androidsOwn(f):
		default:
			wrong = append(wrong, "went around the VPN: "+line)
		}
	}
	return wrong, excused
}

// connectionOf returns what all lines about one TCP connection have in common: both
// addresses and the local port. Not the time it was opened, which is a later one
// if the phone had to send the first packet again.
func connectionOf(flow []string) string {
	c := flow[2] + " " + flow[3]
	for _, s := range flow[4:] {
		if strings.HasPrefix(s, "port=") {
			c += " " + s
		}
	}
	return c
}

// excusedTotal is the last line of a run.
func (d *device) excusedTotal() string {
	return fmt.Sprintf("excused connections around the VPN: %d", len(d.excused))
}

// Android lets an app with this permission choose a network other than the VPN. Only
// system apps can have it, and Google Play services uses it.
const aroundVPN = "android.permission.CONNECTIVITY_USE_RESTRICTED_NETWORKS"

var packageID = regexp.MustCompile(`^(?:appId|userId)=(\d+)`) // userId in older versions

// holders returns the user IDs that have a permission, each with its package or shared
// user, from what "dumpsys package permission" prints. The shell is left out: it has
// this one too, but the probes that look for leaks run as the shell.
func holders(dump, permission string) map[string]string {
	all, id, name := map[string]string{}, "", ""
	for _, line := range strings.Split(dump, "\n") {
		line = strings.TrimSpace(line)
		if kind, rest, _ := strings.Cut(line, " ["); kind == "Package" || kind == "SharedUser" {
			id = ""
			name, _, _ = strings.Cut(rest, "]")
			if kind == "SharedUser" {
				name = "shared user " + name
			}
		} else if m := packageID.FindStringSubmatch(line); m != nil {
			id = m[1]
		} else if strings.HasPrefix(line, permission+": granted=true") && id != "" && id != "2000" {
			if all[id] == "" {
				all[id] = name
			} else if !slices.Contains(strings.Split(all[id], ", "), name) { // an updated app is there twice
				all[id] += ", " + name
			}
		}
	}
	return all
}

// androidsOwn is true for what Android sends on every network, whatever VPN there
// is: the test pages with which it finds out whether the network is online, the
// lookups for those at the network's own server, and a try whether a DNS server
// speaks TLS. For the servers of the VPN that happens while it is being set up.
func androidsOwn(flow []string) bool {
	host, port, err := net.SplitHostPort(flow[3])
	if err != nil || len(flow) < 5 {
		return false
	}
	ip := net.ParseIP(host)
	local := ip.IsPrivate() || strings.HasPrefix(host, "fec0:") // where emulators have it
	switch port {
	case "53":
		return local && googles.MatchString(flow[4])
	case "80", "443":
		return flow[4] == "uid=1073" || flow[4] == "uid=1000" // the network stack and, before Android 10, the system
	case "853":
		return flow[1] == "tcp" && (local || host == "8.8.8.8" || host == "1.1.1.1")
	}
	return false
}

var googles = regexp.MustCompile(`(^|\.)(google|gstatic|googleapis)\.com$`)
