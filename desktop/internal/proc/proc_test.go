package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAdminOnly(t *testing.T) {
	good, bad := []string{"/usr", "/usr/not-there/tether"}, []string{"/tmp", "/tmp/not-there"}
	if runtime.GOOS == "windows" {
		programs := os.Getenv("ProgramFiles")
		good = []string{filepath.Join(programs, "tether-utility"), filepath.Join(programs, "tether-utility", "engine")}
		bad = []string{programs, filepath.Join(programs, "Other"), filepath.Join(programs, "tether-utility", "..", "Other"), t.TempDir()}
	} else {
		open := filepath.Join(t.TempDir(), "open")
		link := filepath.Join(t.TempDir(), "link") // leads to a good folder, but can be replaced
		if err := os.Mkdir(open, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(open, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("/usr", link); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, open, filepath.Join(open, "not-there"))
		if !IsAdmin() {
			bad = append(bad, t.TempDir(), link)
		}
	}
	if runtime.GOOS == "darwin" {
		good = append(good, "/Library/Application Support/tether-utility")
	}
	for _, dir := range good {
		if err := AdminOnly(dir); err != nil {
			t.Errorf("refused %s: %v", dir, err)
		}
	}
	for _, dir := range bad {
		if AdminOnly(dir) == nil {
			t.Errorf("accepted %s", dir)
		}
	}
}
