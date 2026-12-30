//go:build wails

package main

import "runtime"

// platformOS returns "linux" | "darwin" | "windows" (the names engine.Build
// and the frontend expect).
func platformOS() string {
	switch runtime.GOOS {
	case "darwin", "windows", "linux":
		return runtime.GOOS
	}
	return "linux"
}
