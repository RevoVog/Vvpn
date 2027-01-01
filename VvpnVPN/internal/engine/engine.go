package engine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/health"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/instance"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/settings"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/singbox"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/tunnel"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/warp"
)

// EventKind identifies what changed in an Engine Event.
type EventKind int

const (
	EventSnapshot EventKind = iota
)

// Event notifies UI subscribers that Engine state has updated.
type Event struct {
	Kind     EventKind
	Snapshot Snapshot
}

// TunnelView is a UI-friendly snapshot of a single tunnel's status.
type TunnelView struct {
	ID            string
	Name          string
	State         tunnel.State
	Reason        string
	Port          int
	LastProbe     health.Probe
	UploadBps     float64
	DownloadBps   float64
	UploadTotal   int64
	DownloadTotal int64
	Connections   int
	HasAccount    bool
}

// InstanceView is a UI-friendly snapshot of a configured Chrome instance.
type InstanceView struct {
	ID           string
	Name         string
	Tunnel       string // "direct" or a tunnel ID
	Browser      string
	LastLaunched time.Time
}

// Snapshot is an immutable point-in-time view of the entire Engine state.
type Snapshot struct {
	Tunnels   []TunnelView
	Instances []InstanceView
	Direct    health.Probe
}

// Manager is the UI-independent backend controller for Vvpn v1.0.
type Manager struct {
	cfgPath  string
	dataDir  string
	settings settings.Settings
	bus      *logbus.Bus

	mu         sync.Mutex
	acct       warp.Account
	hasAccount bool
	state      tunnel.State
	reason     string
	failures   int
	lastProbe    health.Probe
	direct       health.Probe
	lastLaunched map[string]time.Time
	proc         *singbox.Process
	clash      *singbox.ClashClient
	clashSec   string
	upTotal    int64
	downTotal  int64
	upBps      float64
	downBps    float64
	conns      int
	lastStatAt time.Time

	probeCancel   context.CancelFunc
	startupTimer  *time.Timer
	startupCancel context.CancelFunc

	events chan Event
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates an Engine Manager, loads settings and optional WARP account, and
// starts background direct probing.
func New(dataDir string, bus *logbus.Bus) (*Manager, error) {
	if dataDir == "" {
		dataDir = "data"
	}
	if bus == nil {
		bus = logbus.New(5000)
	}

	cfgPath := filepath.Join(dataDir, "settings.json")
	s, err := settings.Load(cfgPath)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		cfgPath:  cfgPath,
		dataDir:  dataDir,
		settings: s,
		bus:      bus,
		state:        tunnel.StateOff,
		lastLaunched: make(map[string]time.Time),
		events:       make(chan Event, 32),
		ctx:      ctx,
		cancel:   cancel,
	}

	bus.Info("vvpn", "settings loaded from %s (dns=%s, log_level=%s)", cfgPath, s.DNS, s.LogLevel)

	acctPath := filepath.Join(dataDir, "warp", "account.json")
	if acct, err := warp.Load(acctPath); err == nil {
		m.acct = acct
		m.hasAccount = true
		bus.SetRedact(acct.PrivateKey)
		bus.Info("warp", "loaded WARP account (%s)", acct.String())
	} else {
		bus.Warn("warp", "no WARP account loaded (%s); run: vvpn warp import <wgcf-profile.conf>", acctPath)
	}

	// Start periodic direct IP probe for comparison.
	m.wg.Add(1)
	go m.directProbeLoop()

	return m, nil
}

// Logs returns the shared LogBus.
func (m *Manager) Logs() *logbus.Bus {
	return m.bus
}

// Settings returns the current loaded Settings copy.
func (m *Manager) Settings() settings.Settings {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings
}

// Events returns a read-only channel of state snapshot updates.
func (m *Manager) Events() <-chan Event {
	return m.events
}

// Snapshot returns a copy of the current state.
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snapshotLocked()
}

func (m *Manager) snapshotLocked() Snapshot {
	t := m.settings.Tunnels[0]
	insts := make([]InstanceView, len(m.settings.Instances))
	for i, inst := range m.settings.Instances {
		insts[i] = InstanceView{
			ID:           inst.ID,
			Name:         inst.Name,
			Tunnel:       inst.Tunnel,
			Browser:      inst.Browser,
			LastLaunched: m.lastLaunched[inst.ID],
		}
	}
	return Snapshot{
		Tunnels: []TunnelView{
			{
				ID:            t.ID,
				Name:          t.Name,
				State:         m.state,
				Reason:        m.reason,
				Port:          t.Port,
				LastProbe:     m.lastProbe,
				UploadBps:     m.upBps,
				DownloadBps:   m.downBps,
				UploadTotal:   m.upTotal,
				DownloadTotal: m.downTotal,
				Connections:   m.conns,
				HasAccount:    m.hasAccount,
			},
		},
		Instances: insts,
		Direct:    m.direct,
	}
}

func (m *Manager) emit() {
	ev := Event{Kind: EventSnapshot, Snapshot: m.Snapshot()}
	select {
	case m.events <- ev:
	default:
		select {
		case <-m.events:
		default:
		}
		select {
		case m.events <- ev:
		default:
		}
	}
}

// EnableTunnel transitions the tunnel from OFF -> STARTING and launches sing-box.
func (m *Manager) EnableTunnel(id string) error {
	m.mu.Lock()
	if id != m.settings.Tunnels[0].ID {
		m.mu.Unlock()
		return fmt.Errorf("unknown tunnel %q", id)
	}
	if !m.hasAccount {
		m.mu.Unlock()
		return errors.New("no WARP account configured (run: vvpn warp import <wgcf-profile.conf>)")
	}
	m.applyEventLocked(tunnel.EventCmdEnable, "")
	m.mu.Unlock()
	m.emit()
	return nil
}

// DisableTunnel stops the tunnel and clears FAILED state back to OFF.
func (m *Manager) DisableTunnel(id string) error {
	m.mu.Lock()
	if id != m.settings.Tunnels[0].ID {
		m.mu.Unlock()
		return fmt.Errorf("unknown tunnel %q", id)
	}
	m.applyEventLocked(tunnel.EventCmdDisable, "")
	m.mu.Unlock()
	m.emit()
	return nil
}

// LaunchInstance starts the Chrome profile for the given instance ID.
// Tunnel-bound instances are refused unless the tunnel is currently ON.
func (m *Manager) LaunchInstance(id string) error {
	m.mu.Lock()
	var found *settings.Instance
	for i := range m.settings.Instances {
		if m.settings.Instances[i].ID == id {
			c := m.settings.Instances[i]
			found = &c
			break
		}
	}
	if found == nil {
		m.mu.Unlock()
		return fmt.Errorf("unknown instance %q", id)
	}

	isDirect := found.Tunnel == "direct"
	var port int
	if !isDirect {
		if m.state != tunnel.StateOn {
			st := m.state
			m.mu.Unlock()
			err := fmt.Errorf("cannot launch %q: tunnel is %s (must be ON)", found.Name, st)
			m.bus.Warn("chrome", "%s", err.Error())
			return err
		}
		port = m.settings.Tunnels[0].Port
	}
	chromeCfg := m.settings.ChromePath
	startURL := m.settings.Health.URL
	profileDir := filepath.Join(m.dataDir, "profiles", found.ID)
	m.mu.Unlock()

	chromePath, err := instance.FindChrome(chromeCfg)
	if err != nil {
		m.bus.Error("chrome", "%v", err)
		return err
	}
	if _, err := instance.Launch(chromePath, profileDir, port, isDirect, startURL, m.bus); err != nil {
		m.bus.Error("chrome", "failed to launch %q: %v", found.Name, err)
		return err
	}

	m.mu.Lock()
	m.lastLaunched[found.ID] = time.Now()
	m.mu.Unlock()
	m.emit()
	return nil
}

// AddInstance adds a new Chrome instance and persists settings.json.
func (m *Manager) AddInstance(name, tunnelID string) (settings.Instance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	baseID := instance.SlugifyID(name)
	id := baseID
	for n := 2; ; n++ {
		exists := false
		for _, inst := range m.settings.Instances {
			if inst.ID == id {
				exists = true
				break
			}
		}
		if !exists {
			break
		}
		id = fmt.Sprintf("%s-%d", baseID, n)
	}

	newInst := settings.Instance{
		ID:      id,
		Name:    name,
		Tunnel:  tunnelID,
		Browser: "chrome",
	}

	updated := m.settings
	updated.Instances = append(append([]settings.Instance{}, m.settings.Instances...), newInst)
	if err := settings.Save(m.cfgPath, updated); err != nil {
		return settings.Instance{}, err
	}
	m.settings = updated
	m.bus.Info("vvpn", "added instance %q (id=%s, tunnel=%s)", newInst.Name, newInst.ID, newInst.Tunnel)
	go m.emit()
	return newInst, nil
}

// RemoveInstance removes an instance by ID and persists settings.json.
// Its Chrome profile folder on disk is intentionally preserved.
func (m *Manager) RemoveInstance(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i, inst := range m.settings.Instances {
		if inst.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("unknown instance %q", id)
	}

	removed := m.settings.Instances[idx]
	updated := m.settings
	list := append([]settings.Instance{}, m.settings.Instances[:idx]...)
	list = append(list, m.settings.Instances[idx+1:]...)
	updated.Instances = list

	if err := settings.Save(m.cfgPath, updated); err != nil {
		return err
	}
	m.settings = updated
	delete(m.lastLaunched, id)
	m.bus.Info("vvpn", "removed instance %q (id=%s)", removed.Name, removed.ID)
	go m.emit()
	return nil
}

func (m *Manager) applyEventLocked(ev tunnel.Event, detail string) {
	prev := m.state
	next, actions, reason := tunnel.Next(m.state, ev, tunnel.Counters{
		ConsecutiveFailures: m.failures,
		MaxFailures:         m.settings.Health.MaxFailures,
	}, detail)

	m.state = next
	if reason != "" {
		m.reason = reason
	}

	if next != prev {
		if m.reason != "" && next == tunnel.StateFailed {
			m.bus.Error("vvpn", "tunnel %s: %s -> %s (%s)", m.settings.Tunnels[0].ID, prev, next, m.reason)
		} else {
			m.bus.Info("vvpn", "tunnel %s: %s -> %s", m.settings.Tunnels[0].ID, prev, next)
		}
	}

	for _, a := range actions {
		switch a {
		case tunnel.ActionClearReason:
			m.reason = ""
		case tunnel.ActionResetFailures:
			m.failures = 0
		case tunnel.ActionIncFailures:
			m.failures++
		case tunnel.ActionLogIgnoredEnable:
			m.bus.Warn("vvpn", "tunnel is FAILED; turn it OFF manually before enabling again")
		case tunnel.ActionCancelStartupTimer:
			m.cancelStartupTimerLocked()
		case tunnel.ActionStopProbing:
			m.stopProbingLocked()
		case tunnel.ActionStopSingbox:
			m.stopSingboxLocked()
		case tunnel.ActionStartSingbox:
			go m.startSingboxAsync()
		case tunnel.ActionStartProbing:
			m.startProbingLocked()
		}
	}
}

func (m *Manager) startSingboxAsync() {
	m.mu.Lock()
	t := m.settings.Tunnels[0]
	acct := m.acct
	s := m.settings
	m.mu.Unlock()

	secret, err := singbox.RandomSecret()
	if err != nil {
		m.handleEvent(tunnel.EventConfigError, err.Error())
		return
	}
	m.bus.SetRedact(acct.PrivateKey, secret)

	epIP, fallback := singbox.ResolveEndpointIP(m.ctx, acct.EndpointHost)
	if fallback {
		m.bus.Warn("warp", "DNS lookup for %s failed; using fallback IP %s", acct.EndpointHost, epIP)
	} else {
		m.bus.Info("warp", "resolved endpoint %s -> %s", acct.EndpointHost, epIP)
	}

	cfgData, err := singbox.BuildConfig(singbox.BuildInput{
		Tunnel:      t,
		Account:     acct,
		EndpointIP:  epIP,
		DNS:         s.DNS,
		LogLevel:    s.LogLevel,
		ClashPort:   s.ClashAPIPort,
		ClashSecret: secret,
	})
	if err != nil {
		m.handleEvent(tunnel.EventConfigError, err.Error())
		return
	}

	cfgPath := filepath.Join(m.dataDir, "runtime", "sing-box.json")
	if err := singbox.WriteConfig(cfgPath, cfgData); err != nil {
		m.handleEvent(tunnel.EventConfigError, err.Error())
		return
	}
	m.bus.Info("vvpn", "config generated -> %s", cfgPath)

	if err := singbox.Check(m.ctx, s.SingboxPath, cfgPath); err != nil {
		m.handleEvent(tunnel.EventConfigError, err.Error())
		return
	}
	m.bus.Info("vvpn", "sing-box check OK")

	proc, err := singbox.Start(m.ctx, s.SingboxPath, cfgPath, m.bus, false)
	if err != nil {
		m.handleEvent(tunnel.EventSingboxExited, err.Error())
		return
	}

	m.mu.Lock()
	if m.state != tunnel.StateStarting {
		// User disabled while we were generating/checking config.
		m.mu.Unlock()
		_ = proc.Stop(3 * time.Second)
		return
	}
	m.proc = proc
	m.clashSec = secret
	m.clash = singbox.NewClashClient(s.ClashAPIPort, secret)
	m.upTotal, m.downTotal, m.upBps, m.downBps, m.conns = 0, 0, 0, 0, 0
	m.lastStatAt = time.Time{}

	// Start startup timeout timer.
	timeout := time.Duration(s.Health.StartupTimeoutSeconds) * time.Second
	sCtx, sCancel := context.WithCancel(m.ctx)
	m.startupCancel = sCancel
	m.startupTimer = time.AfterFunc(timeout, func() {
		select {
		case <-sCtx.Done():
			return
		default:
			m.handleEvent(tunnel.EventStartupTimeout, fmt.Sprintf("no healthy probe within %s", timeout))
		}
	})
	m.mu.Unlock()

	// Watch for unexpected child exit.
	go func() {
		err := <-proc.Done()
		m.mu.Lock()
		isCurrent := m.proc == proc
		m.mu.Unlock()
		if !isCurrent {
			return
		}
		if err != nil {
			m.handleEvent(tunnel.EventSingboxExited, fmt.Sprintf("sing-box exited: %v", err))
		} else if m.Snapshot().Tunnels[0].State == tunnel.StateOn || m.Snapshot().Tunnels[0].State == tunnel.StateStarting {
			m.handleEvent(tunnel.EventSingboxExited, "sing-box exited unexpectedly")
		}
	}()

	addr := fmt.Sprintf("127.0.0.1:%d", t.Port)
	if err := singbox.WaitReady(m.ctx, addr, 10*time.Second); err != nil {
		m.handleEvent(tunnel.EventSingboxExited, err.Error())
		return
	}
	m.bus.Info("vvpn", "proxy port %s is ready", addr)
	m.handleEvent(tunnel.EventSingboxReady, "")
}

func (m *Manager) handleEvent(ev tunnel.Event, detail string) {
	m.mu.Lock()
	m.applyEventLocked(ev, detail)
	m.mu.Unlock()
	m.emit()
}

func (m *Manager) cancelStartupTimerLocked() {
	if m.startupTimer != nil {
		m.startupTimer.Stop()
		m.startupTimer = nil
	}
	if m.startupCancel != nil {
		m.startupCancel()
		m.startupCancel = nil
	}
}

func (m *Manager) stopSingboxLocked() {
	p := m.proc
	m.proc = nil
	m.clash = nil
	m.upBps, m.downBps, m.conns = 0, 0, 0
	if p != nil {
		go func() { _ = p.Stop(3 * time.Second) }()
	}
}

func (m *Manager) startProbingLocked() {
	m.stopProbingLocked()
	pCtx, pCancel := context.WithCancel(m.ctx)
	m.probeCancel = pCancel

	socksAddr := fmt.Sprintf("127.0.0.1:%d", m.settings.Tunnels[0].Port)
	hc := m.settings.Health

	m.wg.Add(2)
	go m.tunnelProbeLoop(pCtx, socksAddr, hc)
	go m.clashStatsLoop(pCtx)
}

func (m *Manager) stopProbingLocked() {
	if m.probeCancel != nil {
		m.probeCancel()
		m.probeCancel = nil
	}
}

func (m *Manager) tunnelProbeLoop(ctx context.Context, socksAddr string, hc settings.HealthConfig) {
	defer m.wg.Done()
	interval := time.Duration(hc.IntervalSeconds) * time.Second
	timeout := time.Duration(hc.TimeoutSeconds) * time.Second

	runOnce := func() {
		p := health.ProbeTunnel(ctx, socksAddr, hc.URL, timeout)
		if ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		m.lastProbe = p
		failCount := m.failures + 1
		m.mu.Unlock()

		if p.OK {
			m.bus.Info("health", "OK ip=%s loc=%s colo=%s warp=%s %dms",
				p.IP, p.Loc, p.Colo, p.Warp, p.Latency.Milliseconds())
			m.handleEvent(tunnel.EventProbeOK, "")
		} else {
			m.bus.Warn("health", "FAIL (%d/%d) %s", failCount, hc.MaxFailures, p.Err)
			m.handleEvent(tunnel.EventProbeFail, fmt.Sprintf("%d consecutive probe failures: %s", hc.MaxFailures, p.Err))
		}
	}

	// Probe immediately on startup, then every interval.
	runOnce()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

func (m *Manager) clashStatsLoop(ctx context.Context) {
	defer m.wg.Done()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.mu.Lock()
			client := m.clash
			st := m.state
			m.mu.Unlock()
			if client == nil || st != tunnel.StateOn {
				continue
			}
			stats, err := client.Connections(ctx)
			if err != nil {
				continue // warnings only; never fail tunnel on stats error
			}
			now := time.Now()
			m.mu.Lock()
			if !m.lastStatAt.IsZero() {
				dt := now.Sub(m.lastStatAt).Seconds()
				if dt > 0 {
					if stats.UploadTotal >= m.upTotal {
						m.upBps = float64(stats.UploadTotal-m.upTotal) / dt
					}
					if stats.DownloadTotal >= m.downTotal {
						m.downBps = float64(stats.DownloadTotal-m.downTotal) / dt
					}
				}
			}
			m.upTotal = stats.UploadTotal
			m.downTotal = stats.DownloadTotal
			m.conns = stats.Connections
			m.lastStatAt = now
			m.mu.Unlock()
			m.emit()
		}
	}
}

func (m *Manager) directProbeLoop() {
	defer m.wg.Done()
	hc := m.settings.Health
	timeout := time.Duration(hc.TimeoutSeconds) * time.Second

	runOnce := func() {
		p := health.ProbeDirect(m.ctx, hc.URL, timeout)
		if m.ctx.Err() != nil {
			return
		}
		m.mu.Lock()
		m.direct = p
		m.mu.Unlock()
		m.emit()
	}

	runOnce()
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

// Shutdown stops sing-box and all background goroutines cleanly.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.bus.Info("vvpn", "shutting down")
	m.mu.Lock()
	m.cancelStartupTimerLocked()
	m.stopProbingLocked()
	p := m.proc
	m.proc = nil
	m.state = tunnel.StateOff
	m.mu.Unlock()

	m.cancel()

	var stopErr error
	if p != nil {
		stopErr = p.Stop(3 * time.Second)
	}

	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return stopErr
}
