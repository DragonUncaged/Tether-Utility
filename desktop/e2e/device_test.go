package e2e

import (
	"encoding/xml"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	appID      = "com.dragonuncaged.tetherutility"
	deviceTool = "/data/local/tmp/androidprobe"
)

// device is an emulator, driven through adb and its screen like a user would.
type device struct {
	t      *testing.T
	adb    string
	serial string
}

func newDevice(t *testing.T, variable string) *device {
	t.Helper()
	d := &device{t: t, adb: "adb", serial: os.Getenv(variable)}
	if d.serial == "" {
		t.Skipf("set %s to the serial number of a disposable emulator", variable)
	}
	if home := os.Getenv("ANDROID_HOME"); home != "" {
		d.adb = filepath.Join(home, "platform-tools", "adb")
	}
	if d.shell("getprop ro.kernel.qemu") != "1" && d.shell("getprop ro.boot.qemu") != "1" {
		t.Fatalf("%s is not an emulator", d.serial) // the tests change its settings
	}
	return d
}

func (d *device) command(args ...string) *exec.Cmd {
	return exec.Command(d.adb, append([]string{"-s", d.serial}, args...)...)
}

func (d *device) run(args ...string) string {
	d.t.Helper()
	out, err := d.command(args...).CombinedOutput()
	if err != nil {
		d.t.Fatalf("adb %q: %v: %s", args, err, out)
	}
	return string(out)
}

// shell returns the output, whether the command worked or not.
func (d *device) shell(command string) string {
	out, _ := d.command("shell", command).CombinedOutput()
	return strings.TrimSpace(string(out))
}

// user runs the probe as an ordinary program, which the VPN has to cover. adbd
// itself may run as root.
func (d *device) user(args string) string {
	return d.shell("su shell " + deviceTool + " " + args + " 2>&1 || true")
}

// works checks that a probe gets an answer. The internet itself loses a request
// now and then, so there are three tries, and the lost ones are in the log.
func (d *device) works(t *testing.T, args string) {
	t.Helper()
	for range 3 {
		out := d.user(args)
		if strings.HasPrefix(out, "OK") {
			return
		}
		t.Logf("%s: %s", args, out)
	}
	t.Errorf("%s did not work", args)
}

// fails checks that a probe gets none. One try has to be enough.
func (d *device) fails(t *testing.T, args string) {
	t.Helper()
	if out := d.user(args); !strings.HasPrefix(out, "FAILED") {
		t.Errorf("%s: %s", args, out)
	}
}

func (d *device) install(t *testing.T) {
	apk := os.Getenv("TETHER_APK")
	if apk == "" {
		t.Fatal("set TETHER_APK to the app")
	}
	d.run("root")
	d.run("wait-for-device")
	d.shell("pm uninstall " + appID)
	d.run("install", "-r", apk)
	arch := map[string]string{"arm64-v8a": "arm64", "x86_64": "amd64"}[d.shell("getprop ro.product.cpu.abi")]
	tool := filepath.Join(t.TempDir(), "androidprobe")
	build := exec.Command("go", "build", "-o", tool, "./androidprobe")
	build.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	d.run("push", tool, deviceTool)
	// Endless animations keep the screen from ever being idle, which reading it waits for.
	for _, s := range []string{"window_animation_scale", "transition_animation_scale", "animator_duration_scale"} {
		d.shell("settings put global " + s + " 0")
	}
	d.shell("svc wifi enable")
	d.shell("svc power stayon true; input keyevent KEYCODE_WAKEUP; wm dismiss-keyguard")
	d.shell("pm grant " + appID + " android.permission.POST_NOTIFICATIONS")
	t.Cleanup(func() {
		if t.Failed() {
			d.screenshot("failed-" + strings.ReplaceAll(t.Name(), "/", "-"))
			t.Logf("%s shows %q\n%s", d.serial, d.texts(), d.shell("logcat -d -t 200 *:W | grep -iE 'tether|AndroidRuntime|Vpn' | tail -40"))
		}
		d.shell("am force-stop " + appID)
	})
}

func (d *device) open() { d.shell("am start -W -n " + appID + "/.ui.MainActivity") }

// screenshot saves the screen in TETHER_E2E_SHOTS, if that is set.
func (d *device) screenshot(name string) {
	dir := os.Getenv("TETHER_E2E_SHOTS")
	if dir == "" {
		return
	}
	png, err := d.command("exec-out", "screencap", "-p").Output()
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name+".png"), png, 0o644)
	}
	if err != nil {
		d.t.Log(err)
	}
}

type node struct {
	Text   string `xml:"text,attr"`
	Desc   string `xml:"content-desc,attr"`
	Class  string `xml:"class,attr"`
	Bounds string `xml:"bounds,attr"`
	Nodes  []node `xml:"node"`
}

func (n node) flat() []node {
	all := []node{n}
	for _, c := range n.Nodes {
		all = append(all, c.flat()...)
	}
	return all
}

func (d *device) nodes() []node {
	out := d.shell("uiautomator dump /data/local/tmp/ui.xml >/dev/null 2>&1; cat /data/local/tmp/ui.xml; rm -f /data/local/tmp/ui.xml")
	at := strings.Index(out, "<hierarchy")
	if at < 0 {
		return nil
	}
	var root node
	if xml.Unmarshal([]byte(out[at:]), &root) != nil {
		return nil
	}
	return root.flat()
}

func (d *device) texts() (all []string) {
	for _, n := range d.nodes() {
		if n.Text != "" {
			all = append(all, n.Text)
		}
	}
	return all
}

// waitText waits until one of the texts is on the screen and returns it.
func (d *device) waitText(timeout time.Duration, texts ...string) string {
	d.t.Helper()
	var seen []string
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		seen = d.texts()
		for _, s := range seen {
			for _, want := range texts {
				if strings.Contains(strings.ToLower(s), strings.ToLower(want)) {
					return want
				}
			}
		}
	}
	d.t.Fatalf("%s does not show any of %q but %q", d.serial, texts, seen)
	return ""
}

var bounds = regexp.MustCompile(`^\[(\d+),(\d+)\]\[(\d+),(\d+)\]$`)

func (d *device) rect(n node) image.Rectangle {
	m := bounds.FindStringSubmatch(n.Bounds)
	if m == nil {
		d.t.Fatalf("no bounds in %q", n.Bounds)
	}
	var v [4]int
	for i := range v {
		v[i], _ = strconv.Atoi(m[i+1])
	}
	return image.Rect(v[0], v[1], v[2], v[3])
}

func (d *device) tapNode(n node) {
	b := d.rect(n)
	d.shell(fmt.Sprintf("input tap %d %d", (b.Min.X+b.Max.X)/2, (b.Min.Y+b.Max.Y)/2))
}

// tap taps the last thing with exactly this text, scrolling down to find it.
// Titles and tabs come first and the button at the bottom last.
func (d *device) tap(text string) {
	d.t.Helper()
	for range 8 {
		all := d.nodes()
		for i := len(all) - 1; i >= 0; i-- {
			if strings.EqualFold(all[i].Text, text) || strings.EqualFold(all[i].Desc, text) {
				d.tapNode(all[i])
				return
			}
		}
		if len(all) > 0 {
			d.shell("input swipe 500 1500 500 900 200")
		}
	}
	d.t.Fatalf("%s has no %q to tap, only %q", d.serial, text, d.texts())
}

// tab opens one of the two tabs, which come before any other text like theirs.
func (d *device) tab(name string) {
	d.t.Helper()
	for range 10 {
		for _, n := range d.nodes() {
			if n.Text == name {
				d.tapNode(n)
				return
			}
		}
	}
	d.t.Fatalf("%s has no tab %q", d.serial, name)
}

// fill types values into the text fields of the screen, from the first one on.
func (d *device) fill(values ...string) {
	d.t.Helper()
	for i, value := range values {
		var fields []node
		for range 6 {
			fields = nil
			for _, n := range d.nodes() {
				if strings.HasSuffix(n.Class, "EditText") {
					fields = append(fields, n)
				}
			}
			if len(fields) >= len(values) {
				break
			}
			d.shell("input swipe 500 1500 500 900 200")
		}
		if len(fields) < len(values) {
			d.t.Fatalf("%s shows %d fields, want %d", d.serial, len(fields), len(values))
		}
		d.tapNode(fields[i])
		d.shell("input keyevent KEYCODE_MOVE_END" + strings.Repeat(" KEYCODE_DEL", len([]rune(fields[i].Text))))
		if value != "" {
			d.shell("input text " + quote(value))
		}
		d.closeKeyboard()
	}
}

// closeKeyboard makes room, if there is a keyboard on the screen. Without one,
// going back would leave the app.
func (d *device) closeKeyboard() {
	for range 10 {
		if !strings.Contains(d.shell("dumpsys input_method"), "mInputShown=true") {
			return
		}
		d.shell("input keyevent KEYCODE_BACK")
		time.Sleep(200 * time.Millisecond)
	}
}

// quote makes text safe for "input text" in the device's shell.
func quote(text string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(text, "'", `'\''`), " ", "%s") + "'"
}

// vpnSettings opens this app's page in Android's VPN settings.
func (d *device) vpnSettings() {
	d.t.Helper()
	// Afresh, not the page seen last.
	d.shell("am force-stop com.android.settings; am start -W -a android.settings.VPN_SETTINGS")
	eventually(d.t, "the list of VPNs", 20*time.Second, func() bool {
		for _, n := range d.nodes() {
			if strings.EqualFold(n.Desc, "Settings") { // the gear; this app has the only VPN
				d.tapNode(n)
				return true
			}
		}
		return false
	})
	d.waitText(10*time.Second, "Always-on VPN")
}

func (d *device) hasTunnel() bool {
	return strings.Contains(d.shell("ip addr show tun0"), "198.18.0.1")
}

// sniffer lists the flows that leave through the real interfaces.
type sniffer struct {
	cmd *exec.Cmd
	out *lockedBuffer
}

func (d *device) sniff() *sniffer {
	d.t.Helper()
	s := &sniffer{cmd: d.command("shell", deviceTool, "sniff", "600"), out: &lockedBuffer{}}
	s.cmd.Stdout, s.cmd.Stderr = s.out, s.out
	if err := s.cmd.Start(); err != nil {
		d.t.Fatal(err)
	}
	eventually(d.t, "listening for packets", 10*time.Second, func() bool { return strings.Contains(s.out.String(), "READY") })
	return s
}

// stop returns the flows, one per line.
func (s *sniffer) stop() string {
	time.Sleep(500 * time.Millisecond)
	s.cmd.Process.Kill()
	s.cmd.Wait()
	return s.out.String()
}
