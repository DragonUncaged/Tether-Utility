package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/engine"
	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
)

// cmdNeedsAdmin tells the scripts whether to ask for admin rights before they run
// the command in args: 0 for yes. It prints nothing about a mistake in args,
// because then the command itself runs and explains it.
func cmdNeedsAdmin(args []string) int {
	if len(args) == 0 || proc.IsAdmin() {
		return exitFailed
	}
	need := false
	switch args[0] {
	case "connect":
		var f connectFlags
		need = parses(f.set(), args[1:]) && engine.Mode(f.mode) == engine.ModeTunnel
	case "restore":
		var forget string
		need = parses(restoreFlags(&forget), args[1:]) && restoreNeedsAdmin()
	}
	if need {
		return exitOK
	}
	return exitFailed
}

func parses(fs *flag.FlagSet, args []string) bool {
	fs.SetOutput(io.Discard)
	return fs.Parse(args) == nil && fs.NArg() == 0
}

func restoreNeedsAdmin() bool {
	// An admin does not look at what this user's local mode has left (see userDir),
	// so this is the moment to clean that up.
	if stopOrphans() != nil {
		return false
	}
	s, st, err := unfinished()
	return s != nil || st != nil || errors.Is(err, os.ErrPermission)
}

// cmdOwnWindow runs the command in args in a window that Windows has opened only
// for it, and that disappears with it. So it waits until somebody has read how it
// went, except when connect ended well: then somebody has just pressed Ctrl-C.
func cmdOwnWindow(args []string) int {
	code := run(args)
	if code != exitOK || args[0] != "connect" {
		fmt.Fprint(os.Stderr, "\nPress Enter to close this window.")
		_, _ = realInput().line()
	}
	return code
}
