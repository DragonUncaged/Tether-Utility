//go:build wails

// app.go is the Wails adapter: one exported method per window.go.main.App
// binding the frontend calls (see research/extracted_app.js for the vendor's
// call sites), plus the six events the frontend listens to.
//
//	events: promos, update, updateCheck, phones, state, output
//
// Every method must return fast: anything that blocks belongs in a goroutine
// that emits an event when it finishes. The UI polls Status() once a second.
package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"example.com/tlu-desktop/internal/discovery"
	"example.com/tlu-desktop/internal/engine"
	"example.com/tlu-desktop/internal/netguard"
	"example.com/tlu-desktop/internal/settings"
	"example.com/tlu-desktop/internal/wrapper"
)

// TunnelServiceStatus is what TunnelServiceStatus() returns.
// TODO(agent): fill from the helper handshake (installed/running/version).
type TunnelServiceStatus struct {
	Supported bool   `json:"supported"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Detail    string `json:"detail,omitempty"`
}

// App is the Wails application object.
type App struct {
	ctx context.Context

	mu      sync.Mutex
	session *wrapper.Session
	cfg     settings.Settings
	store   *settings.Store

	scanCancel context.CancelFunc
	engineRun  func() error // TODO(agent): real sing-box supervisor
}

// NewApp wires the pieces. Paths come from the platform defaults.
func NewApp() (*App, error) {
	p, err := settings.DefaultPath()
	if err != nil {
		return nil, err
	}
	store := &settings.Store{Path: p}
	cfg, err := store.Load()
	if err != nil {
		return nil, err
	}
	return &App{session: wrapper.NewSession(), cfg: cfg, store: store}, nil
}

// startup is called by Wails when the window is ready.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Push the initial state; the frontend also polls Status() every second.
	a.emitState()
}

// ---------------------------------------------------------------- bindings

// Init is called by the frontend once at boot. It returns the static info the
// page needs (platform, capabilities, version, saved servers).
func (a *App) Init() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{
		"platform":       platformName(),
		"canSystemProxy": true, // TODO(agent): sysproxy.Detect(...) != KindNone
		"version":        "0.0.0-template",
		"servers":        a.cfg.Servers,
		"language":       a.cfg.Language,
		"mode":           a.cfg.Mode,
		"session":        a.session,
		"keepRunning":    a.cfg.KeepRunning,
		"analytics":      a.cfg.Analytics,
	}
}

// Status is polled by the page once per second while the tunnel is open.
func (a *App) Status() wrapper.Session {
	a.mu.Lock()
	defer a.mu.Unlock()
	return *a.session
}

// OpenTunnel opens a session to host:port in mode (tunnel|system|local).
// Errors are returned as wrapper.ErrorCode strings (see errors.json).
func (a *App) OpenTunnel(host string, port int, mode string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.session.Busy() || a.session.IsOpen() {
		return wrapper.ErrBadTransition
	}
	if err := a.session.BeginOpen(host, port, wrapper.Mode(mode)); err != nil {
		return err
	}
	a.emitState()

	localPort := 0
	if mode != string(engine.ModeTunnel) {
		localPort = 2080 // TODO(agent): pick a free port (or the saved one)
	}
	cfg, err := engine.Build(engine.Options{
		Host:      host,
		Port:      port,
		Mode:      engine.Mode(mode),
		Platform:  platformName(),
		LocalPort: localPort,
	})
	if err != nil {
		a.session.Fail(wrapper.ErrBadAddress)
		a.emitState()
		return err
	}
	_ = cfg

	// TODO(agent): hand cfg to the helper (privileged modes) or run sing-box
	// directly (local mode), wait for the "started" signal, then:
	//
	//   a.session.Opened(time.Now())
	//   a.cfg.Remember(host, port, time.Now())
	//   a.emitState()
	//
	// On failure: a.session.Fail(wrapper.Err<something>); a.emitState().

	a.session.Fail(wrapper.ErrEngineFailed) // placeholder until the supervisor exists
	a.emitState()
	return errors.New("OpenTunnel: engine supervisor not implemented (TODO(agent))")
}

// CloseTunnel closes the current session and restores the network.
func (a *App) CloseTunnel() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.session.IsOpen() && !a.session.Busy() {
		return wrapper.ErrBadTransition
	}
	_ = a.session.BeginClose()
	a.emitState()

	// TODO(agent): stop sing-box, wait for exit, restore netguard + sysproxy,
	// verify, then a.session.Closed(); a.emitState().
	a.session.Closed()
	a.emitState()
	return nil
}

// ScanNetwork starts a background discovery sweep. Progress and the result are
// pushed as the "phones" event: {host, port, latency} on success, or null /
// {error:"not_found"} on failure.
func (a *App) ScanNetwork() error {
	a.mu.Lock()
	if a.scanCancel != nil {
		a.mu.Unlock()
		return errors.New("scan already running")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.scanCancel = cancel
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			a.scanCancel = nil
			a.mu.Unlock()
		}()
		targets := discovery.LocalCandidates()
		port := 1080 // TODO(agent): probe the last used port, then 1080
		found, ok := discovery.Scan(ctx, targets, port, 400*time.Millisecond, 64)
		if ctx.Err() != nil {
			return // cancelled: the frontend asked for it
		}
		if !ok {
			runtime.EventsEmit(a.ctx, "phones", map[string]any{"error": string(wrapper.ErrNotFound)})
			return
		}
		runtime.EventsEmit(a.ctx, "phones", found)
	}()
	return nil
}

// CancelScan stops a running ScanNetwork.
func (a *App) CancelScan() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.scanCancel != nil {
		a.scanCancel()
		a.scanCancel = nil
	}
}

// SaveSettings stores the mode and UI language.
func (a *App) SaveSettings(mode, lang string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Mode, a.cfg.Language = mode, lang
	return a.store.Save(a.cfg)
}

// SetUILanguage stores the UI language only.
func (a *App) SetUILanguage(lang string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Language = lang
	return a.store.Save(a.cfg)
}

// SetKeepRunning: keep the app in the tray when the window is closed.
func (a *App) SetKeepRunning(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.KeepRunning = on
	return a.store.Save(a.cfg)
}

// SetAnalytics toggles the opt-in analytics flag.
func (a *App) SetAnalytics(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Analytics = on
	return a.store.Save(a.cfg)
}

// RemoveServer forgets a saved server (host, port).
func (a *App) RemoveServer(host string, port int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Forget(host, port)
	return a.store.Save(a.cfg)
}

// RestoreNetwork puts back leftover DNS/IPv6 settings from a crash. prompt
// asks for elevation first (the helper shows the OS auth dialog).
func (a *App) RestoreNetwork(prompt bool) error {
	// TODO(agent): contact the helper (privileged) and run netguard.Restore.
	// If the helper is unavailable, the CLI's `restore-network` path is the
	// fallback (pkexec). Report restore_failed to the UI on error.
	_ = prompt
	_ = netguard.State{}
	return nil
}

// OpenUpdate opens the download page for the latest release (localised).
func (a *App) OpenUpdate(lang string) {
	// TODO(agent): runtime.BrowserOpenURL(a.ctx, update page URL for lang)
}

// OpenURL opens an external link after validating it is https.
func (a *App) OpenURL(url string) {
	if len(url) < 8 || url[:8] != "https://" {
		return
	}
	runtime.BrowserOpenURL(a.ctx, url)
}

// OpenPromo records a promo click and opens its URL.
func (a *App) OpenPromo(id, lang string) {
	// TODO(agent): POST the click event, then runtime.BrowserOpenURL.
	_, _ = id, lang
}

// TunnelServiceStatus reports whether the privileged tunnel helper is
// installed and running (polled every 3 s only while the service card shows).
func (a *App) TunnelServiceStatus() TunnelServiceStatus {
	return TunnelServiceStatus{Supported: platformName() == "linux", Detail: "TODO(agent)"}
}

// InstallTunnelService installs the helper (systemd unit on Linux, LaunchDaemon
// on macOS, Scheduled Task on Windows). prompt asks for the OS auth dialog.
func (a *App) InstallTunnelService(prompt bool) error {
	_ = prompt
	return errors.New("InstallTunnelService: TODO(agent)")
}

// OpenTunnelServiceSettings opens the OS page where the user can see/remove
// the installed helper.
func (a *App) OpenTunnelServiceSettings() {
	// TODO(agent): GNOME Settings -> Applications, macOS Login Items,
	// Windows Task Scheduler.
}

// ------------------------------------------------------------------ helpers

func (a *App) emitState() {
	if a.ctx == nil {
		return
	}
	a.mu.Lock()
	st := *a.session
	a.mu.Unlock()
	runtime.EventsEmit(a.ctx, "state", st)
}
