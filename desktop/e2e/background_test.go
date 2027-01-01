package e2e

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestAndroidBackground shares without the app on the screen: with the button in Android's
// quick settings, and after Android or a fault has ended the app. It needs one emulator.
func TestAndroidBackground(t *testing.T) {
	need(t, "android")
	d := newDevice(t, "TETHER_ANDROID_SHARER")
	d.install(t)
	const tile, tileID, pin = "Share internet", appID + "/.share.ShareTile", "1234"
	hotspot := func(on bool) {
		if on {
			d.shell("cmd wifi start-softap tether-e2e wpa2 only-for-this-test")
		} else {
			d.shell("cmd wifi stop-softap")
		}
		eventually(d.t, fmt.Sprintf("the hotspot to be on: %v", on), 20*time.Second, func() bool {
			return strings.Contains(d.shell("dumpsys tethering"), "wlan0 - TetheredState") == on
		})
	}
	// A busy emulator ignores this now and then.
	panel := func() {
		eventually(d.t, "the quick settings", 30*time.Second, func() bool {
			d.shell("cmd statusbar expand-settings")
			return slices.Contains(d.texts(), tile)
		})
	}
	closePanel := func() { d.shell("cmd statusbar collapse; input keyevent KEYCODE_HOME") }
	t.Cleanup(func() {
		d.shell("locksettings clear --old " + pin + "; cmd statusbar remove-tile " + tileID)
		d.shell("cmd wifi stop-softap; svc wifi enable; cmd statusbar collapse")
	})
	step := func(name string, f func(t *testing.T)) {
		if !t.Failed() {
			t.Run(name, func(t *testing.T) { d.t = t; f(t) })
			d.t = t
		}
	}
	on := func(t *testing.T) int {
		t.Helper()
		port := 0
		eventually(t, "sharing", 20*time.Second, func() bool { port = d.sharedPort(); return port != 0 })
		return port
	}
	// Android starts a service again after a second, or after 11 if it was killed shortly before.
	staysOff := func(t *testing.T) {
		t.Helper()
		// The kernel may list the port for a moment after the process has gone.
		for end := time.Now().Add(800 * time.Millisecond); d.sharedPort() != 0 && time.Now().Before(end); {
		}
		for end := time.Now().Add(16 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
			if port := d.sharedPort(); port != 0 {
				t.Fatalf("it shares again, on port %d", port)
			}
		}
	}
	die := func(and string) { d.shell("kill -9 $(pidof " + appID + "); " + and) }

	step("with the hotspot off, the button opens the app", func(t *testing.T) {
		d.shell("svc wifi disable; cmd statusbar add-tile " + tileID)
		d.shell("input keyevent KEYCODE_HOME")
		panel()
		d.waitText(time.Minute, tile+", Off") // Android may still be busy with its start
		d.screenshot("tile-off")
		d.tap(tile)
		d.waitText(20*time.Second, "Turn on your phone's hotspot")
	})

	step("before the first start in the app, the button opens the app, also with a limit typed there", func(t *testing.T) {
		hotspot(true)
		d.waitText(20*time.Second, "Your phone's hotspot is on")
		d.tap("Advanced")
		d.waitText(5*time.Second, "Battery saving")
		d.fill("3")
		closePanel()
		panel()
		d.tap(tile)
		d.waitText(20*time.Second, "Your phone's hotspot is on")
		if port := d.sharedPort(); port != 0 {
			t.Errorf("it shares on port %d", port)
		}
		time.Sleep(2 * time.Second) // the keyboard comes back with the app
		d.closeKeyboard()
	})

	step("the app asks once about battery saving", func(t *testing.T) {
		d.tap("Start sharing")
		d.waitText(20*time.Second, "So that Android does not stop sharing")
		d.screenshot("battery-question")
		d.tap("No")
		d.tap("Stop sharing")
		d.waitText(10*time.Second, "Your phone's hotspot is on")
		d.tap("Start sharing")
		d.waitText(20*time.Second, "Sharing is on")
		if slices.Contains(d.texts(), "Open settings") {
			t.Error("it asks again")
		}
	})

	step("the button turns sharing off, and it stays off", func(t *testing.T) {
		on(t)
		panel()
		d.waitText(10*time.Second, tile+", On")
		d.screenshot("tile-on")
		d.tap(tile)
		d.waitText(10*time.Second, tile+", Off")
		closePanel()
		die("")
		staysOff(t)
	})

	step("the button turns sharing on, without the app", func(t *testing.T) {
		panel()
		d.tap(tile)
		d.waitText(10*time.Second, tile+", On")
		closePanel()
		on(t)
		if strings.Contains(d.shell("dumpsys activity activities | grep ResumedActivity"), appID) {
			t.Error("it opened the app all the same")
		}
	})

	comesBack := func(t *testing.T) {
		t.Helper()
		before, port := d.shell("pidof "+appID), on(t)
		die("")
		eventually(t, "the app to be back", 30*time.Second, func() bool {
			now := d.shell("pidof " + appID)
			return now != "" && now != before && d.sharedPort() != 0
		})
		if now := on(t); now != port {
			t.Errorf("the port was %d and is %d", port, now)
		}
	}

	// Android 12 and later may refuse that after a start with the button, see the next but one.
	step("sharing comes back after Android has ended the app", func(t *testing.T) {
		d.open()
		d.tap("Stop sharing")
		d.waitText(10*time.Second, "Your phone's hotspot is on")
		d.tap("Start sharing")
		d.waitText(20*time.Second, "Sharing is on")
		d.tap("Connection details")
		address := d.detail("Address")
		closePanel()
		comesBack(t)
		d.open()
		d.waitText(20*time.Second, "Connection details")
		if d.detail("Address") == "" { // still open if Android had saved the screen before the end
			d.tap("Connection details")
		}
		if now := d.detail("Address"); address == "" || now != address {
			t.Errorf("the address was %q and is %q", address, now)
		}
	})

	step("a stop in the app stays a stop", func(t *testing.T) {
		d.tap("Stop sharing")
		d.waitText(10*time.Second, "Your phone's hotspot is on")
		if limit := d.shell("cat /data/data/" + appID + "/shared_prefs/settings.xml"); !strings.Contains(limit, `<string name="devices">3</string>`) {
			t.Errorf("the limit is gone: %s", limit)
		}
		closePanel()
		die("")
		staysOff(t)
	})

	step("the button shares with the limit that was typed last", func(t *testing.T) {
		d.open()
		d.waitText(20*time.Second, "Your phone's hotspot is on")
		d.tap("Advanced")
		d.waitText(5*time.Second, "Battery saving")
		d.fill("1")
		closePanel()
		panel()
		d.tap(tile)
		d.waitText(10*time.Second, tile+", On")
		closePanel()
		// The app shows the limit once a device asks for something, so the phone does that itself.
		d.shell(fmt.Sprintf(`address=$(ip -4 -o addr show wlan0 | sed 's|.*inet \([0-9.]*\)/.*|\1|')
			(printf '\005\001\000\005\001\000\001\001\001\001\001\000\120'; sleep 2) | nc -w 3 $address %d`, on(t)))
		d.open()
		d.waitText(10*time.Second, "1 of 1")
		d.tap("Stop sharing")
		d.waitText(10*time.Second, "Your phone's hotspot is on")
		closePanel()
	})

	step("started with the button, it comes back if the app is left out of battery saving", func(t *testing.T) {
		d.shell("cmd deviceidle whitelist +" + appID)
		defer d.shell("cmd deviceidle whitelist -" + appID)
		panel()
		d.tap(tile)
		d.waitText(10*time.Second, tile+", On")
		closePanel()
		time.Sleep(20 * time.Second) // as long as Android may still remember the tap
		comesBack(t)
		panel()
		d.tap(tile)
		d.waitText(10*time.Second, tile+", Off")
		closePanel()
	})

	start := func(t *testing.T) {
		d.open()
		d.waitText(20*time.Second, "Your phone's hotspot is on")
		d.tap("Start sharing")
		on(t)
		closePanel()
	}

	step("Android's own stop button stays a stop", func(t *testing.T) {
		start(t)
		d.shell("cmd activity stop-app " + appID)
		staysOff(t)
	})

	step("it does not come back for ever", func(t *testing.T) {
		start(t)
		// As if it had come back three times within the last minutes. The app reads this when it starts.
		die(`f=/data/data/` + appID + `/shared_prefs/settings.xml; n=$(date +%s)000
			sed -i "/comebacks/d; s|</map>|<string name=\"comebacks\">$n $n $n</string></map>|" $f`)
		staysOff(t)
	})

	step("a hotspot that went off meanwhile ends it", func(t *testing.T) {
		start(t)
		die("cmd wifi stop-softap")
		staysOff(t)
		hotspot(false)
		hotspot(true)
		staysOff(t)
	})

	step("a locked phone has to be unlocked first", func(t *testing.T) {
		d.shell("locksettings set-pin " + pin + "; svc power stayon false; input keyevent KEYCODE_SLEEP; sleep 2; input keyevent KEYCODE_WAKEUP")
		panel()
		d.tap(tile)
		time.Sleep(3 * time.Second)
		d.screenshot("tile-locked")
		if port := d.sharedPort(); port != 0 {
			t.Errorf("it shares on port %d while the phone is locked", port)
		}
		d.shell("input text " + pin + "; input keyevent KEYCODE_ENTER")
		on(t)
		d.shell("locksettings clear --old " + pin)
	})
}

var listening = regexp.MustCompile(`(?m)^\s*\d+: [0-9A-F]+:([0-9A-F]{4}) \S+ 0A `)

// sharedPort is the port that the app shares on now, or 0. It asks the kernel, not the app.
func (d *device) sharedPort() int {
	for _, m := range listening.FindAllStringSubmatch(d.shell("cat /proc/net/tcp /proc/net/tcp6"), -1) {
		if port, _ := strconv.ParseInt(m[1], 16, 32); port >= 1080 && port <= 1089 {
			return int(port)
		}
	}
	return 0
}
