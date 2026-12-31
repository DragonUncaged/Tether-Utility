package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/discovery"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/probe"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/qrpayload"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

// phone is where and how to log in.
type phone struct {
	host string // an IP literal
	port int
	auth socks5.Auth // empty when the phone wants no login
}

func (p phone) addr() string { return net.JoinHostPort(p.host, strconv.Itoa(p.port)) }

type phoneFlags struct {
	host, user string
	port       int // 0 when not given
	qr         bool
}

const defaultPort = 1080

// byteOrderMark can come before piped text. Windows PowerShell 5.1 adds one when
// the console is set to UTF-8, whatever $OutputEncoding says.
const byteOrderMark = "\ufeff"

func (f *phoneFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.host, "host", "", "")
	fs.IntVar(&f.port, "port", 0, "")
	fs.StringVar(&f.user, "user", "", "")
	fs.BoolVar(&f.qr, "qr", false, "")
}

// input is where missing answers come from; tests replace it.
type input struct {
	in        *bufio.Reader
	terminal  bool
	secret    func(prompt string) (string, error)
	getenv    func(string) string
	lookup    func(string) ([]net.IP, error)
	probe     func(host string, port int) probe.Result
	atGateway func(ports []int) (discovery.Found, bool)
	scan      func(port int) (discovery.Found, bool)
}

func realInput() *input {
	ctx := context.Background()
	return &input{
		in:       bufio.NewReader(os.Stdin),
		terminal: term.IsTerminal(int(os.Stdin.Fd())),
		secret:   readSecret,
		getenv:   os.Getenv,
		lookup:   net.LookupIP,
		probe:    func(host string, port int) probe.Result { return probe.Probe(ctx, host, port, 5*time.Second) },
		atGateway: func(ports []int) (discovery.Found, bool) {
			return discovery.AtGateway(ctx, discovery.GuessGateway(), ports, 2*time.Second)
		},
		scan: func(port int) (discovery.Found, bool) {
			return discovery.Scan(ctx, discovery.LocalCandidates(), port, 400*time.Millisecond, 64)
		},
	}
}

// resolve finds the phone unless the flags or the environment name it, and asks
// for a login only when the phone wants one.
func (f phoneFlags) resolve(in *input) (phone, error) {
	ph := phone{host: f.host, port: f.port, auth: socks5.Auth{User: f.user, Pass: in.getenv(brand.EnvPrefix + "PASSWORD")}}
	qrText := in.getenv(brand.EnvPrefix + "QR")
	paired := f.qr || qrText != ""
	var err error
	switch {
	case paired && (f.host != "" || f.user != ""):
		err = errors.New("use either the pairing text or --host and --user, not both")
	case paired:
		ph, err = in.pairing(qrText)
	case f.host == "":
		ph.host, ph.port, err = in.find(f.port)
	case f.port == 0:
		ph.port = defaultPort
	}
	if err != nil {
		return phone{}, err
	}
	if ph, err = in.finish(ph); err != nil {
		return phone{}, err
	}

	say("Checking the phone at %s...", ph.addr())
	answer := in.probe(ph.host, ph.port)
	switch {
	case !answer.OK && strings.HasPrefix(answer.Err, "dial: "):
		return phone{}, errNoAnswer(answer.Err)
	case !answer.OK:
		return phone{}, fmt.Errorf("something is at that address, but it does not answer like the sharing app (%s)", answer.Err)
	case !answer.AuthRequired:
		if ph.auth != (socks5.Auth{}) {
			say("The phone needs no login, so the one you gave is not used.")
			ph.auth = socks5.Auth{}
		}
		return ph, nil
	case paired && ph.auth == (socks5.Auth{}):
		return phone{}, errors.New("the phone wants a login, but this pairing text has none. Copy it from the app again")
	}
	return in.login(ph)
}

// pairing reads the pairing text, unless the environment had it.
func (in *input) pairing(text string) (phone, error) {
	var err error
	switch {
	case text != "":
	case in.terminal:
		text, err = in.secret("Paste the pairing text from the app (it stays hidden): ")
	default:
		var b []byte
		b, err = io.ReadAll(io.LimitReader(in.in, qrpayload.MaxSize+1+int64(len(byteOrderMark))))
		text = strings.TrimPrefix(string(b), byteOrderMark)
	}
	if err != nil {
		return phone{}, err
	}
	p, err := qrpayload.Parse(text)
	if err != nil {
		return phone{}, err
	}
	if p.Kind != qrpayload.KindPair {
		return phone{}, errors.New("that is not the pairing text from the app. Use --host and --port instead")
	}
	ph := phone{host: p.Socks.Host, port: p.Socks.Port}
	if p.Socks.Auth != nil {
		ph.auth = socks5.Auth(*p.Socks.Auth)
	}
	return ph, nil
}

// find looks for the phone. On a hotspot it is this computer's gateway, and all
// traffic goes through the gateway anyway. Any other device needs a yes: on a
// shared Wi-Fi anybody can pretend to be the phone.
func (in *input) find(port int) (string, int, error) {
	ports := discovery.Ports()
	if port != 0 {
		ports = []int{port}
	}
	if gw, ok := in.atGateway(ports); ok {
		say("Found the phone at %s. It is this computer's gateway.", gw.Host)
		return gw.Host, gw.Port, nil
	}
	say("The phone is not this computer's gateway. Looking for it on the network...")
	if port == 0 {
		port = defaultPort
	}
	found, ok := in.scan(port)
	if !ok {
		return "", 0, errors.New("no sharing phone found. Check that sharing is on and that this computer is on the phone's Wi-Fi, or give the address and port with --host and --port. The app shows them under Connection details")
	}
	if !in.terminal {
		return "", 0, fmt.Errorf("a device at %s answers like the sharing phone, but anybody on this network could do that. If the app shows this address under Connection details, add --host %s", found.Host, found.Host)
	}
	say("A device at %s answers like the sharing phone. Anybody on this network could do", found.Host)
	say("that, so check that the app shows the same address, under Connection details.")
	answer, err := in.ask("Is it the same? yes or no", "no", "")
	if err != nil {
		return "", 0, err
	}
	if a := strings.ToLower(answer); a != "y" && a != "yes" {
		return "", 0, errors.New("not connected. Give the address shown in the app with --host")
	}
	return found.Host, found.Port, nil
}

// login asks for what is missing of the username and password.
func (in *input) login(ph phone) (phone, error) {
	var err error
	if ph.auth.User == "" {
		if ph.auth.User, err = in.ask("Username", "", "the phone wants a login, and --user"); err != nil {
			return phone{}, err
		}
	}
	if ph.auth.Pass == "" {
		if in.terminal {
			ph.auth.Pass, err = in.secret("Password (it stays hidden): ")
		} else {
			ph.auth.Pass, err = in.line()
		}
		if err != nil {
			return phone{}, err
		}
		if ph.auth.Pass == "" {
			return phone{}, fmt.Errorf("the phone wants a login, and no password was given. Set %sPASSWORD or send it on standard input", brand.EnvPrefix)
		}
	}
	return ph, ph.auth.Validate()
}

// finish turns a host name into an address and checks the port.
func (in *input) finish(ph phone) (phone, error) {
	if ph.port < 1 || ph.port > 65535 {
		return phone{}, fmt.Errorf("port %d is not between 1 and 65535", ph.port)
	}
	if a, err := netip.ParseAddr(ph.host); err == nil && a.Zone() == "" {
		ph.host = a.Unmap().String()
		return ph, nil
	}
	ips, err := in.lookup(ph.host)
	if err != nil {
		return phone{}, fmt.Errorf("%q is not an address: %w", ph.host, err)
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			ph.host = v4.String()
			return ph, nil
		}
	}
	return phone{}, fmt.Errorf("%q has no IPv4 address", ph.host)
}

func (in *input) ask(what, def, flagName string) (string, error) {
	if !in.terminal {
		if def != "" {
			return def, nil
		}
		return "", fmt.Errorf("%s is missing", flagName)
	}
	if def != "" {
		fmt.Fprintf(os.Stderr, "%s [%s]: ", what, def)
	} else {
		fmt.Fprintf(os.Stderr, "%s: ", what)
	}
	s, err := in.line()
	if err != nil {
		return "", err
	}
	if s == "" {
		s = def
	}
	if s == "" {
		return "", fmt.Errorf("%s is missing", strings.ToLower(what))
	}
	return s, nil
}

func (in *input) line() (string, error) {
	s, err := in.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(strings.TrimPrefix(s, byteOrderMark)), nil
}

// readSecret reads a line without showing it. Ctrl-C at this point must not
// leave the terminal with its echo turned off.
func readSecret(prompt string) (string, error) {
	fd := int(os.Stdin.Fd())
	old, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-sig:
			_ = term.Restore(fd, old)
			fmt.Fprintln(os.Stderr)
			os.Exit(130)
		case <-done:
		}
	}()
	fmt.Fprint(os.Stderr, prompt)
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return strings.TrimSpace(string(b)), err
}
