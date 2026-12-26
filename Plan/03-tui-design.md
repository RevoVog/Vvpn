# 03: TUI Design (Module 1: Tunnel Control + Instances, and Module 3: Live Log Viewer)

> Back to: [PLAN.md](PLAN.md). Backend API: [02-backend-design.md](02-backend-design.md).
> Stack: **Bubble Tea** (`github.com/charmbracelet/bubbletea`) + **Bubbles** (viewport, textinput, help) + **Lip Gloss** (styling).
> Run in **Windows Terminal** (best Unicode and color support). Classic `cmd.exe` works but may render box lines poorly.

---

## 1. Principles

1. The TUI **only** calls Engine methods and renders Engine events. **No business logic** in the TUI.
2. **Never block** the UI loop. Engine calls that take time run in a `tea.Cmd` and return a message.
3. One screen, three panes. No nested menus in v1.
4. Colors carry meaning: **green** ON · **yellow** STARTING · **red** FAILED · **grey** OFF.
5. Every key action produces a log line (so the log viewer tells the story).

---

## 2. Main Screen Layout

```
┌ Vvpn v1.0 ─────────────────────────────────────────────── sing-box 1.14.10 ┐
│ TUNNEL                                                                     │
│  Cloudflare WARP   ● ON      Exit: 104.28.x.x  (LK · CMB)   Latency 183 ms │
│  Port 127.0.0.1:2081         ↑ 12 KB/s  ↓ 340 KB/s   Connections: 14       │
│  Direct (your real IP): 203.0.x.x (LK)                                     │
├────────────────────────────────────────────────────────────────────────────┤
│ INSTANCES (Chrome)                                                         │
│  ▶ WARP window      → WARP tunnel      launched 15:12:03                   │
│    Direct           → direct           never launched                      │
├────────────────────────────────────────────────────────────────────────────┤
│ LOG   [all] [info+]  ● live                                      1,284 lines│
│ 15:12:01 vvpn    tunnel warp: STARTING                                     │
│ 15:12:01 vvpn    config generated, sing-box check OK                       │
│ 15:12:02 singbox INFO inbound/mixed[in-warp]: started at 127.0.0.1:2081    │
│ 15:12:04 health  OK ip=104.28.x.x loc=LK colo=CMB warp=on 183ms            │
│ 15:12:04 vvpn    tunnel warp: ON                                           │
│ 15:12:09 singbox INFO inbound connection from 127.0.0.1:50321              │
├────────────────────────────────────────────────────────────────────────────┤
│ t tunnel on/off · ↑↓ select · Enter launch · n new · d delete · Tab pane   │
│ l/ filter · p pause · c clear · / search · s save · ? help · q quit        │
└────────────────────────────────────────────────────────────────────────────┘
```
Sizes: tunnel pane fixed height (about 5 rows), instances pane (about 5 rows, scroll if more), log pane takes the rest. Handle `tea.WindowSizeMsg` and re-layout. Minimum supported size 80×24.

### FAILED state example
```
│  Cloudflare WARP   ✖ FAILED   Reason: 3 consecutive health probes failed   │
│  Tunnel is STOPPED. Press t to turn it OFF, then t again to re-enable.      │
```
Instances bound to the tunnel are greyed out with "(tunnel failed)".

---

## 3. Panes and Focus

`Tab` / `Shift+Tab` cycles focus: **Tunnel → Instances → Log**. The focused pane has a bright border. Keys act on the focused pane unless marked **global**.

### Global keys
| Key | Action |
|---|---|
| `t` | Toggle the tunnel: OFF→enable. ON/STARTING→disable. FAILED→disable (returns to OFF). |
| `Tab` / `Shift+Tab` | Move focus |
| `?` | Toggle help overlay |
| `q` / `Ctrl+C` | Quit. If the tunnel is ON, ask "Stop tunnel and quit? (y/n)". Calls `Shutdown`. |

### Instances pane
| Key | Action |
|---|---|
| `↑` `↓` / `k` `j` | Select instance |
| `Enter` | **Launch** the selected instance (Chrome). Error shown in the status line and log if the tunnel isn't ON. |
| `n` | New instance form: **name** (text) and **tunnel** (choose: direct / WARP). ID auto-generated from the name. |
| `d` | Delete the selected instance (confirm `y/n`). Does not delete the profile folder. |

### Log pane
| Key | Action |
|---|---|
| `↑` `↓` `PgUp` `PgDn` `Home` `End` | Scroll. Scrolling up **pauses auto-follow**. `End` resumes it. |
| `p` | Pause / resume live updates |
| `l` | Cycle **level** filter: all → info+ → warn+ → error |
| `f` | Cycle **source** filter: all → vvpn → singbox → health → chrome → warp |
| `/` | Search: type text, `Enter` applies, `Esc` clears. Matches highlighted |
| `c` | Clear the view (the file log is untouched) |
| `s` | Save the currently filtered view to `data/logs/export-<time>.log` |

---

## 4. Tunnel Pane Details

Show:
- Tunnel name, **state badge** (● ON / ◐ STARTING / ✖ FAILED / ○ OFF) with reason when FAILED
- **Exit IP, country code, Cloudflare colo, latency** (from the latest probe)
- **Port**, **upload/download speed** (from Clash API totals), **connection count**
- **Direct (your real IP)** line for comparison (from the direct probe)
- Warning if `warp` ≠ on while the tunnel is ON ("Traffic not using WARP")
- If no WARP account: `No WARP account. Run: vvpn warp import <wgcf-profile.conf>` and `t` is disabled

Refresh: on every Engine event; speeds smoothed over about 3 s.

---

## 5. Live Log Viewer (Module 3) Details

**Content:** every `logbus` entry, shown as `HH:MM:SS  source  message`. Color by level (grey debug, white info, yellow warn, red error) and a different color per source.

**Behaviour**
- On open: load `Bus.Snapshot()` (history), then subscribe for live entries.
- **Auto-follow** the newest line, unless the user scrolled up or paused. Show a `⏸ paused` / `↓ N new` indicator.
- Filters (level, source, search) are applied **in the view**. The buffer keeps everything.
- Long lines **wrap** (or truncate with `…` plus a key to widen). Use `viewport` from Bubbles.
- Show a counter of total lines and dropped entries.
- Performance: cap rendered lines to the last ~2000 matching entries.

**Useful lines to make visible (for the "connection info" requirement):**
- tunnel start / config / check results
- sing-box: inbound connection from `127.0.0.1:port`, outbound connection to `host:port`, DNS queries and answers, WireGuard handshake status, errors
- health: exit IP, country, colo, latency, failure counts
- Chrome launch events

> Tip: sing-box logs per-connection lines at `info`. If you want less noise, set `log_level` to `warn` in settings (or add a UI toggle later).

---

## 6. Bubble Tea Structure

```go
// internal/tui
type Model struct {
    eng       engine.Engine
    snap      engine.Snapshot
    focus     Pane              // PaneTunnel | PaneInstances | PaneLog
    instances list/selection state
    logView   viewport.Model
    logFilter struct{ level logbus.Level; source string; query string }
    logLines  []logbus.Entry    // local copy (capped)
    paused    bool
    form      *newInstanceForm  // nil unless open
    confirm   *confirmDialog    // nil unless open
    status    string            // one-line message (errors, hints)
    width, height int
}

// Messages
type engineEventMsg engine.Event
type logEntryMsg   logbus.Entry
type tickMsg       time.Time    // 1s tick for relative times / speed smoothing
type cmdResultMsg  struct{ err error; what string }
```
- `Init()`: subscribe to Engine events and the LogBus (each a `tea.Cmd` that waits on a channel and returns a msg, then re-arms itself).
- `Update()`: switch on message type: `tea.KeyMsg`, `tea.WindowSizeMsg`, `engineEventMsg`, `logEntryMsg`, `tickMsg`, `cmdResultMsg`.
- `View()`: compose the three panes with Lip Gloss (`lipgloss.JoinVertical`), then the help bar.
- Run with `tea.NewProgram(model, tea.WithAltScreen())`.

Files: `tui/model.go`, `update.go`, `view.go`, `tunnelpane.go`, `instancepane.go`, `logpane.go`, `styles.go`, `keys.go`, `forms.go`.

---

## 7. Why TUI and Not Web UI (Decision Note)

| | TUI (chosen) | Web UI |
|---|---|---|
| Extra pieces | None | HTTP server, HTML/JS, browser tab |
| Difficulty in Go | Moderate (Bubble Tea is easy to learn) | Moderate-high (frontend + backend + websockets) |
| Fits log viewing | Very well | Well |
| Runs without a browser | Yes | No (and a browser tab would itself need a tunnel decision) |
| Later swap | The Engine API is UI-agnostic, so a web UI can be added | n/a |

---

## 8. TUI Acceptance Checks

- [ ] Resizing the terminal re-lays out cleanly (80×24 minimum)
- [ ] `t` cycles OFF → STARTING → ON; again → OFF
- [ ] Forcing a failure (kill `sing-box.exe` in Task Manager) shows FAILED in red with a reason, within about 3 s, and `t` returns to OFF
- [ ] `Enter` on a tunnel instance while OFF shows a clear error and does not launch Chrome
- [ ] `Enter` on Direct launches Chrome regardless of tunnel state
- [ ] Log pane follows live, pauses on scroll, resumes with `End`; filters and search work
- [ ] Quitting with the tunnel ON asks for confirmation, and no `sing-box.exe` remains afterwards
