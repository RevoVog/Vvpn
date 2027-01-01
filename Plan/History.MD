# Vvpn Build History

Running log of every build step and commit made while building **Vvpn v1.0**.

Format: **Timestamp** | **Commit Comment** | **Description of changes**

---

| Timestamp | Commit Comment | Description |
|---|---|---|
| 2027-01-01 23:43 +05:30 | `Add Plan/History.MD build log` | Created `Plan/History.MD` to track all build milestones, commits, and changes as we build Vvpn v1.0. Checked environment: `sing-box v1.14.10` found in `learning-path\bin\sing-box.exe` (with `with_gvisor`, `with_wireguard`, `with_clash_api`), Chrome found at `C:\Program Files\Google\Chrome\Application\chrome.exe`, `winget v1.30.320` available, Go not installed yet, `wgcf.exe` not downloaded yet. |
| 2027-01-01 23:53 +05:30 | `M0: project skeleton` | Installed Go `1.27.5` via `winget`, copied `sing-box.exe` (`v1.14.10`) and downloaded `wgcf.exe` (`v2.3.1`) into `VvpnVPN\bin\` (git-ignored). Created GPL-3.0 `LICENSE` at repo root, initialized Go module `github.com/RevoVog/Vvpn/VvpnVPN`, added all 9 `internal/` package stubs (`settings`, `warp`, `logbus`, `singbox`, `health`, `tunnel`, `instance`, `engine`, `tui`), `cmd/vvpn/main.go`, and `build.ps1`. Verified `go build`, `go vet ./...`, and `vvpn.exe version` (`vvpn 0.0.0 (expects sing-box 1.14.10)`). |
| 2027-01-01 23:54 +05:30 | `M0: add Bubble Tea, Bubbles, Lip Gloss, and x/* deps` | Installed Go dependencies into `VvpnVPN/go.mod` and `go.sum`: `bubbletea v1.3.11`, `bubbles v1.0.1`, `lipgloss v1.1.1`, `golang.org/x/sys v0.51.0`, `golang.org/x/net v0.65.0`. (Using stable v1 APIs as planned in `03-tui-design.md`.) |
| 2027-01-01 23:58 +05:30 | `M1: internal/settings` | Implemented `settings.Settings`, `Defaults()`, `Validate()`, atomic `Save()`, and `Load()` (auto-creates defaults if missing) with 6 unit tests covering defaults, duplicate ports, 2-tunnel rejection, invalid DNS/instance tunnel, remote endpoint port 500, round-trip, and corrupt JSON. |
| 2027-01-01 23:58 +05:30 | `M1: internal/warp and vvpn warp import CLI` | Implemented `warp.Account` (with redacted `String()`), `ParseProfile()` / `ParseProfileFile()`, `ParseReserved()`, `Validate()`, atomic `Save()`/`Load()`, fake `testdata/wgcf-profile.conf`, 4 unit tests, and wired `vvpn [--data <dir>] warp import <wgcf-profile.conf> [--reserved a,b,c]` in `cmd/vvpn/main.go`. Smoke-tested with zero secrets printed. |
| 2027-01-01 23:59 +05:30 | `M2: internal/logbus` | Implemented `logbus.Bus` with fixed-size ring buffer (default 5000), non-blocking pub/sub with drop-oldest + drop counter, secret redaction before buffering/sinking/broadcasting, daily log file sink (`vvpn-YYYY-MM-DD.log`) with 14-day retention pruning, and 5 unit tests covering wraparound, drop-oldest, redaction, concurrent publish, and file sink/pruning. |
| 2027-01-02 00:00 +05:30 | `M3: sing-box config generator and check` | Implemented `internal/singbox` (`BuildConfig`, `ResolveEndpointIP`, `RandomSecret`, `WriteConfig`, `Check`), unit tests including live `sing-box.exe v1.14.10 check`, and wired `vvpn check`. Caught and fixed `log.disable_color` (unknown field in 1.14.10); logged as D2 in `Plan/04-build-milestones.md`. |
| 2027-01-02 00:04 +05:30 | `M4: sing-box process manager and Clash API client` | Implemented `internal/singbox` process management (`job_windows.go` with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` and hidden window, `process.go` with stdout/stderr capture + ANSI stripping + level parsing + `WaitReady` + `Stop`, `clash.go` for `/connections` stats) and unit tests. Pushed M0-M4 to `origin/main`. |
