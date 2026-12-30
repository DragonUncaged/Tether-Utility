// Command tlucli is the headless v0 of the desktop app (plan Phase 1): the
// same packages the Wails GUI uses, driven from a terminal. It is the
// acceptance tool for Phase 0/1 — if tlucli works against the Android spike,
// the GUI has nothing left to invent.
//
// Subcommands:
//
//	tlucli probe  -host 192.168.43.1 -port 1080
//	tlucli config -mode tunnel -host 192.168.43.1 -port 1080 > sing-box.json
//	tlucli scan   -port 1080
//	tlucli qr     -host 192.168.43.1 -port 1080 -ssid TLU-AB12CD -pass secret
//	tlucli qr     -decode 'WIFI:T:WPA;S:x;P:y;;'
//
// Exit codes: 0 ok, 1 the operation failed (probe negative, nothing found,
// bad payload), 2 usage.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"example.com/tlu-desktop/internal/discovery"
	"example.com/tlu-desktop/internal/engine"
	"example.com/tlu-desktop/internal/probe"
	"example.com/tlu-desktop/internal/qrpayload"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var code int
	switch os.Args[1] {
	case "probe":
		code = cmdProbe(os.Args[2:])
	case "config":
		code = cmdConfig(os.Args[2:])
	case "scan":
		code = cmdScan(os.Args[2:])
	case "qr":
		code = cmdQR(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "tlucli: unknown command %q\n\n", os.Args[1])
		usage()
		code = 2
	}
	os.Exit(code)
}

func usage() {
	fmt.Fprint(os.Stderr, `tlucli — Tether Link Utility desktop CLI template

  probe  -host IP -port N [-timeout 3s]
  config -mode tunnel|system|local -host IP -port N [-platform linux|darwin|windows]
         [-local-port 2080] [-log sing-box.log]
  scan   -port N [-timeout 400ms] [-concurrency 64]
  qr     -host IP -port N [-ssid S -pass P -name NAME]
  qr     -decode TEXT
`)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func cmdProbe(args []string) int {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	host := fs.String("host", "", "sharing device IP")
	port := fs.Int("port", 1080, "SOCKS5 port")
	timeout := fs.Duration("timeout", 3*time.Second, "per-probe timeout")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *host == "" {
		fmt.Fprintln(os.Stderr, "tlucli probe: -host is required")
		return 2
	}
	res := probe.Probe(context.Background(), *host, *port, *timeout)
	printJSON(res)
	if !res.OK {
		return 1
	}
	return 0
}

func cmdConfig(args []string) int {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	host := fs.String("host", "", "sharing device IP")
	port := fs.Int("port", 1080, "SOCKS5 port")
	mode := fs.String("mode", "tunnel", "tunnel | system | local")
	platform := fs.String("platform", "linux", "linux | darwin | windows")
	localPort := fs.Int("local-port", 0, "local mixed inbound port (system/local modes)")
	logFile := fs.String("log", "", "sing-box log file (optional)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	out, err := engine.Build(engine.Options{
		Host:      *host,
		Port:      *port,
		Mode:      engine.Mode(*mode),
		Platform:  *platform,
		LocalPort: *localPort,
		LogFile:   *logFile,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "tlucli config:", err)
		return 1
	}
	os.Stdout.Write(out)
	os.Stdout.Write([]byte("\n"))
	return 0
}

func cmdScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	port := fs.Int("port", 1080, "SOCKS5 port to probe")
	timeout := fs.Duration("timeout", 400*time.Millisecond, "per-host timeout")
	concurrency := fs.Int("concurrency", 64, "parallel probes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	targets := discovery.LocalCandidates()
	fmt.Fprintf(os.Stderr, "tlucli scan: %d candidate(s)\n", len(targets))
	if len(targets) == 0 {
		fmt.Fprintln(os.Stderr, "tlucli scan: no candidates (no non-loopback IPv4 interface?)")
		return 1
	}
	found, ok := discovery.Scan(context.Background(), targets, *port, *timeout, *concurrency)
	if !ok {
		fmt.Fprintln(os.Stderr, "tlucli scan: not_found")
		return 1
	}
	printJSON(found)
	return 0
}

func cmdQR(args []string) int {
	fs := flag.NewFlagSet("qr", flag.ContinueOnError)
	host := fs.String("host", "", "SOCKS5 host")
	port := fs.Int("port", 1080, "SOCKS5 port")
	ssid := fs.String("ssid", "", "hotspot SSID (optional)")
	pass := fs.String("pass", "", "hotspot password (optional)")
	name := fs.String("name", "", "device name shown on the joiner (optional)")
	decode := fs.String("decode", "", "decode a QR text instead of encoding")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *decode != "" {
		p, err := qrpayload.Parse(*decode)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tlucli qr:", err)
			return 1
		}
		printJSON(p)
		return 0
	}

	p := qrpayload.Payload{
		Name:  *name,
		Socks: &qrpayload.Socks{Host: *host, Port: *port},
	}
	if *ssid != "" {
		p.Wifi = &qrpayload.Wifi{SSID: *ssid, Password: *pass, Sec: "WPA"}
	}
	text, err := qrpayload.Encode(p)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tlucli qr:", err)
		return 1
	}
	fmt.Println(text)
	return 0
}
