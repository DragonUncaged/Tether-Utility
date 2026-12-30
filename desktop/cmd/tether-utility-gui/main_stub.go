//go:build !wails

// Command tether-utility-gui is the start of a desktop window for Tether
// Utility. It is not finished and cannot connect yet: use tether.sh or
// tether.ps1. It is a module of its own so that the command does not depend on
// the Wails toolkit.
//
// To work on it, put a page in frontend/ and run, in this folder:
//
//	go get github.com/wailsapp/wails/v2@latest
//	go build -tags wails .
//
// Linux also needs the WebKitGTK headers (libwebkit2gtk-4.1-dev), Windows the
// WebView2 runtime.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "The desktop window is not finished. Use tether.sh or tether.ps1 instead.")
	os.Exit(1)
}
