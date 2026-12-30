// Package sysproxy sets and restores the OS-level proxy setting for the
// "Browsers and most apps" mode. Desktop only, no root.
//
// Each function returns argv slices (or, for Windows, says TODO) so one Runner
// can execute them. The real app must SNAPSHOT the previous settings before
// applying (e.g. GNOME `gsettings get org.gnome.system.proxy mode`), or at
// minimum restore to the "off/none" defaults shown here.
package sysproxy

import (
	"strings"
)

// Kind is the detected system proxy implementation.
type Kind string

const (
	KindNone    Kind = ""
	KindGNOME   Kind = "gnome"
	KindKDE     Kind = "kde"
	KindMacOS   Kind = "macos"
	KindWindows Kind = "windows"
)

// Detect picks the implementation from the OS and the desktop environment.
// getenv is injected for tests (pass os.Getenv in production).
func Detect(goos string, getenv func(string) string) Kind {
	switch goos {
	case "darwin":
		return KindMacOS
	case "windows":
		return KindWindows
	case "linux":
		if getenv == nil {
			return KindGNOME
		}
		desk := strings.ToLower(getenv("XDG_CURRENT_DESKTOP"))
		if strings.Contains(desk, "kde") {
			return KindKDE
		}
		// GNOME, Cinnamon, MATE, XFCE (uses gsettings too), unknown -> GNOME
		return KindGNOME
	}
	return KindNone
}

// ApplyCommands sets the system proxy to host:port.
// service is the macOS network service name (e.g. "Wi-Fi"); unused elsewhere.
func ApplyCommands(kind Kind, host string, port int, service string) [][]string {
	switch kind {
	case KindGNOME:
		return [][]string{
			{"gsettings", "set", "org.gnome.system.proxy", "mode", "manual"},
			{"gsettings", "set", "org.gnome.system.proxy.socks", "host", host},
			{"gsettings", "set", "org.gnome.system.proxy.socks", "port", itoa(port)},
			{"gsettings", "set", "org.gnome.system.proxy", "ignore-hosts",
				"['localhost', '127.0.0.0/8', '::1', '" + host + "']"},
		}
	case KindKDE:
		// KDE stores "<host> <port>" for socksProxy. kwriteconfig6 for Plasma 6,
		// kwriteconfig5 for Plasma 5 — the app should pick what exists.
		return [][]string{
			{"kwriteconfig6", "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "ProxyType", "1"},
			{"kwriteconfig6", "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "socksProxy", host + " " + itoa(port)},
			{"qdbus", "org.kde.kded6", "/modules/proxyscout", "reload"},
		}
	case KindMacOS:
		return [][]string{
			{"networksetup", "-setsocksfirewallproxy", service, host, itoa(port)},
			{"networksetup", "-setsocksfirewallproxystate", service, "on"},
		}
	case KindWindows:
		// TODO(agent): WinINet registry, not a command line:
		//   HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings
		//     ProxyEnable = 1  (DWORD)
		//     ProxyServer = "socks=" + host + ":" + port  (REG_SZ)
		//     ProxyOverride = "<local>"
		//   then InternetSetOption(NULL, INTERNET_OPTION_SETTINGS_CHANGED=39, ...)
		//   and INTERNET_OPTION_REFRESH=37 (via syscall or a small helper).
		return nil
	}
	return nil
}

// RestoreCommands returns the proxy to its default (off).
func RestoreCommands(kind Kind, service string) [][]string {
	switch kind {
	case KindGNOME:
		return [][]string{
			{"gsettings", "set", "org.gnome.system.proxy", "mode", "none"},
		}
	case KindKDE:
		return [][]string{
			{"kwriteconfig6", "--file", "kioslaverc", "--group", "Proxy Settings", "--key", "ProxyType", "0"},
			{"qdbus", "org.kde.kded6", "/modules/proxyscout", "reload"},
		}
	case KindMacOS:
		return [][]string{
			{"networksetup", "-setsocksfirewallproxystate", service, "off"},
		}
	case KindWindows:
		// TODO(agent): ProxyEnable = 0 + the two InternetSetOption calls.
		return nil
	}
	return nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
