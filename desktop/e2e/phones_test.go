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

// TestAndroidPhones connects one phone to another the way two people would: one
// shares through the app's own hotspot, the other scans the code with its camera
// and joins that Wi-Fi in Android's dialog. It needs two linked emulators, see
// scripts/test-android-emulator.sh.
func TestAndroidPhones(t *testing.T) {
	need(t, "android")
	sharer, guest := newDevice(t, "TETHER_ANDROID_SHARER"), newDevice(t, "TETHER_ANDROID")
	sharer.install(t)
	guest.install(t)
	step := func(name string, f func(t *testing.T)) {
		if !t.Failed() {
			t.Run(name, func(t *testing.T) { sharer.t, guest.t = t, t; f(t) })
			sharer.t, guest.t = t, t
		}
	}

	var address string
	// scan reads the code with the camera. Nothing is typed, with a login or without.
	scan := func(t *testing.T, login bool) {
		guest.hang(sharer.qrCode())
		address = sharer.detail("Address")
		user := sharer.detail("Username")
		guest.tap("Scan QR code")
		if guest.waitText(10*time.Second, "While using the app", "Point the camera") != "Point the camera" {
			guest.tap("While using the app")
			guest.waitText(10*time.Second, "Point the camera")
		}
		guest.walkToPicture()
		wifi := sharer.wifiName()
		guest.waitText(40*time.Second, wifi)
		guest.waitText(5*time.Second, "This phone joins that Wi-Fi")
		shown := guest.texts()
		if address == "" || !slices.Contains(shown, address) {
			t.Errorf("one phone shows %s, the other %q", address, shown)
		}
		if (user != "") != login || login != slices.Contains(shown, "Username") || login && !slices.Contains(shown, user) {
			t.Errorf("login %v, but one phone shows the username %q, the other %q", login, user, shown)
		}
	}
	onAir := func(t *testing.T) {
		wifi := sharer.wifiName()
		eventually(t, wifi, time.Minute, func() bool {
			guest.shell("cmd wifi start-scan; sleep 3")
			return strings.Contains(guest.shell("cmd wifi list-scan-results"), wifi)
		})
	}

	step("one phone shares, with limits", func(t *testing.T) {
		sharer.shell("pm grant " + appID + " android.permission.NEARBY_WIFI_DEVICES")
		sharer.open()
		sharer.screenshot("share-start")
		sharer.tap("Advanced")
		sharer.fill("1", "0.01")
		sharer.screenshot("share-advanced")
		sharer.tap("Start sharing")
		if sharer.waitText(50*time.Second, "Sharing is on", "Android could not start the hotspot") != "Sharing is on" {
			// A new emulator cannot at first. What the app says then has to help.
			sharer.shell("svc wifi disable; sleep 3")
			sharer.tap("Start sharing")
			sharer.waitText(50*time.Second, "Sharing is on")
		}
		sharer.waitText(5*time.Second, "0 of 1")
		sharer.screenshot("share-sharing")
	})

	step("the other one scans its code", func(t *testing.T) {
		guest.open()
		guest.tab("Connect")
		scan(t, false)
		guest.screenshot("connect-scanned")
	})

	step("the hotspot is on the air", onAir)

	step("without its Wi-Fi there is a way by hand", func(t *testing.T) {
		guest.tap("Connect")
		guest.waitText(10*time.Second, "Connection request")
		guest.tap("OK")
		guest.waitJoinDialog()
		guest.screenshot("connect-join")
		guest.tap("Cancel")
		guest.waitText(20*time.Second, "did not join the Wi-Fi by itself")
		guest.screenshot("connect-join-refused")
	})

	step("everything goes through the other phone", func(t *testing.T) {
		guest.tap("Connect")
		guest.waitJoinDialog()
		guest.tap("Connect")
		guest.waitText(40*time.Second, "All apps on this phone")
		guest.screenshot("connect-phone-connected")
		s := guest.sniff()
		for _, probe := range []string{"http http://example.com/", "http https://www.wikipedia.org/", "dns tether-udp-test.example.com 1.0.0.1"} {
			guest.works(t, probe)
		}
		flows := s.stop()
		if !strings.Contains(flows, address+":1080") {
			t.Errorf("the packets to the proxy are not in the list, so it is worth nothing:\n%s", flows)
		}
		checkFlows(t, flows, address)
	})

	step("it can join again after losing the Wi-Fi", func(t *testing.T) {
		s := guest.sniff()
		guest.shell("svc wifi disable")
		guest.waitText(30*time.Second, "no longer on the other phone")
		guest.shell("svc wifi enable")
		guest.fails(t, "http http://example.com/") // over mobile data, that is
		time.Sleep(15 * time.Second)               // by then it is back on the Wi-Fi it had before
		guest.tap("Join the Wi-Fi again")
		// Android remembers the answer for this Wi-Fi and may not ask again.
		if guest.waitText(90*time.Second, "All apps on this phone", "wants to use a temporary") != "All apps on this phone" {
			guest.tap("Connect")
			guest.waitText(40*time.Second, "All apps on this phone")
		}
		guest.works(t, "http http://example.com/")
		checkFlows(t, s.stop(), address)
	})

	// The phone still has mobile data, which must not take over.
	step("sharing stops at its data limit, and the other phone is offline", func(t *testing.T) {
		s := guest.sniff()
		eventually(t, "the end of the data", 2*time.Minute, func() bool {
			guest.user("http https://proof.ovh.net/files/10Mb.dat")
			return slices.ContainsFunc(sharer.texts(), func(s string) bool { return strings.HasPrefix(s, "The data limit you set is used up") })
		})
		sharer.screenshot("share-data-limit")
		guest.waitText(40*time.Second, "No internet: the connection to the other phone is broken")
		guest.screenshot("connect-phone-lost")
		for _, probe := range []string{"http http://example.com/", "dns tether-lost-test.example.com 1.0.0.1", "send tcp6 [2606:4700:4700::1111]:443"} {
			guest.fails(t, probe)
		}
		checkFlows(t, s.stop(), address)
	})

	step("until it disconnects", func(t *testing.T) {
		guest.tap("Disconnect")
		eventually(t, "the end of the VPN", 10*time.Second, func() bool { return !guest.hasTunnel() })
		eventually(t, "its own internet", 60*time.Second, func() bool {
			return strings.HasPrefix(guest.user("http http://example.com/"), "OK")
		})
	})

	step("the same with a password", func(t *testing.T) {
		sharer.shell("am force-stop " + appID)
		sharer.open()
		sharer.tap("Require a password") // "Advanced" is open, because there are limits
		sharer.waitText(5*time.Second, "Username")
		sharer.screenshot("share-password")
		sharer.tap("Start sharing")
		sharer.waitText(50*time.Second, "Sharing is on")
		scan(t, true)
		guest.screenshot("connect-scanned-login")
		onAir(t)
		guest.tap("Connect")
		guest.waitJoinDialog()
		guest.tap("Connect")
		guest.waitText(40*time.Second, "All apps on this phone")
		s := guest.sniff()
		guest.works(t, "http https://example.com/")
		guest.works(t, "dns tether-login-test.example.com 1.0.0.1")
		checkFlows(t, s.stop(), address)
		guest.tap("Disconnect")
		sharer.tap("Stop sharing")
	})
}

// waitJoinDialog waits for Android's question whether to join the Wi-Fi. It asks
// only once a scan has found that.
func (d *device) waitJoinDialog() {
	d.t.Helper()
	for range 3 {
		if d.waitText(60*time.Second, "wants to use a temporary", "No devices found") != "No devices found" {
			return
		}
		d.tap("Try again")
	}
	d.t.Fatal("Android does not find the hotspot")
}

func (d *device) wifiName() string {
	for range 8 {
		if name := d.detail("Wi-Fi name"); name != "" {
			return name
		}
		d.shell("input swipe 60 900 60 1700 200")
	}
	d.t.Fatalf("no Wi-Fi name, only %q", d.texts())
	return ""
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
			if b.Dy() < b.Dx()*9/10 { // not all of it is on the screen yet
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
