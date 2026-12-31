//go:build !windows

package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5test"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/testdir"
)

const adminLine = "so it needs your admin password."

// scriptFolder makes a folder with tether.sh, a source to build and a stand-in for
// Go that "builds" the command under test.
func scriptFolder(t *testing.T) string {
	t.Helper()
	dir := testdir.New(t)
	for name, from := range map[string]string{"tether.sh": scriptPath(), "prebuilt": cli} {
		b, err := os.ReadFile(from)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, name), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range map[string]string{
		"go.mod": "module test\n",
		"bin/go": "#!/bin/sh\ncp prebuilt \"$4\"\n", // go build -trimpath -o PROGRAM
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func scriptPath() string {
	if p := os.Getenv("TETHER_E2E_SCRIPT"); p != "" {
		return p
	}
	return filepath.Join("..", "tether.sh")
}

// TestScriptAsksForAdminRights uses a stand-in for sudo, so nobody is asked for
// anything here.
func TestScriptAsksForAdminRights(t *testing.T) {
	need(t, "local")
	if os.Geteuid() == 0 {
		t.Skip("root is never asked")
	}
	dir := scriptFolder(t)
	fake := "#!/bin/sh\necho sudo was called\nfor a; do echo \"[$a]\"; done\nexit 7\n"
	if err := os.WriteFile(filepath.Join(dir, "bin", "sudo"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "tether-utility")
	path := "PATH=" + filepath.Join(dir, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")
	state := testdir.New(t)
	script := func(env []string, args ...string) (int, string) {
		t.Helper()
		cmd := exec.Command("sh", append([]string{filepath.Join(dir, "tether.sh")}, args...)...)
		c := launch(t, append([]string{path, "TETHER_CACHE_DIR=" + state, "TETHER_STATE_DIR=" + state}, env...), cmd)
		return c.exitCode(), c.output()
	}

	code, out := script([]string{"TETHER_PASSWORD=" + socks5test.Pass}, "connect", "--host", "192.168.43.1", "--user", `a "b" $c`)
	want := "Building Tether Utility...\nThis changes the network settings of this computer, " + adminLine + "\nsudo was called\n" +
		"[--preserve-env=TETHER_PASSWORD,TETHER_STATE_DIR,TETHER_CACHE_DIR]\n[--]\n[" + program + "]\n" +
		"[connect]\n[--host]\n[192.168.43.1]\n[--user]\n[a \"b\" $c]\n"
	if code != 7 || out != want {
		t.Errorf("exit %d, want 7:\n%s\nwant:\n%s", code, out, want)
	}
	// Without a reason to ask, it does not.
	for _, args := range [][]string{
		{"help"}, {"status"}, {"restore"}, {"connect", "--mode", "nonsense"}, {"connect", "--host"},
		{"connect", "--mode", "local", "--host", "127.0.0.1", "--port", strconv.Itoa(freePort(t))},
	} {
		if code, out := script(nil, args...); code == 7 || strings.Contains(out, "sudo was called") || strings.Contains(out, adminLine) {
			t.Errorf("%q asks for admin rights, exit %d:\n%s", args, code, out)
		}
	}
	// Settings that wait to be restored are such a reason.
	saved := fmt.Sprintf(`{"version":1,"platform":%q}`, runtime.GOOS)
	if err := os.WriteFile(filepath.Join(state, "network-restore.json"), []byte(saved), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := script(nil, "restore"); code != 7 || !strings.Contains(out, adminLine) || !strings.HasSuffix(out, "[restore]\n") {
		t.Errorf("restore: exit %d, want 7:\n%s", code, out)
	}
}

// testScriptAsUser does what the README says, as somebody without admin rights and
// with the real sudo, in a terminal.
func testScriptAsUser(t *testing.T, w *world, state string, checkRestored func(*testing.T)) {
	name, pass := os.Getenv("TETHER_E2E_USER"), os.Getenv("TETHER_E2E_USER_PASS")
	if name == "" {
		name = os.Getenv("SUDO_USER") // on GitHub sudo asks this one for no password
	}
	if name == "" || name == "root" {
		t.Skip("set TETHER_E2E_USER to somebody who may use sudo")
	}
	u, err := user.Lookup(name)
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	dir := scriptFolder(t)
	if err := os.Chmod(state, 0o755); err != nil { // like the real one
		t.Fatal(err)
	}
	if out, err := exec.Command("chown", "-R", u.Uid+":"+u.Gid, dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	typed := func(args ...string) (*command, io.Writer) {
		line := append([]string{filepath.Join(dir, "tether.sh")}, args...)
		cmd := exec.Command("script", append([]string{"-q", "/dev/null"}, line...)...)
		if runtime.GOOS == "linux" {
			cmd = exec.Command("script", "-qec", strings.Join(line, " "), "/dev/null")
		}
		cmd.Dir = dir
		keys, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		env := []string{
			"HOME=" + u.HomeDir, "USER=" + name, "LOGNAME=" + name, "SHELL=/bin/sh",
			"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH"),
			"TETHER_STATE_DIR=" + state, "TETHER_PASSWORD=" + socks5test.Pass,
		}
		c := launchAs(t, env, cmd, &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)})
		return c, keys
	}
	password := func(c *command, keys io.Writer) {
		c.waitFor(adminLine, 20*time.Second)
		if pass != "" {
			c.waitFor("password for "+name, 10*time.Second)
			time.Sleep(200 * time.Millisecond) // sudo throws away what comes before the prompt is ready
			io.WriteString(keys, pass+"\n")
		}
	}
	connect := []string{"connect", "--host", w.host, "--port", strconv.Itoa(w.port), "--user", socks5test.User}

	c, keys := typed(connect...)
	password(c, keys)
	c.waitFor("Connected. Everything on this computer now uses the phone.", 3*time.Minute)
	if !w.viaPhone() {
		t.Error("a page did not come through the phone")
	}
	checkNoPassword(t, state, dir)
	io.WriteString(keys, "\x03")
	if code := c.exitCode(); code != exitOK || !strings.Contains(c.output(), "Disconnected.") {
		t.Errorf("Ctrl-C ended it with %d", code)
	}
	checkRestored(t)

	c, keys = typed(connect...)
	password(c, keys)
	c.waitFor("Connected.", time.Minute)
	record := filepath.Join(state, "session.json")
	var s struct{ PID int }
	b, err := os.ReadFile(record)
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	if err != nil || s.PID == 0 {
		t.Fatalf("%v: %s", err, b)
	}
	command, err := os.FindProcess(s.PID)
	if err != nil {
		t.Fatal(err)
	}
	killBoth(command, readEnginePID(t, record))
	c.exitCode()
	c, keys = typed("restore")
	password(c, keys)
	if code := c.exitCode(); code != exitOK {
		t.Errorf("restore ended with %d", code)
	}
	checkRestored(t)
	c, _ = typed("restore")
	if code := c.exitCode(); code != exitOK || strings.Contains(c.output(), adminLine) || !strings.Contains(c.output(), "Nothing to restore.") {
		t.Errorf("a needless restore: exit %d", code)
	}

	places := []string{dir}
	if runtime.GOOS == "linux" { // a home folder on GitHub has files of root anyway
		places = append(places, u.HomeDir)
	}
	out, err := exec.Command("find", append(places, "-user", "0")...).CombinedOutput()
	if err != nil || len(out) > 0 {
		t.Errorf("files of root in the user's folders: %v\n%s", err, out)
	}
	if fi, err := os.Stat(filepath.Join(dir, "tether-utility")); err != nil || fi.Sys().(*syscall.Stat_t).Uid != uint32(uid) {
		t.Errorf("the program was not built by the user: %v", err)
	}
}
