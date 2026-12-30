//go:build !wails

// Command tlu-desktop is the desktop GUI (Wails v2). The GUI layer lives in
// main_wails.go behind the "wails" build tag so that `go build ./...` works
// without the Wails dependency being present.
//
// To build with the GUI:
//
//	go get github.com/wailsapp/wails/v2@latest
//	go build -tags wails -o tlu-desktop ./cmd/tlu-desktop
//
// Linux also needs the WebKitGTK dev headers (libwebkit2gtk-4.1-dev); macOS
// uses the bundled WKWebView; Windows needs WebView2 (Evergreen runtime).
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, `tlu-desktop: this binary was built without the Wails GUI.

Rebuild with:  go build -tags wails ./cmd/tlu-desktop
Headless CLI:  go run ./cmd/tlucli help`)
	os.Exit(1)
}
