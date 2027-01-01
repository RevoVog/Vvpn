# Vvpn v1.0: Master Plan

> **Read this file first.** It explains what Vvpn is, how it works, and which technologies it uses.
> Detailed build material is split into the component files listed in §12.
> This plan is written so that **an LLM can build v1.0 from these files**, one milestone at a time (see §13).
> Status: **PLAN FINAL FOR v1. Ready to build once the setup steps in [01-setup-steps.md](01-setup-steps.md) pass.**

---

## 1. What Vvpn v1.0 Is

A **free, open-source, Windows-only terminal app (TUI)**, written in **Go**, for personal use. It:

1. Runs **one Cloudflare WARP (WireGuard) tunnel** through **sing-box**.
2. Lets you **launch separate Chrome windows ("instances")**. Each instance is bound either to the **WARP tunnel** or to the **normal (direct) internet**, so they can run side by side.
3. Shows a **live log** of everything happening: setup, connections, successes, errors.
4. **Fails closed:** if the tunnel breaks, tunnel traffic stops until you manually turn the tunnel off in the UI.

**Cost:** \$0. **Admin rights:** not needed. **Drivers:** none.

---

## 2. Decisions (Your 7 Points, Plus What Follows From Them)

| # | Your decision | Result in this plan |
|---|---|---|
| 1 | Use **sing-box** as the proxy base | sing-box **v1.14.10**, run as a **separate child process** controlled by our Go app. |
| 2 | **Cloudflare WARP via WireGuard**, no country choice. If 2 countries are impossible, use one tunnel + direct | See §3: **2 countries are impossible with WARP.** So **v1 = 1 WARP tunnel + direct.** |
| 3 | **Go + Terminal UI** (if not harder) | **Go + Bubble Tea TUI.** It is not harder than a web UI, and it needs no browser or web server. |
| 4 | On tunnel failure: **stop until I turn the VPN off manually** | Latched **FAILED** state that stops the tunnel until you disable it (§7). |
| 5 | DNS: fastest and most reliable | **Cloudflare 1.1.1.1 over HTTPS, sent through the tunnel.** Google 8.8.8.8 is a setting (§8). |
| 6 | Open source, personal use | **GPL-3.0** (compatible with sing-box's license), public GitHub repo. |
| 7 | Windows only for now | Windows 10/11 x64. No cross-platform code in v1. |

### Confirmed on 2027-01-01

| # | Question | Decision |
|---|---|---|
| 8 | How is the WARP account created? | **`wgcf` once, by hand**, then imported with `vvpn warp import` |
| 9 | License | **GPL-3.0** |
| 10 | Where do the app and runtime files live? | **`D:\Vvpn\VvpnVPN\`** (Go project), with **`bin\`** (sing-box.exe) and **`data\`** (key, profiles, logs) inside it. Both git-ignored. |
| 11 | Chrome profiles | **Fresh separate profiles for both WARP and Direct.** Your normal Chrome is never touched. |
| 12 | On app quit | **Stop the tunnel** (and sing-box) |
| 13 | Default log level | **`info`** (every connection shown; filter in the viewer) |
| 14 | Git branch | **Build on `main`** (`localVpn` already merged via PR #1) |

**Browser:** Chrome (earlier decision, see [BROWSER_TABS_PLAN.md](../BROWSER_TABS_PLAN.md)).
**Routing method:** **one local proxy port per tunnel**, with browser instances pointed at the port (no TUN, no process rules).

---

## 3. Feasibility Result: Can WARP Give Two Countries?

**No.** Cloudflare WARP (free) connects you to the **nearest Cloudflare data center**, and your exit IP normally shows **your own country**. There's no country picker, even on paid WARP+. A second WARP account would give a second tunnel in the **same country**, which is useless for location switching.

**Your fallback rule applies:** v1 = **one tunnel (WARP) + direct internet.**

What WARP *does* give you:
- A **different IP** from your home IP (Cloudflare's), with encrypted traffic from your PC to Cloudflare.
- A **separate network path per browser window**: one window on WARP, one on your normal connection. This is the real value of v1 and proves the whole architecture.

**Built so more tunnels can be added later** (Tor, other WireGuard servers, proxy links): the settings file has a **list** of tunnels. v1 just ships with one entry. See [02-backend-design.md](02-backend-design.md) §3.

> ⚠️ **Honest note:** WARP via a third-party tool (`wgcf`) is not an official Cloudflare client feature. It is widely used but can change or break. This is accepted for a personal tool.

---

## 4. Architecture

```
┌───────────────────────────────── vvpn.exe (Go, one process) ─────────────────────────────────┐
│                                                                                               │
│  ┌──────────────────────┐   events / commands   ┌───────────────────────────────────────┐   │
│  │  MODULE 1: TUI       │ ◄───────────────────► │  MODULE 2: BACKEND (Engine)           │   │
│  │  Bubble Tea          │                       │  - Settings & WARP account            │   │
│  │  - tunnel on/off     │                       │  - sing-box config generator          │   │
│  │  - instance list     │                       │  - sing-box process manager           │   │
│  │  - launch Chrome     │                       │  - health checker (via SOCKS)         │   │
│  │                      │                       │  - tunnel state machine (fail-closed) │   │
│  │  MODULE 3: LOG VIEW  │ ◄──── log events ──── │  - Chrome instance launcher           │   │
│  │  (inside the TUI)    │                       │  - LogBus (ring buffer + file)        │   │
│  └──────────────────────┘                       └───────────────┬───────────────────────┘   │
└─────────────────────────────────────────────────────────────────┼───────────────────────────┘
                                                                  │ starts / stops, reads stdout
                                                                  ▼
                                        ┌──────────────────────────────────────────┐
                                        │ sing-box.exe v1.14.10 (child process)    │
                                        │  mixed inbound 127.0.0.1:2081            │
                                        │        │ route by inbound                │
                                        │        ▼                                 │
                                        │  WireGuard endpoint "warp" ──UDP 2408──► Cloudflare WARP
                                        └──────────────────────────────────────────┘
 
  Chrome window A (instance "WARP")   ──► --proxy-server=socks5://127.0.0.1:2081 ──► sing-box ──► WARP
  Chrome window B (instance "Direct") ──► (no proxy)                                           ──► your normal ISP
```

### Why this design
- **No admin, no driver:** sing-box's WireGuard endpoint runs in user mode. There is no TUN adapter, so nothing changes your system's network.
- **Fail-closed by construction:** a tunnel instance only knows the proxy port. If sing-box is stopped, the port is closed and Chrome shows "proxy connection failed". It **never silently falls back to direct**.
- **Simple routing:** one inbound port per tunnel. No process-matching, no DNS-owner problems.
- **Separate child process:** sing-box crashes don't take down the UI, and its stdout is our log source.

---

## 5. The Three Modules

### Module 1: UI (tunnel control + instance selection)
Terminal UI. Shows the tunnel status card, the instance list, and lets you:
- **Enable / disable the tunnel** (key `t`)
- **Pick an instance** (arrow keys) and **launch it** (`Enter`), where an instance is a Chrome window set bound to Direct or WARP
- Add / remove instances
Details: [03-tui-design.md](03-tui-design.md)

### Module 2: Backend (connection redirecting)
Everything that actually makes it work: WARP account, config generation, running sing-box, health checks, the fail-closed state machine, launching Chrome with the right proxy flag.
Details: [02-backend-design.md](02-backend-design.md)

### Module 3: Live Log Viewer
A pane in the TUI that streams **all** events in real time:
- sing-box output (inbound connections, outbound connections, DNS, errors)
- Backend events (starting, config written, checks passed, state changes)
- Health probe results (exit IP, country, latency, pass/fail)
- Chrome launches
Filter by level/source, pause, scroll, search, save to file.
Details: [03-tui-design.md](03-tui-design.md) §5 and [02-backend-design.md](02-backend-design.md) §8

---

## 6. Tech Stack

| Layer | Choice | Why |
|---|---|---|
| Language | **Go** (latest stable release; install from go.dev or `winget install GoLang.Go`) | You chose it. Same language as sing-box, single static `.exe`. |
| Proxy core | **sing-box v1.14.10** (external `sing-box.exe`) | Pinned in the learning path. Native WireGuard endpoint, SOCKS inbound, Clash API. |
| Tunnel | **Cloudflare WARP over WireGuard** | Free. Provisioned with **`wgcf`** (open source) for v1. |
| TUI | **Bubble Tea** + **Bubbles** + **Lip Gloss** (`github.com/charmbracelet/...`) | The standard modern Go TUI stack. |
| Health probe | Go `net/http` + `golang.org/x/net/proxy` (SOCKS5 dialer) | Probes through the tunnel with no extra tools. |
| Probe target | `https://www.cloudflare.com/cdn-cgi/trace` | Returns `ip`, `loc`, `colo`, and `warp=on/off`. Perfect for verifying the tunnel. |
| Process control | Go `os/exec` (Windows job-object cleanup so sing-box dies with the app) | No service needed. |
| Browser | **Google Chrome** (path auto-detected) | Chosen for testing. |
| Settings | JSON files in `data/` | Simple, human-editable. |
| Logs | In-memory ring buffer + daily log file | Live view plus history. |
| Tests | Go `testing` (unit), manual checklist (integration) | Realistic for a personal tool. |
| License | **GPL-3.0** | Matches sing-box; open source. |

> Not used in v1: Web UI, Windows Service, TUN mode, OpenVPN, Tor, installers, code signing.

---

## 7. Tunnel Lifecycle and Fail-Closed Behavior

```
            enable (t)                 first probe OK
   OFF ───────────────► STARTING ───────────────────────► ON
    ▲                      │  start error / probe timeout   │
    │                      ▼                                │ sing-box exited, OR
    │                   FAILED ◄────────────────────────────┘ N health probes failed
    │                      │  (latched: sing-box STOPPED, port closed, no auto-retry)
    └──── disable (t) ─────┘   user must manually turn the tunnel OFF, then ON again
```

| State | sing-box | Proxy port | Tunnel instances | UI |
|---|---|---|---|---|
| OFF | not running | closed | cannot launch | grey |
| STARTING | starting | opening | cannot launch | yellow |
| ON | running | open | can launch | green + exit IP/country |
| **FAILED** | **stopped** | **closed** | **cannot launch; running windows lose connection** | **red + reason** |

**Rules**
1. **No automatic reconnect, no fallback to direct.** (Your decision #4.)
2. The only way out of FAILED is **disable**, which returns to OFF, then **enable** again.
3. **Direct instances are unaffected** by tunnel state.
4. Already-open tunnel windows keep pointing at a closed port, so they show an error page instead of leaking.
5. Quitting the app stops sing-box (a confirm appears if the tunnel is ON).

**Failure triggers:** sing-box exits unexpectedly · `sing-box check` fails · no successful probe within 20 s of start · 3 consecutive failed probes (interval 10 s, timeout 5 s; all configurable).

---

## 8. DNS Decision

| Option | Verdict |
|---|---|
| **Cloudflare `1.1.1.1` over HTTPS, via the tunnel** | ⭐ **Default.** WARP traffic already exits inside Cloudflare's network, so this is the shortest path and very reliable. Encrypted and private. |
| Google `8.8.8.8` over HTTPS, via the tunnel | Setting `dns: "google"`. Good backup if Cloudflare DNS has trouble. |
| sing-box default / system DNS | Not used for tunnel traffic: it would use your ISP resolver, which is a leak. |

How DNS works here: Chrome hands the **hostname** to the SOCKS5 proxy, and sing-box resolves it **inside the tunnel**. Verify with dnsleaktest.com (checklist in [04-build-milestones.md](04-build-milestones.md)). A quick benchmark of both servers through the tunnel is part of milestone M9.

---

## 9. Repository Layout (Target)

```
D:\Vvpn\                        # Git repo root (docs + app)
├─ Plan\                       # these planning docs (incl. Knowledge\)
├─ learning-path\              # sing-box learning material
├─ DISCUSSIONS.md, ...         # earlier discussion docs
└─ VvpnVPN\                    # ◄ THE APP (Go module root; all relative paths below start here)
   ├─ cmd\vvpn\main.go         # entry point
   ├─ internal\
│   ├─ settings\               # load/save settings.json
│   ├─ warp\                   # WARP account: parse wgcf profile, reserved bytes
│   ├─ singbox\                # config generator, process manager, log capture
│   ├─ health\                 # SOCKS probe, trace parser
│   ├─ tunnel\                 # state machine (OFF/STARTING/ON/FAILED)
│   ├─ instance\               # Chrome launcher, instance model
│   ├─ logbus\                 # ring buffer, pub/sub, file sink
│   ├─ engine\                 # ties everything together, exposes commands + events
   │   └─ tui\                 # Bubble Tea models/views
   ├─ bin\                     # sing-box.exe (+ wgcf.exe)  (GIT-IGNORED)
   ├─ data\                    # runtime data (GIT-IGNORED): settings, warp account, runtime config, profiles, logs
   ├─ go.mod / go.sum
   └─ build.ps1
LICENSE (GPL-3.0) at the repo root
```

> All relative paths in the Plan docs (`data/...`, `bin\...`) are relative to **`D:\Vvpn\VvpnVPN\`**. vvpn.exe finds them next to itself (or in the current directory).

---

## 10. v1.0 Scope

### In scope
- [x] WARP tunnel on/off from the TUI
- [x] Direct and WARP Chrome instances (launch from the TUI)
- [x] Fail-closed latched failure state
- [x] Live log viewer (sing-box + backend + health), with filters and file log
- [x] Exit IP / country / latency / traffic shown for the tunnel; real IP/country shown for direct
- [x] DNS through the tunnel (Cloudflare default, Google option)
- [x] Settings JSON; WARP account import from `wgcf` output

### Out of scope (later)
- More tunnels (Tor, other WireGuard servers), country selection
- Web UI
- TUN / process-based routing for non-browser apps
- OpenVPN / VPN Gate servers
- Timed rotation, include/exclude modes
- Native WARP registration inside the app (v1 uses `wgcf`)
- Installer, auto-update, tray icon, Windows Service

---

## 11. Known Risks and Limits

| Risk | Impact | Handling |
|---|---|---|
| WARP exit = your own country | No geo-switching | Accepted. v1 proves the architecture. |
| `wgcf`/WARP registration is unofficial and may change | Account setup might break | Isolated in `internal/warp`; manual fallback documented. |
| UDP 2408 blocked on some networks | Tunnel can't connect | Try alternative WARP ports (500, 1701, 4500) via a setting. |
| `reserved` bytes needed for some accounts | Handshake silently fails | Documented how to obtain them ([01-setup-steps.md](01-setup-steps.md) §6). |
| Local proxy port open to other local programs (Chrome can't use SOCKS auth) | Another local program could use your tunnel | Bind **127.0.0.1 only**. Accepted for personal use. |
| WebRTC can reveal real IP in Chrome | IP leak | Launch flag `--force-webrtc-ip-handling-policy=disable_non_proxied_udp`; verify with browserleaks. |
| sing-box config format changes | Generator breaks on upgrade | Pinned to 1.14.10; every config is validated with `sing-box check` before running. |
| Windows Defender flags unsigned `sing-box.exe` / `vvpn.exe` | Blocked or deleted | Add a folder exclusion. |

---

## 12. Document Index

| File | Content |
|---|---|
| **PLAN.md** (this file) | Overview, decisions, architecture, stack, scope |
| [01-setup-steps.md](01-setup-steps.md) | Install Go, sing-box, wgcf; get a WARP account; **prove the tunnel by hand** before coding |
| [02-backend-design.md](02-backend-design.md) | Packages, interfaces, full sing-box config spec, state machine, health, logs, Chrome launcher, settings schema |
| [03-tui-design.md](03-tui-design.md) | Screens, layout, keys, log viewer, Bubble Tea structure |
| [04-build-milestones.md](04-build-milestones.md) | Ordered milestones M0 to M10 with acceptance tests, LLM prompt template, test checklist |
| [Knowledge/Knowledge.md](Knowledge/Knowledge.md) | Complete beginner-friendly guide to Vvpn and all surrounding technologies, with diagrams and videos |

Background (earlier discussions): [DISCUSSION_Simple.md](../DISCUSSION_Simple.md), [BROWSER_TABS_PLAN.md](../BROWSER_TABS_PLAN.md), [OPEN_PROBLEMS.md](../OPEN_PROBLEMS.md), [DISCUSSIONS.md](../DISCUSSIONS.md).

---

## 13. How to Build v1 With an LLM

1. Complete **[01-setup-steps.md](01-setup-steps.md)** yourself, ending with a **hand-made sing-box config that works**. This proves WARP + sing-box + Chrome on your PC before any Go code exists.
2. Give the LLM these files as context: **PLAN.md, 02-backend-design.md, 03-tui-design.md, 04-build-milestones.md** (plus your working hand-made config).
3. Ask for **one milestone at a time** using the prompt template in [04-build-milestones.md](04-build-milestones.md) §2.
4. After each milestone: run `go build ./...`, `go vet ./...`, `go test ./...`, run the milestone's acceptance test, then **commit**.
5. **Rules for the LLM** (paste them in every prompt):
   - Do not change decisions in §2. If one seems wrong, stop and ask.
   - Pin sing-box to 1.14.10 and validate generated configs with `sing-box check`.
   - Never log or print the WireGuard private key. Never commit `data/`.
   - Fail closed. Never add automatic fallback to direct.
   - Keep the Engine UI-independent (a future Web UI must be able to reuse it).

---

## 14. Open Items (Don't Block v1)

- [ ] Confirm the exact `reserved` requirement on your account (setup step §6).
- [ ] Confirm sing-box 1.14.10 accepts routing straight to an endpoint tag (otherwise use the wrapper in [02-backend-design.md](02-backend-design.md) §4).
- [ ] Benchmark DNS (Cloudflare vs Google) through the tunnel (M9).
- [ ] Decide later: second tunnel source (Tor exits, or another provider) for real multi-country.
