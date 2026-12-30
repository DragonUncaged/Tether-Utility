package sysproxy

import "testing"

func TestDetect(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	cases := []struct {
		goos string
		desk string
		want Kind
	}{
		{"linux", "ubuntu:GNOME", KindGNOME},
		{"linux", "X-Cinnamon", KindGNOME},
		{"linux", "KDE", KindKDE},
		{"linux", "", KindGNOME},
		{"darwin", "", KindMacOS},
		{"windows", "", KindWindows},
		{"freebsd", "", KindNone},
	}
	for _, c := range cases {
		if got := Detect(c.goos, env(c.desk)); got != c.want {
			t.Errorf("Detect(%q,%q) = %q, want %q", c.goos, c.desk, got, c.want)
		}
	}
	if got := Detect("linux", nil); got != KindGNOME {
		t.Errorf("Detect with nil getenv = %q", got)
	}
}

func TestGNOMEApplyRestore(t *testing.T) {
	cmds := ApplyCommands(KindGNOME, "192.168.43.1", 1080, "")
	if len(cmds) != 4 {
		t.Fatalf("got %d commands, want 4", len(cmds))
	}
	first := cmds[0]
	if first[0] != "gsettings" || first[2] != "org.gnome.system.proxy" || first[4] != "manual" {
		t.Errorf("first command = %v", first)
	}
	// socks host/port land in the right schema keys:
	// gsettings set org.gnome.system.proxy.socks host <host>
	if cmds[1][2] != "org.gnome.system.proxy.socks" || cmds[1][3] != "host" || cmds[1][4] != "192.168.43.1" {
		t.Errorf("host command = %v", cmds[1])
	}
	// gsettings set org.gnome.system.proxy.socks port <port>
	if cmds[2][2] != "org.gnome.system.proxy.socks" || cmds[2][3] != "port" || cmds[2][4] != "1080" {
		t.Errorf("port command = %v", cmds[2])
	}
	// the phone's address must be in ignore-hosts or the app's own tunnel breaks
	if cmds[3][3] != "ignore-hosts" || len(cmds[3][4]) == 0 {
		t.Errorf("ignore-hosts command = %v", cmds[3])
	}

	rest := RestoreCommands(KindGNOME, "")
	if len(rest) != 1 || rest[0][4] != "none" {
		t.Fatalf("restore = %v", rest)
	}
}

func TestMacOSCommands(t *testing.T) {
	cmds := ApplyCommands(KindMacOS, "192.168.43.1", 1080, "Wi-Fi")
	if len(cmds) != 2 {
		t.Fatalf("got %d commands", len(cmds))
	}
	if cmds[0][1] != "-setsocksfirewallproxy" || cmds[0][2] != "Wi-Fi" {
		t.Errorf("set command = %v", cmds[0])
	}
	if cmds[1][1] != "-setsocksfirewallproxystate" || cmds[1][3] != "on" {
		t.Errorf("state command = %v", cmds[1])
	}
	rest := RestoreCommands(KindMacOS, "Wi-Fi")
	if len(rest) != 1 || rest[0][3] != "off" {
		t.Errorf("restore = %v", rest)
	}
}

func TestWindowsIsTODO(t *testing.T) {
	// Windows is implemented in WinINet, not a command: nil means TODO.
	if ApplyCommands(KindWindows, "10.0.0.1", 1080, "") != nil {
		t.Error("windows ApplyCommands should be nil until implemented")
	}
	if RestoreCommands(KindWindows, "") != nil {
		t.Error("windows RestoreCommands should be nil until implemented")
	}
}

func TestKDECommands(t *testing.T) {
	cmds := ApplyCommands(KindKDE, "192.168.43.1", 1080, "")
	if len(cmds) != 3 {
		t.Fatalf("got %d commands", len(cmds))
	}
	if cmds[1][0] != "kwriteconfig6" || cmds[1][len(cmds[1])-1] != "192.168.43.1 1080" {
		t.Errorf("socks command = %v", cmds[1])
	}
}
