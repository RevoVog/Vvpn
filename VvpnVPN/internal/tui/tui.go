package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/engine"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/tunnel"
)

const (
	maxLocalLogLines = 2000
	appVersion       = "1.0.0"
	singboxVersion   = "1.14.10"
)

// Pane identifies which UI section currently holds keyboard focus.
type Pane int

const (
	PaneTunnel Pane = iota
	PaneInstances
	PaneLog
)

type engineEventMsg engine.Event
type logEntryMsg logbus.Entry
type tickMsg time.Time
type cmdResultMsg struct {
	what string
	err  error
}

type newInstanceForm struct {
	name     textinput.Model
	tunnelID string // "direct" or "warp"
}

type confirmKind int

const (
	confirmQuit confirmKind = iota
	confirmDelete
)

type confirmDialog struct {
	kind   confirmKind
	prompt string
	id     string
}

// Model is the root Bubble Tea model for Vvpn v1.0.
type Model struct {
	eng     *engine.Manager
	dataDir string
	snap    engine.Snapshot
	focus   Pane
	cursor  int

	logView    viewport.Model
	logLines   []logbus.Entry
	logCh      <-chan logbus.Entry
	logCancel  func()
	paused     bool
	autoFollow bool
	newWhilePz int
	levelIdx   int // 0=all(debug+), 1=info+, 2=warn+, 3=error
	sourceIdx  int // index into sourceFilters
	search     string
	searching  bool
	searchIn   textinput.Model

	form     *newInstanceForm
	confirm  *confirmDialog
	showHelp bool
	status   string
	width    int
	height   int
}

var (
	levelLabels   = []string{"all", "info+", "warn+", "error"}
	levelMin      = []logbus.Level{logbus.LevelDebug, logbus.LevelInfo, logbus.LevelWarn, logbus.LevelError}
	sourceFilters = []string{"all", "vvpn", "singbox", "health", "chrome", "warp"}
)

// New builds the TUI model attached to an existing Engine Manager.
func New(eng *engine.Manager, dataDir string) *Model {
	ch, cancel := eng.Logs().Subscribe(256)
	hist := eng.Logs().Snapshot()
	if len(hist) > maxLocalLogLines {
		hist = hist[len(hist)-maxLocalLogLines:]
	}

	si := textinput.New()
	si.Placeholder = "search logs..."
	si.CharLimit = 80

	vp := viewport.New(80, 12)

	m := &Model{
		eng:        eng,
		dataDir:    dataDir,
		snap:       eng.Snapshot(),
		focus:      PaneInstances,
		logView:    vp,
		logLines:   hist,
		logCh:      ch,
		logCancel:  cancel,
		autoFollow: true,
		levelIdx:   1, // info+ by default
		searchIn:   si,
		width:      100,
		height:     30,
	}
	m.refreshLogViewport()
	return m
}

// Run launches the Bubble Tea TUI in the alternate screen buffer.
func Run(eng *engine.Manager, dataDir string) error {
	m := New(eng, dataDir)
	defer func() {
		if m.logCancel != nil {
			m.logCancel()
		}
	}()
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		waitEngineEvent(m.eng.Events()),
		waitLogEntry(m.logCh),
		tickCmd(),
	)
}

func waitEngineEvent(ch <-chan engine.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return nil
		}
		return engineEventMsg(ev)
	}
}

func waitLogEntry(ch <-chan logbus.Entry) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-ch
		if !ok {
			return nil
		}
		return logEntryMsg(e)
	}
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeViewport()
		m.refreshLogViewport()
		return m, nil

	case engineEventMsg:
		m.snap = msg.Snapshot
		if m.cursor >= len(m.snap.Instances) && len(m.snap.Instances) > 0 {
			m.cursor = len(m.snap.Instances) - 1
		}
		return m, waitEngineEvent(m.eng.Events())

	case logEntryMsg:
		e := logbus.Entry(msg)
		m.logLines = append(m.logLines, e)
		if len(m.logLines) > maxLocalLogLines {
			m.logLines = m.logLines[len(m.logLines)-maxLocalLogLines:]
		}
		if m.paused {
			m.newWhilePz++
		} else {
			m.refreshLogViewport()
		}
		return m, waitLogEntry(m.logCh)

	case tickMsg:
		return m, tickCmd()

	case cmdResultMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("%s error: %v", msg.what, msg.err)
		} else if msg.what != "" {
			m.status = msg.what
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Modal: confirm dialog
	if m.confirm != nil {
		switch key {
		case "y", "Y":
			c := m.confirm
			m.confirm = nil
			if c.kind == confirmQuit {
				return m, m.shutdownAndQuit()
			}
			if c.kind == confirmDelete {
				id := c.id
				return m, func() tea.Msg {
					err := m.eng.RemoveInstance(id)
					return cmdResultMsg{what: "deleted instance " + id, err: err}
				}
			}
		case "n", "N", "esc":
			m.confirm = nil
			m.status = "cancelled"
		}
		return m, nil
	}

	// Modal: new instance form
	if m.form != nil {
		switch key {
		case "esc":
			m.form = nil
			m.status = "cancelled"
			return m, nil
		case "tab":
			if m.form.tunnelID == "warp" {
				m.form.tunnelID = "direct"
			} else {
				m.form.tunnelID = "warp"
			}
			return m, nil
		case "enter":
			name := strings.TrimSpace(m.form.name.Value())
			if name == "" {
				m.status = "instance name cannot be empty"
				return m, nil
			}
			tunID := m.form.tunnelID
			m.form = nil
			return m, func() tea.Msg {
				inst, err := m.eng.AddInstance(name, tunID)
				if err != nil {
					return cmdResultMsg{what: "add instance", err: err}
				}
				return cmdResultMsg{what: fmt.Sprintf("added %q (%s)", inst.Name, inst.Tunnel)}
			}
		default:
			var cmd tea.Cmd
			m.form.name, cmd = m.form.name.Update(msg)
			return m, cmd
		}
	}

	// Modal: log search input
	if m.searching {
		switch key {
		case "esc":
			m.searching = false
			m.search = ""
			m.searchIn.SetValue("")
			m.refreshLogViewport()
			return m, nil
		case "enter":
			m.searching = false
			m.search = strings.TrimSpace(m.searchIn.Value())
			m.refreshLogViewport()
			return m, nil
		default:
			var cmd tea.Cmd
			m.searchIn, cmd = m.searchIn.Update(msg)
			m.search = strings.TrimSpace(m.searchIn.Value())
			m.refreshLogViewport()
			return m, cmd
		}
	}

	// Help overlay toggle
	if m.showHelp && (key == "?" || key == "esc" || key == "q") {
		m.showHelp = false
		return m, nil
	}

	// Global keys
	switch key {
	case "q", "ctrl+c":
		if len(m.snap.Tunnels) > 0 && (m.snap.Tunnels[0].State == tunnel.StateOn || m.snap.Tunnels[0].State == tunnel.StateStarting) {
			m.confirm = &confirmDialog{
				kind:   confirmQuit,
				prompt: "Stop tunnel and quit? (y/n)",
			}
			return m, nil
		}
		return m, m.shutdownAndQuit()

	case "?":
		m.showHelp = !m.showHelp
		return m, nil

	case "tab":
		m.focus = (m.focus + 1) % 3
		return m, nil

	case "shift+tab":
		m.focus = (m.focus + 2) % 3
		return m, nil

	case "t":
		if len(m.snap.Tunnels) == 0 {
			return m, nil
		}
		tun := m.snap.Tunnels[0]
		if !tun.HasAccount && tun.State == tunnel.StateOff {
			m.status = "No WARP account. Run: vvpn warp import <wgcf-profile.conf>"
			return m, nil
		}
		if tun.State == tunnel.StateOff {
			return m, func() tea.Msg {
				return cmdResultMsg{what: "enabling tunnel...", err: m.eng.EnableTunnel(tun.ID)}
			}
		}
		return m, func() tea.Msg {
			return cmdResultMsg{what: "disabling tunnel...", err: m.eng.DisableTunnel(tun.ID)}
		}
	}

	// Pane-specific keys
	switch m.focus {
	case PaneInstances:
		switch key {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.snap.Instances)-1 {
				m.cursor++
			}
		case "enter":
			if m.cursor >= 0 && m.cursor < len(m.snap.Instances) {
				inst := m.snap.Instances[m.cursor]
				return m, func() tea.Msg {
					err := m.eng.LaunchInstance(inst.ID)
					if err != nil {
						return cmdResultMsg{what: "launch", err: err}
					}
					return cmdResultMsg{what: fmt.Sprintf("launched %s", inst.Name)}
				}
			}
		case "n":
			ti := textinput.New()
			ti.Placeholder = "e.g. Research"
			ti.Focus()
			ti.CharLimit = 40
			m.form = &newInstanceForm{name: ti, tunnelID: "warp"}
		case "d":
			if m.cursor >= 0 && m.cursor < len(m.snap.Instances) {
				inst := m.snap.Instances[m.cursor]
				m.confirm = &confirmDialog{
					kind:   confirmDelete,
					id:     inst.ID,
					prompt: fmt.Sprintf("Delete instance %q? (profile kept on disk) (y/n)", inst.Name),
				}
			}
		}

	case PaneLog:
		switch key {
		case "p":
			m.paused = !m.paused
			if !m.paused {
				m.newWhilePz = 0
				m.autoFollow = true
				m.refreshLogViewport()
			}
		case "l":
			m.levelIdx = (m.levelIdx + 1) % len(levelLabels)
			m.refreshLogViewport()
		case "f":
			m.sourceIdx = (m.sourceIdx + 1) % len(sourceFilters)
			m.refreshLogViewport()
		case "/":
			m.searching = true
			m.searchIn.SetValue(m.search)
			m.searchIn.Focus()
		case "c":
			m.logLines = nil
			m.newWhilePz = 0
			m.refreshLogViewport()
			m.status = "log view cleared (file log untouched)"
		case "s":
			path, err := m.exportFilteredLogs()
			if err != nil {
				m.status = fmt.Sprintf("export error: %v", err)
			} else {
				m.status = fmt.Sprintf("saved log export -> %s", path)
			}
		case "home":
			m.autoFollow = false
			m.logView.GotoTop()
		case "end":
			m.autoFollow = true
			m.paused = false
			m.newWhilePz = 0
			m.logView.GotoBottom()
		case "up", "k", "pgup":
			m.autoFollow = false
			var cmd tea.Cmd
			m.logView, cmd = m.logView.Update(msg)
			return m, cmd
		default:
			var cmd tea.Cmd
			m.logView, cmd = m.logView.Update(msg)
			if m.logView.AtBottom() {
				m.autoFollow = true
			}
			return m, cmd
		}
	}

	return m, nil
}

func (m *Model) shutdownAndQuit() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		_ = m.eng.Shutdown(ctx)
		return tea.Quit()
	}
}

func (m *Model) resizeViewport() {
	// Outer borders/padding: ~14 rows reserved for header, tunnel pane, instances pane, help bar.
	h := m.height - 18
	if h < 4 {
		h = 4
	}
	w := m.width - 4
	if w < 20 {
		w = 20
	}
	m.logView.Width = w
	m.logView.Height = h
}

func (m *Model) filteredLogs() []logbus.Entry {
	minLvl := levelMin[m.levelIdx]
	src := sourceFilters[m.sourceIdx]
	q := strings.ToLower(m.search)

	out := make([]logbus.Entry, 0, len(m.logLines))
	for _, e := range m.logLines {
		if e.Level < minLvl {
			continue
		}
		if src != "all" && e.Source != src {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Message), q) && !strings.Contains(strings.ToLower(e.Source), q) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (m *Model) refreshLogViewport() {
	entries := m.filteredLogs()
	lines := make([]string, len(entries))
	for i, e := range entries {
		ts := styleMuted.Render(e.Time.Format("15:04:05"))
		src := fmt.Sprintf("%-7s", e.Source)
		msg := e.Message
		switch e.Level {
		case logbus.LevelError:
			msg = styleError.Render(msg)
		case logbus.LevelWarn:
			msg = styleWarn.Render(msg)
		case logbus.LevelDebug:
			msg = styleMuted.Render(msg)
		default:
			msg = styleInfo.Render(msg)
		}
		lines[i] = fmt.Sprintf("%s %s %s", ts, src, msg)
	}
	m.logView.SetContent(strings.Join(lines, "\n"))
	if m.autoFollow {
		m.logView.GotoBottom()
	}
}

func (m *Model) exportFilteredLogs() (string, error) {
	dir := filepath.Join(m.dataDir, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("export-%s.log", time.Now().Format("20060102-150405")))
	var sb strings.Builder
	for _, e := range m.filteredLogs() {
		sb.WriteString(e.FormatLine())
		sb.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (m *Model) View() string {
	w := m.width - 2
	if w < 76 {
		w = 76
	}

	header := styleTitle.Render(fmt.Sprintf("Vvpn v%s", appVersion)) +
		styleMuted.Render(fmt.Sprintf("  |  sing-box %s", singboxVersion))

	tunnelBox := m.renderTunnelPane(w)
	instBox := m.renderInstancesPane(w)
	logBox := m.renderLogPane(w)

	helpText := "t tunnel on/off · ↑↓ select · Enter launch · n new · d delete · Tab pane\n" +
		"l level · f source · p pause · / search · c clear · s save · ? help · q quit"
	footer := styleHelpBar.Render(helpText)

	parts := []string{header, tunnelBox, instBox, logBox}
	if m.confirm != nil {
		parts = append(parts, styleWarn.Render("CONFIRM: "+m.confirm.prompt))
	} else if m.form != nil {
		parts = append(parts, styleSelected.Render(
			fmt.Sprintf("NEW INSTANCE  Name: %s   Tunnel (Tab): [%s]   (Enter save, Esc cancel)", m.form.name.View(), m.form.tunnelID),
		))
	} else if m.searching {
		parts = append(parts, styleSelected.Render("SEARCH: "+m.searchIn.View()+"  (Enter apply, Esc clear)"))
	} else if m.status != "" {
		parts = append(parts, styleMuted.Render(m.status))
	}
	if m.showHelp {
		parts = append(parts, styleMuted.Render("Focus: Tab / Shift+Tab  |  Log scroll: ↑/↓ PgUp/PgDn Home/End  |  Quit stops sing-box"))
	}
	parts = append(parts, footer)

	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m *Model) renderTunnelPane(w int) string {
	box := stylePane.Width(w)
	if m.focus == PaneTunnel {
		box = stylePaneFocused.Width(w)
	}

	if len(m.snap.Tunnels) == 0 {
		return box.Render("TUNNEL\n  (none configured)")
	}
	t := m.snap.Tunnels[0]
	var badge string
	switch t.State {
	case tunnel.StateOn:
		badge = styleBadgeOn.Render("● ON")
	case tunnel.StateStarting:
		badge = styleBadgeStarting.Render("◐ STARTING")
	case tunnel.StateFailed:
		badge = styleBadgeFailed.Render("✖ FAILED")
	default:
		badge = styleBadgeOff.Render("○ OFF")
	}

	var lines []string
	lines = append(lines, styleTitle.Render("TUNNEL"))
	if !t.HasAccount {
		lines = append(lines, fmt.Sprintf("  %s  %s  %s", t.Name, badge, styleWarn.Render("No WARP account. Run: vvpn warp import <wgcf-profile.conf>")))
	} else if t.State == tunnel.StateFailed {
		lines = append(lines, fmt.Sprintf("  %s  %s  %s", t.Name, badge, styleError.Render("Reason: "+t.Reason)))
		lines = append(lines, styleMuted.Render("  Tunnel is STOPPED. Press t to turn it OFF, then t again to re-enable."))
	} else if t.State == tunnel.StateOn {
		p := t.LastProbe
		exitInfo := fmt.Sprintf("Exit: %s (%s · %s)   Latency %d ms", p.IP, p.Loc, p.Colo, p.Latency.Milliseconds())
		lines = append(lines, fmt.Sprintf("  %s  %s  %s", t.Name, badge, exitInfo))
		lines = append(lines, fmt.Sprintf("  Port 127.0.0.1:%d   ↑ %s/s  ↓ %s/s   Connections: %d",
			t.Port, fmtBytes(t.UploadBps), fmtBytes(t.DownloadBps), t.Connections))
	} else {
		lines = append(lines, fmt.Sprintf("  %s  %s  Port 127.0.0.1:%d", t.Name, badge, t.Port))
	}

	d := m.snap.Direct
	if d.OK {
		lines = append(lines, styleMuted.Render(fmt.Sprintf("  Direct (your real IP): %s (%s)", d.IP, d.Loc)))
	} else if d.Err != "" {
		lines = append(lines, styleMuted.Render("  Direct IP: unavailable ("+d.Err+")"))
	} else {
		lines = append(lines, styleMuted.Render("  Direct IP: checking..."))
	}

	return box.Render(strings.Join(lines, "\n"))
}

func (m *Model) renderInstancesPane(w int) string {
	box := stylePane.Width(w)
	if m.focus == PaneInstances {
		box = stylePaneFocused.Width(w)
	}

	tunState := tunnel.StateOff
	if len(m.snap.Tunnels) > 0 {
		tunState = m.snap.Tunnels[0].State
	}

	var lines []string
	lines = append(lines, styleTitle.Render("INSTANCES (Chrome)"))
	for i, inst := range m.snap.Instances {
		prefix := "  "
		if i == m.cursor {
			prefix = "▶ "
		}
		target := inst.Tunnel
		extra := ""
		if inst.Tunnel != "direct" && tunState != tunnel.StateOn {
			extra = styleMuted.Render(fmt.Sprintf(" (tunnel %s)", strings.ToLower(tunState.String())))
		}
		launched := "never launched"
		if !inst.LastLaunched.IsZero() {
			launched = "launched " + inst.LastLaunched.Format("15:04:05")
		}
		row := fmt.Sprintf("%s%-18s → %-8s %s%s", prefix, inst.Name, target, launched, extra)
		if i == m.cursor && m.focus == PaneInstances {
			row = styleSelected.Render(row)
		}
		lines = append(lines, row)
	}
	if len(m.snap.Instances) == 0 {
		lines = append(lines, styleMuted.Render("  (no instances; press n to add one)"))
	}
	return box.Render(strings.Join(lines, "\n"))
}

func (m *Model) renderLogPane(w int) string {
	box := stylePane.Width(w)
	if m.focus == PaneLog {
		box = stylePaneFocused.Width(w)
	}

	stateTag := "● live"
	if m.paused {
		stateTag = fmt.Sprintf("⏸ paused (+%d new)", m.newWhilePz)
	} else if !m.autoFollow {
		stateTag = "scroll"
	}
	dropped := m.eng.Logs().Dropped()
	dropText := ""
	if dropped > 0 {
		dropText = fmt.Sprintf(" · %d dropped", dropped)
	}
	searchText := ""
	if m.search != "" {
		searchText = fmt.Sprintf(" [/%s]", m.search)
	}
	title := fmt.Sprintf("%s  [%s] [%s]%s  %s  %d lines%s",
		styleTitle.Render("LOG"),
		sourceFilters[m.sourceIdx],
		levelLabels[m.levelIdx],
		searchText,
		stateTag,
		len(m.logLines),
		dropText,
	)

	return box.Render(title + "\n" + m.logView.View())
}

func fmtBytes(bps float64) string {
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.1f MB", bps/(1024*1024))
	case bps >= 1024:
		return fmt.Sprintf("%.0f KB", bps/1024)
	default:
		return fmt.Sprintf("%.0f B", bps)
	}
}
