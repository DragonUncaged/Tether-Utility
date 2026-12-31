// Package testdir makes temporary folders for tests. With admin rights the
// command refuses folders that other programs can change, and the usual
// temporary folder is one of those on macOS and Windows.
package testdir

import (
	"os"
	"runtime"
	"testing"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
)

// Make returns a new folder that the command accepts. The caller removes it.
func Make() (string, error) {
	base := ""
	if proc.IsAdmin() {
		base = "/tmp"
		if runtime.GOOS == "windows" {
			base = os.Getenv("ProgramFiles")
		}
	}
	return os.MkdirTemp(base, "tether-utility-test-")
}

// New is Make for one test, which also cleans up.
func New(t testing.TB) string {
	t.Helper()
	dir, err := Make()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
