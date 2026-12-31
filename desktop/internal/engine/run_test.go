package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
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
	progress("running")
	cfg, _ := io.ReadAll(os.Stdin)
	progress("config:" + string(cfg))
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
		<-sig
	default:
		fmt.Println("INFO sing-box started (0.00s)")
		<-sig
	}
	os.Exit(0)
}

// progress lets a test see how far the fake engine has come.
func progress(what string) {
	if path := os.Getenv("FAKE_ENGINE_PROGRESS"); path != "" {
		if err := os.WriteFile(path, []byte(what), 0o600); err != nil {
			panic(err)
		}
	}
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

// A kill during a slow start must leave a record that "restore" can use. So the
// engine may not get its config, and with it the power to change anything, before
// the record is written.
func TestRecordComesBeforeConfig(t *testing.T) {
	const config = "secret-config"
	file := filepath.Join(t.TempDir(), "progress")
	t.Setenv("FAKE_ENGINE", "hangs")
	t.Setenv("FAKE_ENGINE_PROGRESS", file)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	reached := func(what string) {
		t.Helper()
		for range 500 {
			if b, _ := os.ReadFile(file); string(b) == what {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("the engine never came to %q", what)
	}
	pid := 0
	record := func(p int) error {
		pid = p
		reached("running")
		time.Sleep(200 * time.Millisecond) // it would read the config now if it had it
		if b, _ := os.ReadFile(file); string(b) != "running" {
			t.Errorf("the engine has its config before the record is written")
		}
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		reached("config:" + config) // now it is starting, slowly
		cancel()
	}()
	_, err = Start(ctx, self, []byte(config), record, nil)
	if !errors.Is(err, context.Canceled) || pid == 0 || proc.Alive(pid) {
		t.Errorf("err = %v, process %d alive: %v", err, pid, proc.Alive(pid))
	}

	full := errors.New("disk full")
	_, err = Start(context.Background(), self, []byte(config), func(p int) error { return errors.Join(record(p), full) }, nil)
	if !errors.Is(err, full) || proc.Alive(pid) {
		t.Errorf("err = %v, engine alive: %v", err, proc.Alive(pid))
	}
	if b, _ := os.ReadFile(file); string(b) != "running" {
		t.Error("the engine got its config although there is no record of it")
	}
}
