# 01: Setup Steps (Before Writing Any Go Code)

> Goal: end with a **hand-made sing-box config that works with Chrome through WARP**. Once this works, the app is "just" automation around it.
> Back to: [PLAN.md](PLAN.md). Time: about 1 to 1.5 hours. Cost: \$0. Admin rights: not needed (except installing Go/Chrome if missing).

**Checklist (tick as you go)**
- [ ] §1 Go installed
- [ ] §2 sing-box 1.14.10 in `VvpnVPN\bin\`
- [ ] §3 `wgcf` downloaded
- [ ] §4 Repo initialised, `.gitignore` updated
- [ ] §5 WARP account created
- [ ] §6 Reserved bytes obtained
- [ ] §7 Hand-made config passes `sing-box check`
- [ ] §8 Chrome shows WARP exit, direct Chrome shows real IP
- [ ] §9 Leak checks done

---

## 1. Install Go

Go is **not installed yet** on this PC (checked 2026-12-26).
```powershell
winget install --id GoLang.Go -e
```
Close and reopen PowerShell, then:
```powershell
go version          # expect: go version go1.xx windows/amd64
go env GOPATH GOMODCACHE
```
Alternative: download the Windows MSI from https://go.dev/dl/. Use the **latest stable** release.

Optional editor: **VS Code** + the *Go* extension (it installs `gopls`, `dlv`).

---

## 2. sing-box (already planned)

Follow [../learning-path/01-download-and-read-docs.md](../learning-path/01-download-and-read-docs.md) to download **v1.14.10** (it puts it in `learning-path\bin\`). Then copy it to the app folder:
```powershell
New-Item -ItemType Directory -Force D:\Vvpn\VvpnVPN\bin | Out-Null
Copy-Item D:\Vvpn\learning-path\bin\sing-box.exe D:\Vvpn\VvpnVPN\bin\ -Force
```
```powershell
D:\Vvpn\VvpnVPN\bin\sing-box.exe version
```
✔ Expected: `sing-box version 1.14.10`. 📝 **Look at the "Tags" line.** It must include `with_gvisor` (needed for the WireGuard endpoint's user-mode stack) and `with_clash_api` (used for stats). If one is missing, download the official `windows-amd64` build again from GitHub, not a legacy or third-party one.

---

## 3. Get `wgcf` (WARP account tool)

`wgcf` is an open-source CLI that registers a free WARP account and produces a WireGuard profile.
1. Open https://github.com/ViRb3/wgcf/releases
2. Download the `wgcf_<version>_windows_amd64.exe` asset.
3. Save it as `D:\Vvpn\VvpnVPN\bin\wgcf.exe` (`bin\` is git-ignored).

```powershell
# (download the exe from the releases page into D:\Vvpn\VvpnVPN\bin\, renamed to wgcf.exe)
D:\Vvpn\VvpnVPN\bin\wgcf.exe --help
```
> Verify the file hash against the release page if one is provided. Only download from the official repo.

---

## 4. Initialise the Repo

The folder is already a Git repo linked to GitHub. Add to `.gitignore` (some lines may already exist):
```gitignore
# Vvpn runtime and secrets
VvpnVPN/bin/
VvpnVPN/data/
data/
*.exe
learning-path/bin/
wgcf-account.toml
wgcf-profile.conf
*.secret.json
*.log
```
> ⚠️ `data/` will contain your **WARP private key**. It must **never** be committed or shared.

(Go module setup happens in milestone M0 of [04-build-milestones.md](04-build-milestones.md).)

---

## 5. Create the WARP Account

```powershell
cd D:\Vvpn\VvpnVPN\data\warp         # create it first: New-Item -ItemType Directory -Force D:\Vvpn\VvpnVPN\data\warp
..\..\bin\wgcf.exe register --accept-tos    # creates wgcf-account.toml
..\..\bin\wgcf.exe generate                 # creates wgcf-profile.conf
```
You now have:
- `wgcf-account.toml`: account ID and token (**secret**)
- `wgcf-profile.conf`: the WireGuard profile

Open `wgcf-profile.conf`. It looks like this (values differ):
```ini
[Interface]
PrivateKey = <your private key>
Address = 172.16.0.2/32, 2606:4700:110:xxxx::/128
DNS = 1.1.1.1
MTU = 1280

[Peer]
PublicKey = bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=
AllowedIPs = 0.0.0.0/0, ::/0
Endpoint = engage.cloudflareclient.com:2408
```
Take note of: **PrivateKey**, the two **Address** values, **PublicKey**, and the **Endpoint**.

---

## 6. Get the `reserved` Bytes

Cloudflare's WARP servers may require 3 "reserved" bytes in the WireGuard packet header (they come from your account's *client ID*). Some setups work without them, and some silently fail without them. **Get them to be safe.**

1. From `wgcf-account.toml`, copy `device_id` and `access_token`.
2. Call the Cloudflare API (PowerShell, use `curl.exe`):
```powershell
$id    = "<device_id>"
$token = "<access_token>"
curl.exe -s -H "Authorization: Bearer $token" "https://api.cloudflareclient.com/v0a2158/reg/$id"
```
3. In the JSON reply look for `config.client_id` (a short base64 string, for example `AbCd`).
4. Convert it to 3 numbers:
```powershell
$b = [Convert]::FromBase64String("<client_id>")
$b -join ","     # for example 123,45,67
```
📝 Save the three numbers. They go in the `reserved` field below.

> ⚠️ I could not verify this exact API URL/response here. If the call fails, search for "wgcf reserved client_id" for the current method, and try the config **without** `reserved` first: if the handshake works (§8), you don't need it.

---

## 7. Hand-Made sing-box Config

Create `D:\Vvpn\VvpnVPN\data\runtime\manual-warp.json` (the folder is git-ignored):
```json
{
  "log": { "level": "info", "timestamp": true },
  "dns": {
    "servers": [
      { "type": "https", "tag": "dns-cf", "server": "1.1.1.1", "detour": "warp" }
    ],
    "final": "dns-cf",
    "strategy": "prefer_ipv4"
  },
  "inbounds": [
    { "type": "mixed", "tag": "in-warp", "listen": "127.0.0.1", "listen_port": 2081 }
  ],
  "endpoints": [
    {
      "type": "wireguard",
      "tag": "warp",
      "address": ["172.16.0.2/32"],
      "private_key": "PASTE_PRIVATE_KEY",
      "mtu": 1280,
      "peers": [
        {
          "address": "162.159.192.1",
          "port": 2408,
          "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
          "allowed_ips": ["0.0.0.0/0"],
          "reserved": [0, 0, 0]
        }
      ]
    }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" }
  ],
  "route": {
    "rules": [
      { "inbound": ["in-warp"], "outbound": "warp" },
      { "action": "reject" }
    ]
  },
  "experimental": {
    "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "dev-secret" }
  }
}
```
**Fill in:**
- `private_key`: from the profile.
- `address`: your IPv4 `Address` (keep only the IPv4 `/32` for the first test).
- `public_key`: from the profile (Cloudflare's key, usually the same as above).
- `peers.address`: an IP for `engage.cloudflareclient.com`. `162.159.192.1` is commonly used; confirm with `nslookup engage.cloudflareclient.com` and use a returned IPv4 if it differs.
- `reserved`: the 3 numbers from §6 (or `[0,0,0]` as a first try).

Validate, then run:
```powershell
cd D:\Vvpn\VvpnVPN\data\runtime
D:\Vvpn\VvpnVPN\bin\sing-box.exe check -c manual-warp.json
D:\Vvpn\VvpnVPN\bin\sing-box.exe run   -c manual-warp.json
```
> If `check` reports an unknown or invalid field, **read the message**, compare with https://sing-box.sagernet.org/configuration/endpoint/wireguard/ and the DNS pages, and fix it. 📝 **Write down every correction.** The Go config generator must produce the corrected version.
> If routing straight to the endpoint tag `warp` is rejected, add an outbound `{ "type": "direct", "tag": "warp-out", "detour": "warp" }` and route to `warp-out` instead.

---

## 8. Prove It With Chrome

In a second PowerShell window:

**Quick check with curl (through the tunnel):**
```powershell
curl.exe -x socks5h://127.0.0.1:2081 https://www.cloudflare.com/cdn-cgi/trace
curl.exe https://www.cloudflare.com/cdn-cgi/trace
```
Compare. ✔ The first shows **`warp=on`** (and Cloudflare's `ip`/`loc`/`colo`), and the second shows **`warp=off`** with your real IP.

**Two Chrome windows side by side:**
```powershell
$chrome = "C:\Program Files\Google\Chrome\Application\chrome.exe"
New-Item -ItemType Directory -Force D:\Vvpn\VvpnVPN\data\profiles\warp, D:\Vvpn\VvpnVPN\data\profiles\direct | Out-Null

& $chrome --user-data-dir="D:\Vvpn\VvpnVPN\data\profiles\warp" `
  --proxy-server="socks5://127.0.0.1:2081" `
  --force-webrtc-ip-handling-policy=disable_non_proxied_udp `
  --no-first-run --no-default-browser-check --new-window https://www.cloudflare.com/cdn-cgi/trace

& $chrome --user-data-dir="D:\Vvpn\VvpnVPN\data\profiles\direct" `
  --no-first-run --no-default-browser-check --new-window https://www.cloudflare.com/cdn-cgi/trace
```
✔ **Pass:** the WARP window shows `warp=on`; the Direct window shows `warp=off`, at the same time.

**Fail-closed test:** stop sing-box (Ctrl + C), then reload the WARP window. ✔ Pass: Chrome shows a **proxy connection error** (`ERR_PROXY_CONNECTION_FAILED`), not a normal page.

---

## 9. Leak Checks

In the **WARP** window:
- https://dnsleaktest.com (extended test): should show **no resolver from your ISP**.
- https://browserleaks.com/webrtc: should not show your real local or public IP.
- https://browserleaks.com/ip: IP is Cloudflare's, not yours.

In the **Direct** window, the same sites should show your normal ISP.

📝 If a leak appears, note it in [../OPEN_PROBLEMS.md](../OPEN_PROBLEMS.md) (P18) before coding.

---

## 10. Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `sing-box check` says unknown field | Config format mismatch for 1.14.10 | Fix per message and docs, and record the correction |
| `check` passes but no traffic (curl hangs, log shows handshake timeouts) | Wrong `reserved`, blocked UDP 2408, wrong key | Re-check §6 values. Try peer ports `500`, `1701` or `4500`. Try another network (phone hotspot) |
| `curl` works but `warp=off` | Request not going through the proxy | Use `socks5h://` (with the `h`) and the right port |
| Port 2081 or 9090 already in use | Another program | `netstat -ano \| findstr :2081`, change port |
| Chrome ignores the proxy | Profile dir already open in another Chrome | Use a **new** `--user-data-dir`, or close all Chrome windows on that profile |
| Defender removes `sing-box.exe` | Heuristic false positive | Folder exclusion for `VvpnVPN\bin` |
| `wgcf register` fails | Rate limit or network block | Wait and retry, or try a different network |

---

## 11. When You're Done

Keep these three things for the build phase:
1. The **working `manual-warp.json`** (the Go generator must reproduce it).
2. The exact corrections you made to the config.
3. Your WARP values, stored in `D:\Vvpn\VvpnVPN\data\warp\` (never committed).

➡ Next: [04-build-milestones.md](04-build-milestones.md), starting at **M0**.
