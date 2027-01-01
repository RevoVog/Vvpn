# Vvpn Build History

Running log of every build step and commit made while building **Vvpn v1.0**.

Format: **Timestamp** | **Commit Comment** | **Description of changes**

---

| Timestamp | Commit Comment | Description |
|---|---|---|
| 2027-01-01 23:43 +05:30 | `Add Plan/History.MD build log` | Created `Plan/History.MD` to track all build milestones, commits, and changes as we build Vvpn v1.0. Checked environment: `sing-box v1.14.10` found in `learning-path\bin\sing-box.exe` (with `with_gvisor`, `with_wireguard`, `with_clash_api`), Chrome found at `C:\Program Files\Google\Chrome\Application\chrome.exe`, `winget v1.30.320` available, Go not installed yet, `wgcf.exe` not downloaded yet. |
| 2027-01-01 23:53 +05:30 | `M0: project skeleton` | Installed Go `1.27.5` via `winget`, copied `sing-box.exe` (`v1.14.10`) and downloaded `wgcf.exe` (`v2.3.1`) into `VvpnVPN\bin\` (git-ignored). Created GPL-3.0 `LICENSE` at repo root, initialized Go module `github.com/RevoVog/Vvpn/VvpnVPN`, added all 9 `internal/` package stubs (`settings`, `warp`, `logbus`, `singbox`, `health`, `tunnel`, `instance`, `engine`, `tui`), `cmd/vvpn/main.go`, and `build.ps1`. Verified `go build`, `go vet ./...`, and `vvpn.exe version` (`vvpn 0.0.0 (expects sing-box 1.14.10)`). |
