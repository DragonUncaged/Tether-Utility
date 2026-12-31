package main

import (
	"bufio"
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

	"golang.org/x/term"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/discovery"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/qrpayload"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

// phone is where and how to log in.
type phone struct {
	host string // an IP literal
	port int
	auth socks5.Auth
}

type phoneFlags struct {
	host, user string
	port       int
	qr         bool
}

func (f *phoneFlags) register(fs *flag.FlagSet) {
	fs.StringVar(&f.host, "host", "", "")
	fs.IntVar(&f.port, "port", 1080, "")
	fs.StringVar(&f.user, "user", "", "")
	fs.BoolVar(&f.qr, "qr", false, "")
}

// input is where missing answers come from; tests replace it.
type input struct {
	in       *bufio.Reader
	terminal bool
	secret   func(prompt string) (string, error)
	getenv   func(string) string
	gateway  func() net.IP
	lookup   func(string) ([]net.IP, error)
}

func realInput() *input {
	return &input{
		in:       bufio.NewReader(os.Stdin),
		terminal: term.IsTerminal(int(os.Stdin.Fd())),
		secret:   readSecret,
		getenv:   os.Getenv,
		gateway:  discovery.GuessGateway,
		lookup:   net.LookupIP,
	}
}

// resolve fills in what the flags left out: from the environment, then by
// asking, or from standard input when nobody is there to ask.
func (f phoneFlags) resolve(in *input) (phone, error) {
	qrText := in.getenv(brand.EnvPrefix + "QR")
	if f.qr || qrText != "" {
		if f.host != "" || f.user != "" {
			return phone{}, errors.New("use either the pairing text or --host and --user, not both")
		}
		var err error
		switch {
		case qrText != "":
		case in.terminal:
			qrText, err = in.secret("Paste the pairing text from the app (it stays hidden): ")
		default:
			var b []byte
			b, err = io.ReadAll(io.LimitReader(in.in, qrpayload.MaxSize+1))
			qrText = string(b)
		}
		if err != nil {
			return phone{}, err
		}
		p, err := qrpayload.Parse(qrText)
		if err != nil {
			return phone{}, err
		}
		if p.Kind != qrpayload.KindPair {
			return phone{}, errors.New("that is not the pairing text from the app. Use --host, --port and --user instead")
		}
		ph := phone{host: p.Socks.Host, port: p.Socks.Port}
		if p.Socks.Auth != nil {
			ph.auth = socks5.Auth(*p.Socks.Auth)
		}
		return in.finish(ph)
	}

	ph := phone{host: f.host, port: f.port, auth: socks5.Auth{User: f.user, Pass: in.getenv(brand.EnvPrefix + "PASSWORD")}}
	var err error
	if ph.host == "" {
		guess := ""
		if in.terminal {
			if gw := in.gateway(); gw != nil {
				guess = gw.String()
			}
		}
		if ph.host, err = in.ask("Address shown in the app", guess, "--host"); err != nil {
			return phone{}, err
		}
		answer, err := in.ask("Port", strconv.Itoa(ph.port), "--port")
		if err != nil {
			return phone{}, err
		}
		if ph.port, err = strconv.Atoi(answer); err != nil {
			return phone{}, fmt.Errorf("%q is not a port number", answer)
		}
	}
	if ph.auth.User == "" {
		if ph.auth.User, err = in.ask("Username", "", "--user"); err != nil {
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
			return phone{}, fmt.Errorf("no password given. Set %sPASSWORD or send it on standard input", brand.EnvPrefix)
		}
	}
	return in.finish(ph)
}

// finish turns a host name into an address and checks the ranges.
func (in *input) finish(ph phone) (phone, error) {
	if ph.port < 1 || ph.port > 65535 {
		return phone{}, fmt.Errorf("port %d is not between 1 and 65535", ph.port)
	}
	if err := ph.auth.Validate(); err != nil {
		return phone{}, err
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
	return strings.TrimSpace(s), nil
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
