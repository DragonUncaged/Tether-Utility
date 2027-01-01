package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestAndroidPhones connects one phone to another the way two people would: one turns
// on its hotspot in Android and shares, the other joins that hotspot and taps
// "Connect". It needs two linked emulators, see scripts/test-android-emulator.sh.
func TestAndroidPhones(t *testing.T) {
	need(t, "android")
	sharer, guest := newDevice(t, "TETHER_ANDROID_SHARER"), newDevice(t, "TETHER_ANDROID")
	t.Cleanup(func() { t.Log(guest.excusedTotal()) }) // the first one runs last
	sharer.install(t)
	guest.install(t)
	guest.record(t)
	whole := t
	step := func(name string, f func(t *testing.T)) {
		if !t.Failed() {
			t.Run(name, func(t *testing.T) { sharer.t, guest.t = t, t; f(t) })
			sharer.t, guest.t = t, t
		}
	}
	const wifi, wifiPass = "tether-e2e", "only-for-this-test"
	t.Cleanup(func() {
		guest.shell("cmd wifi forget-network $(cmd wifi list-networks | grep " + wifi + " | cut -d' ' -f1)")
		sharer.shell("cmd wifi stop-softap; svc wifi enable")
	})
	join := func(t *testing.T) {
		eventually(t, "joining the hotspot", 90*time.Second, func() bool {
			if strings.Contains(guest.shell("cmd wifi status"), wifi) {
				return true
			}
			guest.shell("cmd wifi start-scan; cmd wifi connect-network " + wifi + " wpa2 " + wifiPass + "; sleep 4")
			return false
		})
	}
	share := func(t *testing.T) {
		sharer.tap("Start sharing")
		sharer.waitText(20*time.Second, "Sharing is on")
	}

	var address string
	step("one phone turns on its hotspot and shares, with a limit", func(t *testing.T) {
		// The emulator cannot do both, like many phones.
		sharer.shell("svc wifi disable")
		sharer.needMobileData()
		sharer.open()
		sharer.waitText(20*time.Second, "Turn on your phone's hotspot")
		sharer.screenshot("share-no-network")
		sharer.shell("cmd wifi start-softap " + wifi + " wpa2 " + wifiPass)
		sharer.waitText(20*time.Second, "Your phone's hotspot is on")
		sharer.screenshot("share-start")
		sharer.tap("Advanced")
		sharer.fill("1")
		sharer.screenshot("share-advanced")
		share(t)
		sharer.screenshot("share-sharing")
		sharer.tap("Android phone")
		sharer.waitText(5*time.Second, "Then open Tether Utility there and tap “"+otherPhone+"”.")
		sharer.screenshot("share-phone")
		if shown := strings.Join(sharer.texts(), " "); strings.Contains(shown, "tether.sh") {
			t.Errorf("it shows a command for a phone: %s", shown)
		}
		sharer.tap("iPhone")
		sharer.waitText(5*time.Second, "Then open Tether Utility there and tap “Connect”.")
		sharer.screenshot("share-iphone")
		if shown := sharer.texts(); !slices.Contains(shown, "Get the iPhone app") || !slices.Contains(shown, "Report a problem") {
			t.Errorf("the links for the iPhone are missing: %q", shown)
		}
		sharer.tap("Android phone")
		sharer.tap("Connection details")
		address = sharer.detail("Address")
	})

	step("the other one joins the hotspot and taps one button", func(t *testing.T) {
		join(t)
		guest.open()
		guest.tap(otherPhone)
		guest.waitText(20*time.Second, idle)
		guest.busy(whole)
		guest.tap("Connect")
		guest.waitText(10*time.Second, "Connection request")
		guest.tap("OK")
		guest.waitText(40*time.Second, "All apps on this phone")
		check := guest.watch(t, address)
		guest.screenshot("connect-phone-connected")
		sharer.waitText(10*time.Second, "1 of 1")
		sharer.screenshot("share-connected")
		for _, probe := range []string{"http http://example.com/", "http https://www.wikipedia.org/", "dns tether-udp-test.example.com 1.0.0.1"} {
			guest.works(t, probe)
		}
		flows := check()
		if address == "" || !strings.Contains(flows, address+":1080") {
			t.Errorf("the packets to the proxy at %q are not in the list, so it is worth nothing:\n%s", address, flows)
		}
	})

	step("losing the hotspot does not switch to mobile data", func(t *testing.T) {
		check := guest.watch(t, address)
		guest.shell("svc wifi disable")
		guest.waitText(30*time.Second, "no longer on the other phone")
		guest.needMobileData()
		guest.fails(t, "http http://example.com/")
		guest.shell("svc wifi enable")
		join(t)
		guest.waitText(60*time.Second, "All apps on this phone")
		guest.works(t, "http http://example.com/")
		check()
	})

	// The phone still has mobile data, which must not take over.
	step("sharing stops, and the other phone is offline", func(t *testing.T) {
		check := guest.watch(t, address)
		guest.shell("input keyevent KEYCODE_HOME")
		sharer.tap("Stop sharing")
		sharer.waitText(10*time.Second, "Your phone's hotspot is on")
		guest.open() // it looks then, and does not wait for the next time
		guest.waitText(15*time.Second, "No internet from the other phone")
		guest.screenshot("connect-phone-lost")
		for _, probe := range []string{"http http://example.com/", "dns tether-lost-test.example.com 1.0.0.1", "send tcp6 [2606:4700:4700::1111]:443"} {
			guest.fails(t, probe)
		}
		check()
	})

	step("until it disconnects", func(t *testing.T) {
		guest.watch(t, address)()
		guest.tap("Disconnect")
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !guest.hasTunnel() })
		eventually(t, "its own internet", 60*time.Second, func() bool {
			return strings.HasPrefix(guest.user("http http://example.com/"), "OK")
		})
	})

	step("with a password, by scanning the code", func(t *testing.T) {
		sharer.shell("am force-stop " + appID)
		sharer.open()
		sharer.waitText(20*time.Second, "There is a limit")
		sharer.tap("Advanced")
		sharer.tap("Require a password")
		sharer.waitText(5*time.Second, "Username")
		sharer.screenshot("share-password")
		share(t)
		sharer.waitText(5*time.Second, "Then open Tether Utility there") // the choice from last time
		sharer.screenshot("share-phone-password")

		guest.tap("Connect")
		guest.waitText(40*time.Second, "The other phone wants a username and password")
		user := sharer.detail("Username")
		sharer.tap("Connection details")
		code := sharer.qrCode()
		sharer.screenshot("share-code")
		guest.hang(code)
		guest.tap("Connection details")
		guest.tap("Scan QR code")
		guest.waitText(10*time.Second, "While using the app")
		guest.tap("While using the app")
		guest.waitText(10*time.Second, "Point the camera")
		guest.walkToPicture()
		guest.waitText(40*time.Second, "to use the phone below")
		guest.screenshot("connect-scanned")
		if shown := guest.texts(); user == "" || !slices.Contains(shown, user) {
			t.Errorf("one phone shows the username %q, the other %q", user, shown)
		}
		guest.tap("Connect")
		guest.waitText(40*time.Second, "All apps on this phone")
		check := guest.watch(t, address)
		guest.works(t, "http https://example.com/")
		guest.works(t, "dns tether-login-test.example.com 1.0.0.1")
		check()
		guest.tap("Disconnect")
	})

	// Nobody looks at the app meanwhile, so the service has to notice by itself.
	unseen := func(t *testing.T, change string, want ...string) {
		sharer.shell("input keyevent KEYCODE_HOME")
		if !sharer.isSharing() {
			t.Fatal("it is not sharing")
		}
		sharer.shell(change)
		eventually(t, "the end of sharing", 10*time.Second, func() bool { return !sharer.isSharing() })
		sharer.open()
		sharer.waitText(10*time.Second, want...)
	}
	const lost = "Your phone's hotspot went off, so sharing has stopped"

	step("losing the hotspot ends sharing", func(t *testing.T) {
		unseen(t, "cmd wifi stop-softap", lost)
		sharer.screenshot("share-hotspot-lost")
	})

	step("a Wi-Fi is nothing to share over", func(t *testing.T) {
		sharer.shell("svc wifi enable")
		eventually(t, "the Wi-Fi", 60*time.Second, func() bool {
			return strings.Contains(sharer.shell("dumpsys connectivity | grep -E 'NetworkAgentInfo.*WIFI.*CONNECTED'"), "WIFI")
		})
		time.Sleep(4 * time.Second) // longer than the app looks after a change
		sharer.open()
		sharer.waitText(10*time.Second, "Turn on your phone's hotspot")
		if shown := sharer.texts(); slices.Contains(shown, "Start sharing") {
			t.Errorf("it offers to share over the Wi-Fi: %q", shown)
		}
		sharer.screenshot("share-on-wifi")
	})

	step("a Wi-Fi that takes the hotspot's place ends sharing without a password", func(t *testing.T) {
		sharer.shell("svc wifi disable; cmd wifi start-softap " + wifi + " wpa2 " + wifiPass)
		sharer.waitText(20*time.Second, "Your phone's hotspot is on")
		sharer.tap("Advanced")
		sharer.tap("Require a password") // off again
		share(t)
		unseen(t, "cmd wifi stop-softap; svc wifi enable", lost)
	})
}

// isSharing asks Android, not the app.
func (d *device) isSharing() bool {
	return strings.Contains(d.shell("dumpsys activity services "+appID), "ShareService")
}

// detail returns the value next to a label.
func (d *device) detail(label string) string {
	all := d.texts()
	for i, text := range all[:max(0, len(all)-1)] {
		if text == label {
			return all[i+1]
		}
	}
	return ""
}

// qrCode takes a picture of the code on the screen.
func (d *device) qrCode() image.Image {
	d.t.Helper()
	for range 8 {
		for _, n := range d.nodes() {
			if !strings.HasPrefix(n.Desc, "QR code with") {
				continue
			}
			b := d.rect(n)
			if b.Dy() < b.Dx()-2 { // it is square, so not all of it is on the screen yet
				continue
			}
			shot, err := d.command("exec-out", "screencap", "-p").Output()
			if err != nil {
				d.t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(shot))
			if err != nil {
				d.t.Fatal(err)
			}
			return img.(interface {
				SubImage(image.Rectangle) image.Image
			}).SubImage(b)
		}
		d.shell("input swipe 60 1500 60 900 200")
	}
	d.t.Fatalf("%s shows no QR code, only %q", d.serial, d.texts())
	return nil
}

// hang puts a picture on a wall of the room that the emulator's camera shows, out
// of sight for now.
func (d *device) hang(img image.Image) {
	d.t.Helper()
	// A table hides the lower part of the wall.
	b := img.Bounds()
	poster := image.NewRGBA(image.Rect(0, 0, b.Dx()*4/3, b.Dy()*4/3))
	draw.Draw(poster, poster.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(poster, b.Sub(b.Min).Add(image.Pt(b.Dx()/6, 0)), img, b.Min, draw.Src)
	file := filepath.Join(d.t.TempDir(), "poster.png")
	f, err := os.Create(file)
	if err == nil {
		err = png.Encode(f, poster)
		f.Close()
	}
	if err != nil {
		d.t.Fatal(err)
	}
	d.run("emu", "virtualscene-image", "wall", file)
	d.play("Reset_position")
}

func (d *device) walkToPicture() { d.play("Walk_to_image_room") }

// play moves the emulator like one of the recordings that come with it.
func (d *device) play(recording string) {
	d.t.Helper()
	d.run("emu", "automation", "play", filepath.Join(os.Getenv("ANDROID_HOME"), "emulator", "resources", "macros", recording))
}
