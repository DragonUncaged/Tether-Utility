// Command tether-utility connects a computer to the internet through a phone
// that runs the Tether Utility app. People start it through tether.sh or
// tether.ps1, which only find or build this program and pass the arguments on.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/brand"
)

const (
	exitOK          = 0
	exitFailed      = 1
	exitUsage       = 2
	exitNotRestored = 3 // the network settings still need "restore"
)

func main() {
	// A write to a closed pipe normally ends a Go program on the spot. After
	// Ctrl-C in "connect | tee log" that would skip restoring the network.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return exitUsage
	}
	cmds := map[string]func([]string) int{
		"connect": cmdConnect,
		"restore": cmdRestore,
		"status":  cmdStatus,
		"scan":    cmdScan,
		"probe":   cmdProbe,
		"config":  cmdConfig,
		"qr":      cmdQR,
	}
	switch args[0] {
	case "help", "-h", "-help", "--help":
		usage(os.Stdout)
		return exitOK
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n", args[0])
		usage(os.Stderr)
		return exitUsage
	}
	return cmd(args[1:])
}

func usage(w io.Writer) {
	fmt.Fprintf(w, `%s: use your phone's internet connection on this computer.

Commands
  connect   Connect through the phone. Press Ctrl-C to disconnect.
  restore   Put the network settings back after a crash, a kill or a restart.
  status    Show whether you are connected and whether anything needs restoring.
  help      Show this text.

connect options
  --mode tunnel    The whole computer (default). Needs admin rights.
  --mode local     Only apps that you point at a proxy port on this computer.
                   Needs no admin rights and changes no settings.
  --host ADDRESS   The address shown in the app. Without it, connect looks for the
                   phone.
  --port PORT      The port shown in the app, if it is not 1080.
  --user NAME      The username shown in the app, if it requires a password.
  --qr             Read the pairing text from the app instead of the above.
  --local-port N   The port for --mode local (default 2080).
  --verbose        Show the engine's log. It names the sites you visit.

restore option
  --forget NAME    Leave out a network adapter that is gone for good.

You are asked for a login only if the phone wants one. The password and the pairing text are
never accepted as arguments, because other users can see those. For scripts, put
them in %sPASSWORD or %sQR, or send them on standard input.

Tools for troubleshooting
  scan [--port N]                Look for a sharing phone on this network.
  probe --host ADDRESS [--port]  Check that a phone answers. Sends no password.
  config --host ADDRESS ...      Print the engine configuration, password hidden.
  qr                             Check a pairing text read from standard input.
`, brand.Name, brand.EnvPrefix, brand.EnvPrefix)
}

// parse handles the flags of one command. It returns a negative code when the
// command should go on.
func parse(fs *flag.FlagSet, args []string) int {
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	err := fs.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		usage(os.Stdout)
		return exitOK
	case err != nil:
		fmt.Fprintf(os.Stderr, "%s: %v\nRun \"help\" to see the options.\n", fs.Name(), err)
		return exitUsage
	case fs.NArg() > 0:
		// Do not echo the argument: it may be a password someone put there.
		fmt.Fprintf(os.Stderr, "%s: unexpected extra argument. Run \"help\" to see the options.\n", fs.Name())
		return exitUsage
	}
	return -1
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "Error:", explain(err))
	return exitFailed
}
