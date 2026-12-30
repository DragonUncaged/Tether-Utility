package settings

import "os"

// writeFile is a tiny test helper (kept in a separate file so the main test
// file reads as pure behaviour).
func writeFile(path string, b []byte) error {
	return os.WriteFile(path, b, 0o600)
}
