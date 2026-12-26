# 02: Backend Design (Module 2: Connection Redirecting)

> Back to: [PLAN.md](PLAN.md). Companion files: [03-tui-design.md](03-tui-design.md), [04-build-milestones.md](04-build-milestones.md).
> The backend is the **Engine**: it is **UI-independent**. The TUI only calls Engine commands and reads Engine events. (A web UI could reuse it later.)
> Code sketches below show **intent and shape**. An LLM should write real, compiling Go from them.

---

## 1. Packages

| Package | Responsibility | Depends on |
|---|---|---|
| `internal/settings` | Load/save `data/settings.json`, defaults, validation | none |
| `internal/warp` | WARP account model, import from `wgcf-profile.conf`, store in `data/warp/account.json` | settings |
| `internal/logbus` | `LogEntry`, ring buffer, pub/sub, daily file sink, secret redaction | none |
| `internal/singbox` | **Config generator**, `check`, **process manager**, stdout/stderr capture, Clash API client | settings, warp, logbus |
| `internal/health` | SOCKS5 probe via tunnel, direct probe, trace parser | logbus |
| `internal/tunnel` | **State machine** and controller for one tunnel | singbox, health, logbus |
| `internal/instance` | Instance model, Chrome path detection, Chrome launcher | settings, logbus |
| `internal/engine` | Wires everything. Public commands and event stream | all of the above |
| `internal/tui` | Bubble Tea UI (see 03) | engine |
| `cmd/vvpn` | `main`, CLI sub-commands | engine, tui |

**Dependency rule:** `tui` → `engine` → everything else. Nothing imports `tui`. No package imports `engine` except `cmd` and `tui`.

---

## 2. Core Types (sketch)

```go
// internal/tunnel
type State int
const (
    StateOff State = iota
    StateStarting
    StateOn
    StateFailed
)

// internal/logbus
type Level int // Debug, Info, Warn, Error
type Entry struct {
    Time    time.Time
    Level   Level
    Source  string // "vvpn" | "singbox" | "health" | "warp" | "chrome"
    Message string
}

// internal/health
type Probe struct {
    OK      bool
    IP      string // trace: ip=
    Loc     string // trace: loc=   (country code)
    Colo    string // trace: colo=  (Cloudflare data center)
    Warp    string // trace: warp=  ("on" | "plus" | "off")
    Latency time.Duration
    Err     string
    At      time.Time
}

// internal/instance
type Instance struct {
    ID      string // "direct", "warp-1"
    Name    string
    Tunnel  string // "direct" or a tunnel id ("warp")
    Browser string // "chrome" (only value in v1)
}

// internal/engine
type Snapshot struct {
    Tunnels   []TunnelView   // id, name, state, reason, port, lastProbe, up/down speed, conns
    Instances []InstanceView // instance + lastLaunched + running(best-effort)
    Direct    health.Probe   // real IP/country for comparison
}

type Engine interface {
    EnableTunnel(id string) error
    DisableTunnel(id string) error          // also the way out of FAILED
    LaunchInstance(id string) error
    AddInstance(Instance) error
    RemoveInstance(id string) error
    Snapshot() Snapshot
    Events() <-chan Event                   // state changes, probes, traffic, instance changes
    Logs() *logbus.Bus                      // subscribe + history for the log viewer
    Shutdown(ctx context.Context) error     // stops sing-box
}
```

---

## 3. Settings (`data/settings.json`)

Created with defaults on first run. Human-editable.
```json
{
  "singbox_path": "learning-path\\bin\\sing-box.exe",
  "chrome_path": "auto",
  "data_dir": "data",
  "dns": "cloudflare",
  "log_level": "info",
  "clash_api_port": 9090,
  "health": {
    "url": "https://www.cloudflare.com/cdn-cgi/trace",
    "interval_seconds": 10,
    "timeout_seconds": 5,
    "max_failures": 3,
    "startup_timeout_seconds": 20
  },
  "tunnels": [
    { "id": "warp", "name": "Cloudflare WARP", "type": "warp", "port": 2081, "endpoint_port": 2408 }
  ],
  "instances": [
    { "id": "direct",  "name": "Direct", "tunnel": "direct", "browser": "chrome" },
    { "id": "warp-1",  "name": "WARP window", "tunnel": "warp", "browser": "chrome" }
  ]
}
```
- `singbox_path` relative paths are resolved from the **current working dir or exe dir** (check both).
- `dns`: `"cloudflare"` (default) or `"google"`.
- `tunnels` is a **list** (future: more tunnels). In v1 only **one** `type: "warp"` entry is supported. Validation rejects more and says so clearly.
- Validation: ports 1024-65535, unique, not equal to `clash_api_port`.

**WARP account (`data/warp/account.json`, secret):**
```json
{
  "private_key": "base64...",
  "addresses": ["172.16.0.2/32", "2606:4700:110:xxxx::/128"],
  "peer_public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
  "endpoint_host": "engage.cloudflareclient.com",
  "endpoint_port": 2408,
  "reserved": [0, 0, 0],
  "mtu": 1280
}
```
Created by `vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]` (parses INI-style `[Interface]` / `[Peer]` sections).

---

## 4. sing-box Config Generator (`internal/singbox`)

`BuildConfig(BuildInput) ([]byte, error)`: pure function, deterministic, **golden-file tested**.

```go
type BuildInput struct {
    Tunnel      settings.Tunnel   // port, endpoint_port
    Account     warp.Account
    EndpointIP  string            // resolved IPv4 of the WARP endpoint
    DNS         string            // "cloudflare" | "google"
    LogLevel    string
    ClashPort   int
    ClashSecret string            // random per run
}
```

### Output shape (this is the file written to `data/runtime/sing-box.json`)
```jsonc
{
  "log": { "level": "info", "timestamp": true, "disable_color": true },
  "dns": {
    "servers": [
      // cloudflare default; google variant uses "8.8.8.8" and tag "dns-google"
      { "type": "https", "tag": "dns-main", "server": "1.1.1.1", "detour": "warp" }
    ],
    "final": "dns-main",
    "strategy": "prefer_ipv4"
  },
  "inbounds": [
    { "type": "mixed", "tag": "in-warp", "listen": "127.0.0.1", "listen_port": 2081 }
  ],
  "endpoints": [
    {
      "type": "wireguard", "tag": "warp",
      "address": ["172.16.0.2/32"],
      "private_key": "<from account>",
      "mtu": 1280,
      "peers": [{
        "address": "<EndpointIP>", "port": 2408,
        "public_key": "<peer_public_key>",
        "allowed_ips": ["0.0.0.0/0"],
        "reserved": [0, 0, 0]
      }]
    }
  ],
  "outbounds": [ { "type": "direct", "tag": "direct" } ],
  "route": {
    "rules": [
      { "inbound": ["in-warp"], "outbound": "warp" },
      { "action": "reject" }
    ]
  },
  "experimental": {
    "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "<random>" }
  }
}
```

### Rules for the generator
1. **Always bind to `127.0.0.1`** (never `0.0.0.0`).
2. **Fail-closed routing:** every inbound maps to its tunnel. The **last rule rejects** everything else. There is **no route to `direct`** for tunnel traffic.
3. Use the IPv4 `/32` address only in v1 (skip IPv6) to avoid IPv6 leak/complexity. Keep the IPv6 address in `account.json` for later.
4. **Peer address = resolved IP**, not the hostname, so no DNS is needed to bootstrap. Resolve `engage.cloudflareclient.com` with `net.LookupIP` (IPv4), falling back to `162.159.192.1` if it fails. Log which was used.
5. **Per-tunnel naming:** inbound tag `in-<tunnel id>`, endpoint tag `<tunnel id>` (so a future second tunnel just adds another triple).
6. The **private key and Clash secret never appear in logs.**
7. After writing, **always run** `sing-box check -c <file>` and fail with its stderr if it's not valid. **This is the contract with the pinned version.**
8. **Known uncertainties to resolve while building** (fix the generator when `check` complains, and record the fix in the Decision Log):
   - whether routing directly to the endpoint tag is allowed (else add a `direct` outbound with `"detour": "warp"` and route to that),
   - `reserved` as an array vs base64,
   - exact DNS server field names and `detour` in the 1.14 format,
   - whether `disable_color` exists (else strip ANSI in Go anyway).
   The hand-made config from [01-setup-steps.md](01-setup-steps.md) §7 is the **reference of truth**.

### DNS choices
| `dns` setting | Server | Tag |
|---|---|---|
| `cloudflare` (default) | `1.1.1.1` DoH, through the tunnel | `dns-main` |
| `google` | `8.8.8.8` DoH, through the tunnel | `dns-main` |

---

## 5. sing-box Process Manager (`internal/singbox`)

```go
type Process struct { /* cmd, job handle, done chan, ... */ }
func Start(ctx, path, cfgPath string, bus *logbus.Bus) (*Process, error)
func (p *Process) Stop(timeout time.Duration) error
func (p *Process) Done() <-chan error   // receives exit error (nil if we stopped it)
```
- Command: `sing-box.exe run -c data\runtime\sing-box.json`, working dir `data\runtime`.
- Hide the console window: `SysProcAttr{HideWindow: true, CreationFlags: CREATE_NO_WINDOW}`.
- **Windows Job Object** with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` so sing-box **dies if vvpn dies or crashes**. (`golang.org/x/sys/windows`.)
- Capture **stdout and stderr**, line by line (`bufio.Scanner`, enlarge the buffer to 1 MB), strip ANSI escapes, parse level (`INFO|WARN|ERROR|DEBUG|TRACE|FATAL|PANIC`), publish to `logbus` with `Source: "singbox"`.
- `Stop`: kill the process (and thus job), wait up to `timeout`, then delete `data\runtime\sing-box.json` (contains the key) unless `debug_keep_config` is set.
- **Readiness:** after start, poll TCP connect to `127.0.0.1:<port>` every 200 ms for up to 10 s. Not ready → FAILED ("sing-box did not open the proxy port").
- **Clash API client** (`/connections`, polled 1/s while ON): provides `uploadTotal`, `downloadTotal`, and `len(connections)`. Auth header `Authorization: Bearer <secret>`. Compute speeds from totals. Errors here are **warnings only**, not failures.

---

## 6. Health Checker (`internal/health`)

```go
func ProbeTunnel(ctx, socksAddr string, url string, timeout time.Duration) Probe
func ProbeDirect(ctx, url string, timeout time.Duration) Probe
func ParseTrace(body string) map[string]string // "key=value" lines
```
- **Tunnel probe:** HTTP client whose transport dials through `golang.org/x/net/proxy.SOCKS5("tcp", socksAddr, nil, proxy.Direct)`. The hostname goes to the proxy (**remote DNS**, same as Chrome). Disable keep-alive reuse between probes.
- **Direct probe:** transport with `Proxy: nil` (ignore environment proxies).
- Parse `ip`, `loc`, `colo`, `warp`. Measure latency of the full request.
- **A probe counts as success only if** HTTP 200 **and** `warp` is `on` or `plus`. `warp=off` with the tunnel ON means traffic is **not** using WARP, which is a **failure** ("not going through WARP").
- Tunnel probe: every `interval_seconds` while ON/STARTING. Direct probe: at start and every 60 s.
- Every probe is logged: `health: OK ip=… loc=… colo=… warp=on 183ms` or `health: FAIL (n/3) <error>`.

---

## 7. Tunnel State Machine (`internal/tunnel`)

Implement the transition logic as a **pure function** so it is unit-testable:
```go
type Event int // CmdEnable, CmdDisable, SingboxReady, SingboxExited, ProbeOK, ProbeFail, StartupTimeout, ConfigError
type Action int // StartSingbox, StopSingbox, StartProbing, StopProbing, SetReason...

func Next(s State, ev Event, ctx Counters) (State, []Action, reason string)
```

| From | Event | To | Actions |
|---|---|---|---|
| Off | CmdEnable | Starting | build config, `check`, start sing-box, begin startup timer |
| Starting | SingboxReady | Starting | start probing |
| Starting | ProbeOK | **On** | cancel startup timer |
| Starting | ConfigError / SingboxExited / StartupTimeout | **Failed** | stop sing-box, record reason |
| On | ProbeOK | On | reset failure counter |
| On | ProbeFail (count < max) | On | increment counter |
| On | ProbeFail (count ≥ max) | **Failed** | stop sing-box, record reason |
| On | SingboxExited (unexpected) | **Failed** | record reason |
| Failed | CmdEnable | **Failed** | ignored, log "turn the tunnel OFF first" |
| Failed | CmdDisable | Off | clear reason, counters |
| On / Starting | CmdDisable | Off | stop sing-box |

**Controller:** one goroutine owns the state and processes events from a channel (commands, process exit, probe results, timers). All state changes are logged (`vvpn: tunnel warp: ON → FAILED (3 consecutive probe failures)`) and emitted as Engine events.

**Invariant tests:** (1) FAILED never goes to ON without passing through OFF. (2) In FAILED, sing-box is not running. (3) Enable while FAILED is a no-op.

---

## 8. LogBus (`internal/logbus`)

```go
type Bus struct { /* ring buffer, subscribers */ }
func New(capacity int) *Bus                 // capacity 5000
func (b *Bus) Publish(e Entry)              // never blocks the caller
func (b *Bus) Subscribe(buf int) (<-chan Entry, cancel func())
func (b *Bus) Snapshot() []Entry            // history for the log pane when it opens
func (b *Bus) AddSink(w io.Writer)          // file sink
func (b *Bus) SetRedact(secrets ...string)  // replace secrets with "***" before storing
```
- Slow subscribers **lose old messages** (drop-oldest). Count drops and show `… N messages dropped`.
- File sink: `data/logs/vvpn-YYYY-MM-DD.log`, one line per entry: `2026-12-26 15:10:11 INFO  singbox  inbound connection from 127.0.0.1:5555`. Delete files older than 14 days on startup.
- Redaction applies to **all** entries before they reach the buffer or file.

**What gets logged (minimum):**
| Source | Examples |
|---|---|
| vvpn | app start/stop, settings loaded, WARP account loaded (no secrets), config generated, `check` result, state transitions, instance launches |
| singbox | everything from sing-box stdout/stderr: inbound/outbound connections, DNS, handshake, errors |
| health | each probe result with IP/country/colo/latency |
| warp | account import, endpoint resolution (which IP) |
| chrome | which Chrome path, command line (with the profile path, no secrets), PID |

---

## 9. Chrome Instance Launcher (`internal/instance`)

**Chrome path detection (order):**
1. `settings.chrome_path` if not `"auto"`
2. Registry `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe` (default value)
3. `C:\Program Files\Google\Chrome\Application\chrome.exe`
4. `C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`
5. `%LOCALAPPDATA%\Google\Chrome\Application\chrome.exe`

**Launch (tunnel instance):**
```
chrome.exe --user-data-dir=<data>\profiles\<instance id>
           --proxy-server=socks5://127.0.0.1:<tunnel port>
           --force-webrtc-ip-handling-policy=disable_non_proxied_udp
           --no-first-run --no-default-browser-check --new-window
           https://www.cloudflare.com/cdn-cgi/trace
```
**Launch (direct instance):** same, but with `--no-proxy-server` instead of the proxy and WebRTC flags.

Rules:
- A tunnel instance **can only be launched when its tunnel is `ON`**. Otherwise the Engine returns an error ("Tunnel is OFF/FAILED") and logs it.
- The profile directory is **created if missing**. One profile per instance ID. Never use the user's normal Chrome profile.
- Start with `exec.Command(...).Start()`. Do **not** put Chrome in the job object (windows should survive an app exit). Log the PID.
- "Running" status is **best effort** (Chrome may hand off to an existing process for that profile). Show "launched hh:mm:ss" instead of promising live status.
- Escape paths with spaces correctly (pass args as separate strings, never one joined string).

---

## 10. CLI Commands (`cmd/vvpn`)

| Command | Action |
|---|---|
| `vvpn` | Start the TUI |
| `vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]` | Import the WARP account into `data/warp/account.json` |
| `vvpn check` | Generate the config and run `sing-box check`. Print result and exit (no tunnel start) |
| `vvpn version` | Print the vvpn version and the expected sing-box version |
| `vvpn --data <dir>` | Use a different data directory |

At TUI start: if no WARP account is found, show a clear message in the log and status ("Run `vvpn warp import …`") and keep the Enable key disabled.

---

## 11. Security & Robustness Checklist

- [ ] Listen on `127.0.0.1` only
- [ ] Private key, Clash secret: never printed or logged; `data/` git-ignored
- [ ] Generated config deleted when sing-box stops (unless debug)
- [ ] No auto-fallback to direct for tunnel instances
- [ ] sing-box dies with vvpn (job object)
- [ ] All goroutines stop on `Shutdown` (use `context`)
- [ ] Probes and process starts have timeouts
- [ ] Ports in use → clear error, not a hang
- [ ] Never run a downloaded or unvalidated config: always `sing-box check` first
- [ ] Windows-only code behind `//go:build windows`

---

## 12. Tests (Unit, Run With `go test ./...`)

| Package | Tests |
|---|---|
| `settings` | defaults, validation errors (duplicate ports, 2 tunnels) |
| `warp` | parse sample `wgcf-profile.conf`; `--reserved` parsing; missing fields |
| `singbox` | **golden-file** config for cloudflare and google DNS; secrets absent from logs; log-line parser (levels, ANSI stripping) |
| `health` | `ParseTrace`; probe success only if `warp=on`; timeout handling (httptest server) |
| `tunnel` | every row in the transition table; the three invariants |
| `logbus` | ring wraparound, drop-oldest, redaction, concurrent publish |
| `instance` | argument building for direct vs tunnel, path with spaces |
