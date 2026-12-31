package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/netguard"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/socks5"
)

// checkURL answers 204 with no content. Android phones use it themselves.
const checkURL = "http://connectivitycheck.gstatic.com/generate_204"

// healthEvery is the time between two looks at the phone. Tests shorten it.
var healthEvery = 5 * time.Second

func say(format string, a ...any) { fmt.Printf(format+"\n", a...) }

func cmdConnect(args []string) int {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	var pf phoneFlags
	pf.register(fs)
	mode := fs.String("mode", string(engine.ModeTunnel), "")
	localPort := fs.Int("local-port", 2080, "")
	verbose := fs.Bool("verbose", false, "")
	if code := parse(fs, args); code >= 0 {
		return code
	}
	if err := trustDirs(); err != nil {
		return fail(err)
	}
	m := engine.Mode(*mode)
	if m != engine.ModeTunnel && m != engine.ModeLocal {
		fmt.Fprintf(os.Stderr, "connect: --mode must be tunnel or local, not %q.\n", *mode)
		return exitUsage
	}
	if m == engine.ModeTunnel {
		if !proc.IsAdmin() {
			return fail(errNeedAdmin("connect"))
		}
		if pending, err := stateStore().Pending(); err != nil {
			return fail(err)
		} else if pending != nil {
			if s, _ := readSession(tunnelSessionPath()); s != nil && proc.Alive(s.PID) && s.engineRunning() {
				return fail(errRunning)
			}
			return fail(netguard.ErrPending)
		}
	} else if err := portFree(*localPort); err != nil {
		return fail(err)
	}

	ph, err := pf.resolve(realInput())
	if err != nil {
		return fail(err)
	}

	// From here on Ctrl-C, a closed terminal and a shutdown all mean "clean up".
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()

	c := &connection{ph: ph, mode: m, localPort: *localPort}
	if *verbose {
		c.verbose = func(line string) { fmt.Fprintln(os.Stderr, "engine:", line) }
	}
	return c.run(ctx)
}

type connection struct {
	ph        phone
	mode      engine.Mode
	localPort int
	verbose   func(string)
}

func (c *connection) run(ctx context.Context) int {
	if err := socks5.CheckAuth(ctx, c.ph.host, c.ph.port, c.ph.auth, 5*time.Second); err != nil {
		return failOrCancelled(ctx, err)
	}

	dir := systemDir()
	if c.mode == engine.ModeLocal {
		var err error
		if dir, err = userDir(); err != nil {
			return fail(err)
		}
	}
	f := &engine.Fetcher{
		Dir: filepath.Join(dir, "engine"),
		// On the app's own hotspot the only way out is through the phone.
		Dialers: []engine.DialFunc{(&net.Dialer{Timeout: 5 * time.Second}).DialContext, c.dialThroughPhone},
		Log:     func(s string) { say("%s", s) },
	}
	bin, err := f.Ensure(ctx)
	if err != nil {
		return failOrCancelled(ctx, err)
	}
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		bin = real
	}

	opts := engine.Options{
		Host: c.ph.host, Port: c.ph.port, Auth: c.ph.auth, Mode: c.mode,
		Platform: runtime.GOOS, LocalPort: c.localPort,
	}
	var ifaces []string
	if c.mode == engine.ModeTunnel {
		if opts.Uplink, ifaces, err = uplinks(c.ph.host); err != nil {
			return fail(err)
		}
	}
	cfg, err := engine.Build(opts)
	if err != nil {
		return fail(err)
	}
	if err := engine.Check(ctx, bin, cfg); err != nil {
		return failOrCancelled(ctx, err)
	}
	if c.mode == engine.ModeTunnel {
		return c.runTunnel(ctx, bin, cfg, ifaces)
	}
	return c.runLocal(ctx, bin, cfg)
}

func (c *connection) runLocal(ctx context.Context, bin string, cfg []byte) int {
	dir, err := userDir()
	if err != nil {
		return fail(err)
	}
	record := filepath.Join(dir, "sessions", strconv.Itoa(os.Getpid())+".json")
	defer os.Remove(record)
	n := c.note(bin, record)
	p, err := engine.Start(ctx, bin, cfg, n.started, c.verbose)
	if err != nil {
		return failOrCancelled(ctx, err)
	}
	defer p.Stop()
	if err := n.ready(); err != nil {
		return fail(err)
	}

	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(c.localPort))
	say("")
	say("Connected. Set %s as the HTTP or SOCKS5 proxy in the apps that should", addr)
	say("use the phone. Nothing else on this computer changes. Press Ctrl-C to stop.")
	c.verify(ctx, &url.URL{Scheme: "http", Host: addr})

	err = c.watch(ctx, p, n)
	p.Stop()
	if err != nil {
		return fail(err)
	}
	say("Disconnected.")
	return exitOK
}

func (c *connection) runTunnel(ctx context.Context, bin string, cfg []byte, ifaces []string) int {
	lock, err := proc.TryLock(lockPath())
	if errors.Is(err, proc.ErrLocked) {
		return fail(errRunning)
	}
	if err != nil {
		return fail(err)
	}
	defer lock.Unlock()

	guard, err := netguard.New(runtime.GOOS, runCommand)
	if err != nil {
		return fail(err)
	}
	st, err := guard.Snapshot(ifaces)
	if err != nil {
		return fail(err)
	}
	store := stateStore()
	if err := store.Save(st); err != nil {
		return fail(err)
	}

	// The original settings are on disk. Every way out of here restores them.
	err = c.tunnel(ctx, bin, cfg, guard, st)
	if ctx.Err() != nil {
		say("")
	}
	proc.IgnoreInterrupts()
	say("Putting the network settings back...")
	if rerr := guard.Restore(st); rerr != nil {
		if err != nil {
			fail(err)
		}
		fmt.Fprintln(os.Stderr, "Error: the network settings could not be put back:", rerr)
		fmt.Fprintln(os.Stderr, "They are still saved. Run \"restore\" to try again.")
		return exitNotRestored
	}
	if cerr := store.Clear(); cerr != nil {
		return fail(cerr)
	}
	_ = os.Remove(tunnelSessionPath())
	if err != nil && ctx.Err() == nil {
		fail(err)
		say("The network settings are back to what they were.")
		return exitFailed
	}
	say("Disconnected. The network settings are back to what they were.")
	return exitOK
}

// tunnel runs from the first change until it is time to undo it. The engine has
// stopped by the time it returns.
func (c *connection) tunnel(ctx context.Context, bin string, cfg []byte, guard netguard.Guard, st netguard.State) error {
	// Settings first: the engine drops all connections when it sees the network
	// change, so changing it afterwards would cut the first ones.
	if err := guard.Apply(st, engine.TunnelDNS); err != nil {
		return err
	}
	n := c.note(bin, tunnelSessionPath())
	p, err := engine.Start(ctx, bin, cfg, n.started, c.verbose)
	if err != nil {
		return err
	}
	defer p.Stop()
	if err := n.ready(); err != nil {
		return err
	}
	say("")
	say("Connected. This whole computer now uses the phone. Press Ctrl-C to stop.")
	c.verify(ctx, nil)
	return c.watch(ctx, p, n)
}

// note keeps the record of this connection up to date.
type note struct {
	path string
	s    session
}

func (c *connection) note(bin, path string) *note {
	s := session{
		Mode: string(c.mode), Host: c.ph.host, Port: c.ph.port,
		NoLogin: c.ph.auth == (socks5.Auth{}), PID: os.Getpid(), Engine: bin, Since: time.Now().UTC().Truncate(time.Second),
	}
	if c.mode == engine.ModeLocal {
		s.LocalPort = c.localPort
	}
	return &note{path, s}
}

func (n *note) started(pid int) error {
	n.s.EnginePID = pid
	return n.s.write(n.path)
}

func (n *note) ready() error {
	n.s.Ready = true
	return n.s.write(n.path)
}

func (n *note) refused(now bool) {
	if n.s.Refused != now {
		n.s.Refused = now
		_ = n.s.write(n.path) // only "status" is the worse for it
	}
}

// verify loads a tiny page through the connection. Failing only warns: the phone
// may have no signal right now, and the connection starts to work once it does.
func (c *connection) verify(ctx context.Context, proxy *url.URL) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tr := &http.Transport{DisableKeepAlives: true}
	if proxy != nil {
		tr.Proxy = http.ProxyURL(proxy)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, checkURL, nil)
	if err != nil {
		return
	}
	resp, err := tr.RoundTrip(req)
	if err == nil {
		resp.Body.Close()
		if resp.StatusCode == http.StatusNoContent {
			say("A test page loaded through the phone.")
			return
		}
		err = errors.New(resp.Status)
	}
	if ctx.Err() == nil || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		say("Warning: a test page did not load through the phone (%v). Check that the phone itself is online.", err)
	}
}

// watch waits for Ctrl-C (nil) or for the engine to die (an error), and reports
// when the phone goes away and comes back.
func (c *connection) watch(ctx context.Context, p *engine.Process, n *note) error {
	tick := time.NewTicker(healthEvery)
	defer tick.Stop()
	misses, told := 0, ""
	tell := func(problem string) {
		if problem != told {
			told = problem
			say("%s", problem)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.Done():
			return p.Err()
		case <-tick.C:
		}
		err := socks5.CheckAuth(ctx, c.ph.host, c.ph.port, c.ph.auth, 3*time.Second)
		switch {
		case ctx.Err() != nil:
		case err == nil:
			if told != "" {
				say("The phone is back.")
			}
			misses, told = 0, ""
			n.refused(false)
		case errors.Is(err, socks5.ErrAuthRejected):
			n.refused(true)
			tell("The phone now has a different username or password. Press Ctrl-C and connect again.")
		case errors.Is(err, socks5.ErrLoginWanted), errors.Is(err, socks5.ErrNoLoginWanted):
			tell(fmt.Sprintf("No connection: %s. Press Ctrl-C and connect again.", loginChanged(errors.Is(err, socks5.ErrLoginWanted))))
		case told != "":
		default:
			if misses++; misses < 2 {
				continue
			}
			if c.mode == engine.ModeTunnel {
				tell("The phone has stopped answering. Traffic is stopped and does not fall back to another connection.\n" +
					"It continues when the phone is back. To use your normal connection, press Ctrl-C.")
			} else {
				tell("The phone has stopped answering. Apps that use the proxy port have no connection until it is back.")
			}
		}
	}
}

func (c *connection) dialThroughPhone(ctx context.Context, _, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return nil, err
	}
	return socks5.Dial(ctx, c.ph.host, c.ph.port, c.ph.auth, host, n, 15*time.Second)
}

// uplinks returns the interface that leads to the phone, for pinning the
// engine's own connection, and all interfaces whose DNS and IPv6 settings
// matter: that one and the one with the default route.
func uplinks(host string) (pin string, all []string, err error) {
	toPhone, err := outgoing(host)
	if err != nil {
		return "", nil, fmt.Errorf("no route to the phone: %w", err)
	}
	// Tests run the phone on this same computer. There is nothing to pin then.
	if toPhone.Flags&net.FlagLoopback == 0 && !ownAddress(host) {
		pin = toPhone.Name
	}
	ifaces := []*net.Interface{toPhone}
	if def, err := outgoing("8.8.8.8"); err == nil {
		ifaces = append(ifaces, def)
	}
	for _, i := range ifaces {
		if i.Flags&net.FlagLoopback == 0 && !slices.Contains(all, i.Name) {
			all = append(all, i.Name)
		}
	}
	if len(all) == 0 {
		return "", nil, errors.New("found no network interface to use")
	}
	return pin, all, nil
}

// outgoing finds the interface the system would use to reach host. Connecting a
// UDP socket picks a route but sends nothing.
func outgoing(host string) (*net.Interface, error) {
	conn, err := net.Dial("udp", net.JoinHostPort(host, "53"))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	local := conn.LocalAddr().(*net.UDPAddr).IP
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	for i := range ifaces {
		addrs, err := ifaces[i].Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.Equal(local) {
				return &ifaces[i], nil
			}
		}
	}
	return nil, fmt.Errorf("no interface has the address %s", local)
}

func ownAddress(host string) bool {
	addrs, _ := net.InterfaceAddrs()
	ip := net.ParseIP(host)
	return slices.ContainsFunc(addrs, func(a net.Addr) bool {
		n, ok := a.(*net.IPNet)
		return ok && n.IP.Equal(ip)
	})
}

func portFree(port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("--local-port %d is not between 1 and 65535", port)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("port %d on this computer is taken. Pick another with --local-port", port)
	}
	return ln.Close()
}

// runCommand runs a system tool and reports its own message when it fails.
func runCommand(name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	proc.Shield(cmd) // a second Ctrl-C must not break off the restoring
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		return "", fmt.Errorf("%s: %w: %s", filepath.Base(name), err, msg)
	}
	return stdout.String(), nil
}
