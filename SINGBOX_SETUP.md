# sing-box: Initial Installation & Setup (Windows)

> Part of the **Vvpn** learning project. See [DISCUSSIONS.md](DISCUSSIONS.md) for the overall plan.
> Goal of this guide: install sing-box by hand, understand the basics, and prove that **per-app routing works**, all at **zero cost** and **before writing any app code**.

---

## 0. What You Need

| Item | Why | Cost |
|---|---|---|
| Windows 10/11 **x64** | sing-box `windows-amd64` build | — |
| **Administrator** rights | Needed later for TUN mode (whole-PC capture) | — |
| PowerShell (built-in) | Run commands | Free |
| A text editor with JSON support (**VS Code** recommended) | Edit configs | Free |
| Two browsers (e.g. **Firefox + Edge/Chrome**) | Test different routes per app | Free |
| `curl.exe` (built into Windows 10+) | Test connections | Free |

> ⚠️ **PowerShell 5.1 note:** `curl` is an alias for `Invoke-WebRequest`. Always type **`curl.exe`** in this guide.

---

## 1. Folder Layout

Keep the **binary** outside the repo and the **configs** inside the repo (without secrets).

```
C:\Tools\sing-box\            ← sing-box.exe lives here (not in git)
D:\Vvpn\lab\                  ← our learning configs (in git)
   ├─ 01-mixed-direct.json
   ├─ 02-clash-api.json
   ├─ 03-tun-per-app.json
   └─ private\                ← configs with keys/passwords (NEVER commit)
```

Add this to `.gitignore` before you put real server keys anywhere:
```gitignore
lab/private/
*.secret.json
cache.db
```

---

## 2. Download sing-box

### Option A: Manual (recommended the first time, so you see what you get)
1. Open https://github.com/SagerNet/sing-box/releases
2. Pick the **latest stable** release (not marked *Pre-release*).
3. Under **Assets**, download `sing-box-<version>-windows-amd64.zip`.
   - `windows-amd64`: normal 64-bit PC ✅
   - `windows-arm64`: only for ARM laptops
   - `windows-386`: 32-bit (not needed)
   - `-legacy-*` builds: for old Windows 7 systems only
4. Extract it. Move `sing-box.exe` into `C:\Tools\sing-box\`.

### Option B: PowerShell script (downloads the latest stable)
```powershell
$dest = "C:\Tools\sing-box"
New-Item -ItemType Directory -Force -Path $dest | Out-Null

$rel   = Invoke-RestMethod "https://api.github.com/repos/SagerNet/sing-box/releases/latest"
$asset = $rel.assets | Where-Object { $_.name -match "windows-amd64\.zip$" -and $_.name -notmatch "legacy" } | Select-Object -First 1
"Latest: $($rel.tag_name)  ->  $($asset.name)"

$zip = Join-Path $env:TEMP $asset.name
Invoke-WebRequest $asset.browser_download_url -OutFile $zip
Expand-Archive $zip -DestinationPath $env:TEMP\sing-box-extract -Force
Get-ChildItem $env:TEMP\sing-box-extract -Recurse -Filter sing-box.exe | Copy-Item -Destination $dest -Force
```

### Option C: winget
```powershell
winget search sing-box        # confirm the package ID first
winget install <PackageId>
```
> Prefer A or B while learning: you control the exact version and location.

> ℹ️ **Latest stable when this guide was written (2026-12-22): `v1.14.10`**, file `sing-box-1.14.10-windows-amd64.zip`.

> 📌 **Pin the version.** Write the version you installed into the DISCUSSIONS.md decision log. The config format changes between versions, and every example here assumes **1.12 or newer** (the new DNS server format, WireGuard under `endpoints`).

---

## 3. Add to PATH & Verify

```powershell
# Add C:\Tools\sing-box to your *user* PATH (permanent)
$p = [Environment]::GetEnvironmentVariable("Path", "User")
if ($p -notlike "*C:\Tools\sing-box*") {
  [Environment]::SetEnvironmentVariable("Path", "$p;C:\Tools\sing-box", "User")
}
```
**Close and reopen PowerShell**, then:
```powershell
sing-box version
sing-box help
```
Expected output: a version line (e.g. `sing-box version 1.x.y`) plus build tags. ✅ Installed.

> 🛡️ If Windows Defender or SmartScreen complains, it's because the exe is unsigned. Only download from the official GitHub releases page.

---

## 4. Exercise 1: First Config (Local Proxy, No Admin)

**Concept:** inbound `mixed` (a local SOCKS5+HTTP proxy on port 2080) → outbound `direct`. Nothing is hidden yet. You're just watching traffic flow through sing-box.

Create `D:\Vvpn\lab\01-mixed-direct.json`:
```json
{
  "log": { "level": "info", "timestamp": true },
  "inbounds": [
    { "type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 2080 }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" }
  ],
  "route": { "final": "direct" }
}
```

Validate, then run:
```powershell
cd D:\Vvpn\lab
sing-box check  -c 01-mixed-direct.json      # no output = valid
sing-box format -c 01-mixed-direct.json -w   # optional: tidy formatting
sing-box run    -c 01-mixed-direct.json
```

**Test in a second PowerShell window:**
```powershell
curl.exe -x socks5h://127.0.0.1:2080 https://ipinfo.io/json
curl.exe -x http://127.0.0.1:2080   https://ipinfo.io/json
```
- You should see your normal IP/country (it's `direct`).
- In the **sing-box window**, log lines appear for each connection. 🎉 You're routing through sing-box.

**Firefox test (optional):** Settings → Network Settings → *Manual proxy* → SOCKS Host `127.0.0.1`, Port `2080`, SOCKS v5, ✅ *Proxy DNS when using SOCKS v5*. Browse, and watch the logs.
(Undo this afterwards.)

Stop sing-box with **Ctrl + C**.

> 🔥 If a Windows Firewall prompt appears, allow **Private networks** only. We listen on `127.0.0.1` only, so nothing is exposed.

---

## 5. Exercise 2: Enable the Clash API (Control Interface)

**Concept:** this local HTTP API is how our future app will talk to sing-box (switch servers, read connections and traffic).

Create `D:\Vvpn\lab\02-clash-api.json`:
```json
{
  "log": { "level": "info", "timestamp": true },
  "inbounds": [
    { "type": "mixed", "tag": "mixed-in", "listen": "127.0.0.1", "listen_port": 2080 }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" },
    { "type": "direct", "tag": "direct-2" },
    { "type": "selector", "tag": "PICK", "outbounds": ["direct", "direct-2"], "default": "direct" }
  ],
  "route": { "final": "PICK" },
  "experimental": {
    "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "change-me" }
  }
}
```
> `direct-2` is a dummy second exit, so we can practise **switching a selector** with no real servers.

Run it, then in another window:
```powershell
$h = @{ Authorization = "Bearer change-me" }

Invoke-RestMethod http://127.0.0.1:9090/version     -Headers $h
Invoke-RestMethod http://127.0.0.1:9090/proxies/PICK -Headers $h        # shows "now": "direct"

# Switch the selector live (this is how "timed rotation" will work)
Invoke-RestMethod http://127.0.0.1:9090/proxies/PICK -Method Put -Headers $h `
  -ContentType "application/json" -Body '{"name":"direct-2"}'
Invoke-RestMethod http://127.0.0.1:9090/proxies/PICK -Headers $h        # now: "direct-2"

# Live connections (shows the process that opened each one, once TUN is used)
curl.exe -x socks5h://127.0.0.1:2080 https://example.com -o NUL
(Invoke-RestMethod http://127.0.0.1:9090/connections -Headers $h).connections | Select-Object -First 3
```
✅ You've just done a **manual server rotation without restarting**. That's the core of the timed-rotation feature.

---

## 6. Exercise 3: TUN Mode + Per-App Rule (Admin, Still Zero Servers)

**Concept:** TUN captures **all** PC traffic. We prove per-app routing **without any VPN server** by blocking one browser and letting another go direct. If sing-box can tell them apart, it can later send them to different countries.

Create `D:\Vvpn\lab\03-tun-per-app.json`:
```json
{
  "log": { "level": "info", "timestamp": true },
  "dns": {
    "servers": [
      { "type": "udp", "tag": "dns-direct", "server": "1.1.1.1" }
    ]
  },
  "inbounds": [
    {
      "type": "tun",
      "tag": "tun-in",
      "interface_name": "vvpn-tun",
      "address": ["172.19.0.1/30"],
      "auto_route": true,
      "strict_route": true,
      "stack": "mixed"
    }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" }
  ],
  "route": {
    "rules": [
      { "action": "sniff" },
      { "protocol": "dns", "action": "hijack-dns" },
      { "ip_is_private": true, "outbound": "direct" },
      { "process_name": ["msedge.exe"], "action": "reject" }
    ],
    "final": "direct",
    "auto_detect_interface": true,
    "default_domain_resolver": "dns-direct"
  },
  "experimental": {
    "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "change-me" }
  }
}
```
> Change `msedge.exe` to `chrome.exe` if you prefer. To find a process's exe name: Task Manager → Details tab.

**Run as Administrator:**
1. Start menu → right-click **PowerShell** → *Run as administrator*.
2. Then:
```powershell
cd D:\Vvpn\lab
sing-box check -c 03-tun-per-app.json
sing-box run   -c 03-tun-per-app.json
```

**Test:**
- **Edge:** pages fail to load ❌ (blocked by the process rule).
- **Firefox/Chrome:** works normally ✅.
- The log shows lines mentioning `process` / the exe name.
- `ipconfig` shows the new **vvpn-tun** adapter while running.

**Stop:** Ctrl + C. The adapter and routes are removed automatically.

✅ Per-app detection is proven. Later, `"action": "reject"` becomes `"outbound": "SG"`.

---

## 7. What's Next (Free Real Exits)

Once Exercises 1–3 work, continue with the learning path in DISCUSSIONS.md §16.5:

| Next exercise | Needs | Notes |
|---|---|---|
| WireGuard endpoint (WARP or Proton free) | A free WireGuard config | Store it in `lab/private/` only |
| Two countries at once | Tor outbound with `ExitNodes {sg}` / `{us}` | Needs `tor.exe` (Tor Expert Bundle, free) or a sing-box build with embedded Tor. **Check your build tags in `sing-box version`.** |
| DNS leak test | FakeIP + hijack-dns | dnsleaktest.com from each browser |

---

## 8. Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `sing-box` is not recognized | PATH not reloaded | Reopen PowerShell, or run `C:\Tools\sing-box\sing-box.exe` directly |
| `unknown field ...` / `legacy ... deprecated` / `decode config` error | Config written for a different version | Check `sing-box version`. Compare against docs at https://sing-box.sagernet.org (see the *Migration* page) |
| `bind: Only one usage of each socket address` | Port 2080 or 9090 already in use | `netstat -ano \| findstr :2080`, then change the port or stop the other program |
| TUN: `access is denied` / failed to create adapter | Not running as admin | Use an **Administrator** PowerShell |
| No internet after sing-box crashed | Routes left behind | Run sing-box again and stop it with Ctrl + C, or disable/enable the network adapter, or reboot |
| Everything is slow or broken in TUN mode | DNS loop or missing resolver | Keep `auto_detect_interface: true` and a direct DNS server (`1.1.1.1`) as in the example |
| Antivirus deletes `sing-box.exe` | Heuristic false positive | Re-download from official releases, then add a folder exclusion for `C:\Tools\sing-box` |
| Another VPN is running | Route conflicts | Disconnect other VPNs while testing |

**Logs in more detail:** set `"level": "debug"` in the `log` section.
**Save logs to a file:** add `"output": "sing-box.log"` in the `log` section.

---

## 9. Uninstall / Clean Up

```powershell
Remove-Item -Recurse -Force C:\Tools\sing-box
# Remove the PATH entry
$p = [Environment]::GetEnvironmentVariable("Path", "User")
[Environment]::SetEnvironmentVariable("Path", ($p -replace ';?C:\\Tools\\sing-box', ''), "User")
```
Also delete any `cache.db` files created in your lab folder.

---

## 10. Setup Checklist

- [ ] Downloaded the official `windows-amd64` release
- [ ] `sing-box version` works from any PowerShell (PATH set)
- [ ] Version recorded in DISCUSSIONS.md (pinned)
- [ ] `.gitignore` excludes `lab/private/`, `*.secret.json`, `cache.db`
- [ ] Exercise 1: traffic visible through the local proxy (port 2080)
- [ ] Exercise 2: Clash API answers, and the selector switches live
- [ ] Exercise 3: TUN works, and one browser is blocked by `process_name` while the other works
