# 04: Build Milestones (Step-by-Step, LLM-Friendly)

> Back to: [PLAN.md](PLAN.md). Specs: [02-backend-design.md](02-backend-design.md), [03-tui-design.md](03-tui-design.md). Setup first: [01-setup-steps.md](01-setup-steps.md).
> Build **in order**. Each milestone ends with a **working, testable result and a Git commit**. Do not start the next one until the acceptance test passes.

---

## 1. Ground Rules (Paste Into Every LLM Prompt)

```
You are helping build "Vvpn v1.0", a Windows-only Go TUI app. Follow the plan files in D:\Vvpn\Plan\.
The Go module lives in D:\Vvpn\VvpnVPN\ (all relative paths like data\ and bin\ are inside it). Work on the main branch.
RULES:
1. Do NOT change decisions in PLAN.md §2. If something seems wrong or impossible, stop and ask me.
2. sing-box is pinned to v1.14.10, run as an external child process. Validate every generated config with `sing-box check` before running.
3. Fail closed. Never add automatic reconnect or fallback to direct for tunnel instances.
4. Never log, print or commit the WireGuard private key or the Clash API secret. `data/` is git-ignored.
5. The Engine (internal/engine) must not import the TUI. The TUI contains no business logic.
6. Windows-only; put Windows-specific code behind //go:build windows.
7. After your changes: `go build ./...`, `go vet ./...`, `go test ./...` must pass. Show me the commands and results.
8. Keep changes limited to the current milestone. Write clear code and short comments for a learner.
9. Only use libraries named in PLAN.md §6, plus golang.org/x/sys/windows and golang.org/x/net/proxy.
```

## 2. Prompt Template (One Milestone at a Time)

```
Context files attached: PLAN.md, 02-backend-design.md, 03-tui-design.md, 04-build-milestones.md, and my working manual-warp.json.
Ground rules: <paste §1>.
Task: implement milestone <Mx> exactly as written in 04-build-milestones.md.
Deliver: the code, the unit tests listed, and the exact commands to run the acceptance test.
Explain briefly what each new file does (I am learning Go).
```
After the LLM answers: run the commands yourself, test, then `git add -A; git commit -m "Mx: <title>"`.

> If a generated config is rejected by `sing-box check`, give the LLM the **exact error text** and your working `manual-warp.json`. The manual config wins.

---

## 3. Milestones

### M0: Project Skeleton
**Do**
- Create `D:\Vvpn\VvpnVPN\` and inside it run `go mod init github.com/RevoVog/Vvpn/VvpnVPN`
- Create the folder layout from [PLAN.md](PLAN.md) §9 inside `VvpnVPN\` (empty packages with `doc.go`)
- `cmd/vvpn/main.go` with sub-commands `version` (prints versions) and a placeholder for the rest
- Add `LICENSE` (GPL-3.0 text) at the repo root, update `.gitignore` (see 01-setup §4)
- Add a `Makefile`-style `build.ps1`: `go build -o vvpn.exe ./cmd/vvpn`

**Accept:** `go build ./...` OK · `.\vvpn.exe version` prints `vvpn 0.0.0 (expects sing-box 1.14.10)`.
**Commit:** `M0: project skeleton`

---

### M1: Settings + WARP Account
**Do**
- `internal/settings`: structs, defaults, load/save, validation (see 02 §3)
- `internal/warp`: parse `wgcf-profile.conf`, `account.json` save/load, `--reserved` parsing
- CLI: `vvpn warp import <file> [--reserved a,b,c]`

**Tests:** settings defaults and validation (duplicate ports, 2 tunnels rejected) · warp parse of a **sample profile with fake keys** (put the sample in `testdata/`) · reserved parsing.
**Accept:** `vvpn warp import <your wgcf-profile.conf> --reserved <a,b,c>` creates `data\warp\account.json`. The command prints **no secrets**.
**Commit:** `M1: settings and WARP account`

---

### M2: LogBus
**Do** `internal/logbus` per 02 §8 (ring buffer, subscribe, file sink, redaction, retention cleanup).
**Tests:** wraparound, drop-oldest with counter, redaction, concurrent publish (`go test -race`).
**Accept:** a tiny test program (or test) publishes 10k entries; buffer holds the last 5000; the file log is written under `data\logs\`.
**Commit:** `M2: logbus`

---

### M3: sing-box Config Generator + `check`
**Do**
- `internal/singbox.BuildConfig` per 02 §4 and golden tests (cloudflare and google DNS)
- Write the file to `data\runtime\sing-box.json`, run `sing-box check`, return its stderr on failure
- Resolve the WARP endpoint IP (fallback `162.159.192.1`)
- CLI: `vvpn check`

**Accept:** `vvpn check` prints `sing-box check: OK`. The generated JSON is **functionally identical** to your working `manual-warp.json` (same fields, other than the secret).
**Note:** record any field name corrections in this file's Decision Log (§6).
**Commit:** `M3: config generator`

---

### M4: sing-box Process Manager
**Do** `internal/singbox` Process: start, hidden window, job object (kill on close), stdout/stderr → LogBus (ANSI stripped, level parsed), readiness check on the port, `Stop`, delete runtime config.
**Tests:** log-line parser (levels, ANSI, long lines). A fake child process (a tiny test helper or `ping -n`) for start/stop/exit-detection.
**Accept (manual):** a small `vvpn dev-run` command starts sing-box, prints its logs live, and Ctrl+C stops it; afterwards **no `sing-box.exe` remains** in Task Manager. Then kill `vvpn.exe` from Task Manager: **sing-box also disappears**.
**Commit:** `M4: sing-box process manager`

---

### M5: Health Checker
**Do** `internal/health` per 02 §6 (tunnel probe via SOCKS5, direct probe, trace parser, `warp=on` requirement).
**Tests:** `ParseTrace` · `httptest` server returning a trace with `warp=on` / `warp=off` / HTTP 500 / timeout.
**Accept (manual):** while `dev-run` is running, a `vvpn dev-probe` prints `ok ip=… loc=… colo=… warp=on …ms` for the tunnel and the real IP/country for direct.
**Commit:** `M5: health checker`

---

### M6: Tunnel State Machine + Engine (Tunnel Part)
**Do**
- `internal/tunnel`: pure `Next` function plus a controller goroutine (02 §7)
- `internal/engine`: `EnableTunnel`, `DisableTunnel`, `Snapshot`, `Events`, `Logs`, `Shutdown`; polling of the Clash API for traffic and connections
- CLI: `vvpn dev-engine` that enables the tunnel and prints events (no TUI yet)

**Tests:** every row of the transition table and the 3 invariants.
**Accept (manual):**
1. Enable → STARTING → ON, with exit IP printed.
2. Kill `sing-box.exe` in Task Manager → **FAILED** within a few seconds, reason shown, **no auto-restart**.
3. Disable → OFF. Enable again → ON.
4. Block UDP 2408 temporarily (or use a wrong `reserved`/key in a copy of the account) → FAILED after the startup timeout.
**Commit:** `M6: tunnel state machine and engine`

---

### M7: Chrome Instances
**Do** `internal/instance` per 02 §9 (path detection, argument building, launch, profile folders). Engine: `LaunchInstance`, `AddInstance`, `RemoveInstance`, persisted in settings.
**Tests:** argument building for direct vs tunnel; path with spaces; tunnel instance refused when the tunnel isn't ON.
**Accept (manual):** with the tunnel ON, launching `WARP window` shows `warp=on` in the Chrome window; `Direct` shows `warp=off`, at the same time. With the tunnel OFF/FAILED, the WARP instance refuses to launch with a clear error.
**Commit:** `M7: chrome instances`

---

### M8: TUI (Module 1 + Module 3)
**Do** `internal/tui` per [03-tui-design.md](03-tui-design.md): layout, tunnel pane, instances pane (launch/new/delete), live log viewer (follow, pause, filters, search, save), help overlay, quit confirmation. `vvpn` with no arguments starts the TUI.
**Accept:** every item in 03 §8.
**Commit:** `M8: terminal UI`

---

### M9: Hardening, DNS Benchmark, Leak Tests
**Do**
- Run the leak checks (01-setup §9) with the **app-launched** WARP window
- DNS benchmark: for `cloudflare` vs `google`, run 20 lookups/page loads through the tunnel and compare. Record results and set the default (Cloudflare unless Google is clearly faster/more reliable)
- Handle edge cases: port already in use, Chrome not found, sing-box missing, no WARP account, settings file corrupt (clear messages, no panics)
- Try WARP ports `500/1701/4500` via `endpoint_port` and document how
**Accept:** the **Test Checklist** (§5) is all ticked.
**Commit:** `M9: hardening and verification`

---

### M10: Docs and Release Prep
**Do**
- `README.md` at repo root: what it is, requirements, quick start (links to Plan/01 for setup), screenshots of the TUI
- Update `OPEN_PROBLEMS.md` (mark solved) and `DISCUSSION_Simple.md`
- Tag `v1.0.0`, build `vvpn.exe` (release assets optional; the repo is source-first)
**Commit:** `M10: docs, v1.0.0`

---

## 4. Estimated Effort (Rough, Part-Time Learning Pace)

| Milestones | Effort |
|---|---|
| Setup ([01](01-setup-steps.md)) | 1 to 2 hours |
| M0 to M3 | about 1 to 2 days |
| M4 to M6 | about 2 to 3 days (trickiest part: process and state machine) |
| M7 | about 0.5 day |
| M8 | about 2 days |
| M9 to M10 | about 1 day |

---

## 5. Final Test Checklist (v1.0 Definition of Done)

**Functional**
- [ ] Enable tunnel → ON within 20 s; exit shows `warp=on`
- [ ] WARP Chrome window shows `warp=on`; Direct Chrome shows `warp=off`, simultaneously
- [ ] Disable tunnel → port closed, sing-box gone, WARP window shows a proxy error
- [ ] Kill `sing-box.exe` → FAILED, no auto-retry, no fallback to direct; `t` → OFF; `t` → ON works
- [ ] Block the network → 3 probe failures → FAILED
- [ ] Tunnel instance refuses to launch when tunnel is not ON
- [ ] Quit app → sing-box is gone; crash app (kill) → sing-box is gone

**Logs**
- [ ] Log viewer shows startup steps, `check` result, sing-box connection lines, health results, state changes
- [ ] Filters, pause, search, save work
- [ ] Log file written daily; private key never appears (search the log folder for the key text)

**Privacy**
- [ ] dnsleaktest (WARP window): no ISP resolver
- [ ] WebRTC test (WARP window): no real IP
- [ ] Proxy listens on `127.0.0.1` only (`netstat -ano | findstr 2081`)
- [ ] `git status` shows no `data/`, keys, or exe files staged

**Quality**
- [ ] `go build`, `go vet`, `go test -race ./...` pass
- [ ] No panics on: missing sing-box, missing Chrome, missing WARP account, corrupt settings, busy port

---

## 6. Decision Log (Build Phase)

| # | Date | Decision / Correction | Status |
|---|---|---|---|
| D1 | 2026-12-26 | Fixed in PLAN.md §2 (7 decisions) | ✅ |
| D1b | 2027-01-01 | PLAN.md §2 decisions 8 to 14 (wgcf, GPL-3.0, VvpnVPN folder, fresh profiles, stop on quit, info logs, main branch) | ✅ |
| D2 | 2027-01-01 | `log.disable_color` is not a valid field in sing-box `v1.14.10` (`unknown field`); omitted it (ANSI stripping happens in Go). All other fields (`endpoints` wireguard, `reserved` int array, `dns.servers` DoH with `detour`, direct route to endpoint tag, `reject` rule, `clash_api`) passed `sing-box check`. | ✅ |
| D3 | | Final DNS default after benchmark (M9) | ⬜ |
| D4 | | Whether `reserved` was needed on this account | ⬜ |

---

## 7. After v1.0 (Ideas, Not Planned)

- Second tunnel source for real multi-country: **Tor exits** (free, sing-box-native), other WireGuard/proxy servers
- Native WARP registration in Go (drop `wgcf`)
- OpenVPN bridge for VPN Gate servers (see [../OPEN_PROBLEMS.md](../OPEN_PROBLEMS.md) P1)
- Web UI on top of the same Engine
- App mode (TUN + process rules) for non-browser programs
- Timed rotation, include/exclude modes
