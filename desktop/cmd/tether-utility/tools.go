package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/discovery"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/qrpayload"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

const hidden = "(hidden)"

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func failOrCancelled(ctx context.Context, err error) int {
	if ctx.Err() != nil {
		say("Cancelled.")
		return exitFailed
	}
	return fail(err)
}

func cmdProbe(args []string) int {
	fs := flag.NewFlagSet("probe", flag.ContinueOnError)
	var pf phoneFlags
	fs.StringVar(&pf.host, "host", "", "")
	fs.IntVar(&pf.port, "port", 1080, "")
	if code := parse(fs, args); code >= 0 {
		return code
	}
	if pf.host == "" {
		fmt.Fprintln(os.Stderr, "probe: --host is missing.")
		return exitUsage
	}
	res := probe.Probe(context.Background(), pf.host, pf.port, 3*time.Second)
	printJSON(res)
	if !res.OK {
		return exitFailed
	}
	return exitOK
}

func cmdScan(args []string) int {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	port := fs.Int("port", 1080, "")
	if code := parse(fs, args); code >= 0 {
		return code
	}
	found, ok := discovery.Scan(context.Background(), discovery.LocalCandidates(), *port, 400*time.Millisecond, 64)
	if !ok {
		return fail(fmt.Errorf("no sharing phone answers on port %d in this network", *port))
	}
	printJSON(found)
	return exitOK
}

// cmdConfig prints what connect would give the engine, without the password.
func cmdConfig(args []string) int {
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	mode := fs.String("mode", string(engine.ModeTunnel), "")
	host := fs.String("host", "", "")
	port := fs.Int("port", 1080, "")
	user := fs.String("user", "", "")
	localPort := fs.Int("local-port", 2080, "")
	platform := fs.String("platform", runtime.GOOS, "")
	if code := parse(fs, args); code >= 0 {
		return code
	}
	o := engine.Options{Host: *host, Port: *port, Mode: engine.Mode(*mode), Platform: *platform, LocalPort: *localPort}
	if *user != "" {
		o.Auth = socks5.Auth{User: *user, Pass: hidden}
	}
	out, err := engine.Build(o)
	if err != nil {
		return fail(err)
	}
	fmt.Println(string(out))
	return exitOK
}

func cmdQR(args []string) int {
	if code := parse(flag.NewFlagSet("qr", flag.ContinueOnError), args); code >= 0 {
		return code
	}
	in := realInput()
	if in.terminal {
		fmt.Fprintln(os.Stderr, "Paste the pairing text and press Enter:")
	}
	text, err := in.line()
	if err != nil {
		return fail(err)
	}
	p, err := qrpayload.Parse(text)
	if err != nil {
		return fail(err)
	}
	if p.Wifi != nil && p.Wifi.Password != "" {
		p.Wifi.Password = hidden
	}
	if p.Socks != nil && p.Socks.Auth != nil {
		p.Socks.Auth.Pass = hidden
	}
	printJSON(p)
	if p.Kind != qrpayload.KindPair {
		return fail(errors.New("this is readable, but it is not the app's pairing text"))
	}
	return exitOK
}
