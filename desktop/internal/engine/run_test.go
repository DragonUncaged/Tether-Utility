package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DragonUncaged/Tether-Utility/desktop/internal/proc"
)

// TestMain lets the test binary play the engine: Start always passes
// "run -c stdin", and FAKE_ENGINE says how to behave.
func TestMain(m *testing.M) {
	behaviour := os.Getenv("FAKE_ENGINE")
	if behaviour == "" {
		os.Exit(m.Run())
	}
	cfg, _ := io.ReadAll(os.Stdin)
	for _, a := range os.Args {
		if strings.Contains(a, string(cfg)) {
			fmt.Println("FATAL the config is in the arguments")
			os.Exit(1)
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	switch behaviour {
	case "refuses":
		fmt.Println("\x1b[31mFATAL\x1b[0m[0000] cannot open the tunnel")
		os.Exit(1)
	case "crashes":
		fmt.Println("INFO sing-box started (0.00s)")
		time.Sleep(100 * time.Millisecond)
		fmt.Println("INFO visiting private.example")
		fmt.Println("ERROR something broke")
		os.Exit(3)
	case "ignores":
		signal.Ignore(os.Interrupt, syscall.SIGTERM)
		fmt.Println("INFO sing-box started (0.00s)")
		time.Sleep(time.Minute)
	case "hangs":
		time.Sleep(time.Minute)
	default:
		fmt.Println("INFO sing-box started (0.00s)")
		<-sig
	}
	os.Exit(0)
}

func start(t *testing.T, ctx context.Context, behaviour string) (*Process, error) {
	t.Helper()
	t.Setenv("FAKE_ENGINE", behaviour)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Start(ctx, self, []byte("secret-config"), func(int) error { return nil }, nil)
}

func TestStartAndStop(t *testing.T) {
	p, err := start(t, context.Background(), "works")
	if err != nil {
		t.Fatal(err)
	}
	if !proc.Alive(p.PID()) || !proc.Runs(p.PID(), p.cmd.Path) || proc.Runs(p.PID(), "/something/else") {
		t.Error("the running engine is not recognised")
	}
	begin := time.Now()
	p.Stop()
	p.Stop() // stopping twice is harmless
	if d := time.Since(begin); d > stopGrace {
		t.Errorf("a polite stop took %v", d)
	}
	if proc.Runs(p.PID(), p.cmd.Path) {
		t.Error("the engine is still running")
	}
}

func TestStartReportsWhyItFailed(t *testing.T) {
	_, err := start(t, context.Background(), "refuses")
	if err == nil || !strings.Contains(err.Error(), "cannot open the tunnel") {
		t.Fatalf("err = %v", err)
	}
}

func TestCrashIsNoticed(t *testing.T) {
	p, err := start(t, context.Background(), "crashes")
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the crash went unnoticed")
	}
	if msg := p.Err().Error(); !strings.Contains(msg, "something broke") || strings.Contains(msg, "private.example") {
		t.Errorf("message = %q", msg)
	}
}

func TestStopKillsAnEngineThatIgnoresIt(t *testing.T) {
	p, err := start(t, context.Background(), "ignores")
	if err != nil {
		t.Fatal(err)
	}
	defer func(d time.Duration) { stopGrace = d }(stopGrace)
	stopGrace = 200 * time.Millisecond
	p.Stop()
	if proc.Runs(p.PID(), p.cmd.Path) {
		t.Error("the engine is still running")
	}
}

func TestCancelDuringStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, err := start(t, ctx, "hangs"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

// A kill during a slow start must leave a record that "restore" can use.
func TestRecordComesBeforeStarted(t *testing.T) {
	t.Setenv("FAKE_ENGINE", "hangs")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	recorded := 0
	_, err = Start(ctx, self, nil, func(pid int) error { recorded = pid; cancel(); return nil }, nil)
	if !errors.Is(err, context.Canceled) || recorded == 0 {
		t.Errorf("err = %v, recorded process %d", err, recorded)
	}
	full := errors.New("disk full")
	pid := 0
	_, err = Start(context.Background(), self, nil, func(p int) error { pid = p; return full }, nil)
	if !errors.Is(err, full) || proc.Alive(pid) {
		t.Errorf("err = %v, engine alive: %v", err, proc.Alive(pid))
	}
}

func engineVersion(t *testing.T, bin string) string {
	t.Helper()
	out, err := exec.Command(bin, "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
