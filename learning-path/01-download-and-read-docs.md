# Learning Path, Step 1: Download the Pinned Release & Read the Configuration Docs

> Learning path from [DISCUSSIONS.md §16.5](../DISCUSSIONS.md#165-learning-path-for-sing-box-before-any-coding).
> Full install/setup reference: [SINGBOX_SETUP.md](../SINGBOX_SETUP.md).
> **Scope of this step:** download one fixed version of sing-box and **read** the four core parts of the config docs. No configs are written or run yet.

**Time needed:** about 1.5–2 hours (10 min download, the rest reading)
**Cost:** \$0
**Admin rights:** not needed for this step

---

## 1. Version Suggestion (Pinning)

Release status checked on **2026-12-23** from https://github.com/SagerNet/sing-box/releases:

| Version | Type | Released | Recommendation |
|---|---|---|---|
| **`v1.14.10`** | ✅ Stable (latest patch of the 1.14 line) | 2026-12-18 | ⭐ **Pin this one.** The 1.14 line has been out since Aug 2026 with 10 bug-fix releases, so it's mature and still maintained. |
| `v1.13.21` | Stable (older line) | 2026-08-30 | ❌ The older line, which no longer gets fixes. Docs online now describe 1.14+. |
| `v1.15.0-beta.x` / `alpha.x` | ⚠️ Pre-release | Dec 2026 | ❌ Not for learning. Fields may change, and the docs may describe features you don't have. |

### Why pin a version?
- sing-box **changes its config format between minor versions** (1.11 → 1.12 → 1.13 …). An example written for one version may fail on another with `unknown field` errors.
- Our future app will **generate configs for one exact version**, so we learn that version.
- **Rule for this project:** stay on `1.14.x`. Upgrading patch versions (1.14.10 → 1.14.11) is fine. Moving to `1.15.x` is a **conscious decision** recorded in the decision log after reading its *Migration* notes.

> ✍️ After downloading, add a row to the DISCUSSIONS.md decision log:
> `| 9 | <date> | Pin sing-box v1.14.10 (1.14.x line) | ✅ Agreed |`

---

## 2. Download the Pinned Release

**Target file:** `sing-box-1.14.10-windows-amd64.zip`

| Asset in the release | Use it? |
|---|---|
| `sing-box-1.14.10-windows-amd64.zip` | ✅ Normal 64-bit Windows 10/11 PC |
| `sing-box-1.14.10-windows-arm64.zip` | Only for ARM laptops (Snapdragon) |
| `sing-box-1.14.10-windows-386.zip` | 32-bit Windows, not needed |
| `*-legacy-windows-7.zip` | Only for Windows 7, not needed |

> Not sure which you have? Run `$env:PROCESSOR_ARCHITECTURE`. `AMD64` means use **amd64**.

### Option A: Manual (do this the first time)
1. Open https://github.com/SagerNet/sing-box/releases/tag/v1.14.10
2. Scroll to **Assets** and click `sing-box-1.14.10-windows-amd64.zip`.
3. Create the folder `D:\Vvpn\learning-path\bin\`.
4. Extract the zip. Copy **`sing-box.exe`** (and any license/readme files) into `D:\Vvpn\learning-path\bin\`.

### Option B: PowerShell (downloads exactly v1.14.10)
```powershell
$ver  = "1.14.10"
$dest = "D:\Vvpn\learning-path\bin"
$name = "sing-box-$ver-windows-amd64.zip"
$url  = "https://github.com/SagerNet/sing-box/releases/download/v$ver/$name"
$zip  = Join-Path $env:TEMP $name

New-Item -ItemType Directory -Force -Path $dest | Out-Null
Invoke-WebRequest $url -OutFile $zip
Expand-Archive $zip -DestinationPath "$env:TEMP\sing-box-$ver" -Force
Get-ChildItem "$env:TEMP\sing-box-$ver" -Recurse -Filter sing-box.exe | Copy-Item -Destination $dest -Force
```

### Verify the download (good security habit)
GitHub shows a **SHA-256 digest** for each release asset. Compare it with your file:
```powershell
# Your file's hash
(Get-FileHash $zip -Algorithm SHA256).Hash

# The hash GitHub reports for the same asset
$rel = Invoke-RestMethod "https://api.github.com/repos/SagerNet/sing-box/releases/tags/v1.14.10"
($rel.assets | Where-Object name -eq "sing-box-1.14.10-windows-amd64.zip").digest
```
The two values must match (GitHub prefixes its value with `sha256:`). If they don't, delete the file and download again.

> Reference (from GitHub, 2026-12-23) for `sing-box-1.14.10-windows-amd64.zip`:
> `D7511909646E200C4E37CA518755D9C111D890EB41DB7314E88C92C5F8005A77`

### Confirm it runs
```powershell
D:\Vvpn\learning-path\bin\sing-box.exe version

# or, from inside the learning-path folder:
cd D:\Vvpn\learning-path
.\bin\sing-box.exe version
```
Expected: `sing-box version 1.14.10` plus a list of **Tags** (build features).
📝 **Copy the Tags line into your notes.** It tells you what this build supports (e.g. `with_quic`, `with_wireguard`, `with_clash_api`, and whether Tor is embedded). We need this information later.

> No PATH change is needed. Always run it as `.\bin\sing-box.exe` from `D:\Vvpn\learning-path`.

### Keep it out of Git
The program must **not** be committed (large, and GPL redistribution obligations). These lines go in `D:\Vvpn\.gitignore`:
```gitignore
learning-path/bin/
learning-path/configs/private/
*.secret.json
cache.db
*.log
```

> If Windows Defender flags the unsigned exe, add an exclusion for the `D:\Vvpn\learning-path\bin` folder only.

---

## 3. Read the Configuration Docs

📖 **Docs home:** https://sing-box.sagernet.org/configuration/

> ⚠️ The website always shows the **latest stable** docs. If a page shows a field marked "*Since sing-box 1.15.0*", it is **not** in our pinned 1.14.10. Look for these version badges as you read.

### 3.0 Overall shape (about 10 min)
**Page:** https://sing-box.sagernet.org/configuration/

Understand that a config is one JSON object with top-level blocks:
```jsonc
{
  "log": {},          // logging
  "dns": {},          // DNS servers + DNS rules
  "inbounds": [],     // how traffic ENTERS sing-box
  "outbounds": [],    // how traffic LEAVES sing-box
  "endpoints": [],    // two-way tunnels like WireGuard
  "route": {},        // rules deciding inbound → outbound
  "experimental": {}  // Clash API, cache file
}
```
Mental model: **inbound → route → outbound** (DNS is a helper used along the way).

---

### 3.1 Inbound (about 20 min)
**Pages:**
- Overview: https://sing-box.sagernet.org/configuration/inbound/
- **TUN** ⭐: https://sing-box.sagernet.org/configuration/inbound/tun/
- **Mixed**: https://sing-box.sagernet.org/configuration/inbound/mixed/
- Shared listen fields: https://sing-box.sagernet.org/configuration/shared/listen/

**Focus on:**
- `type` and `tag` (every inbound has them)
- **TUN:** `address`, `auto_route`, `strict_route`, `stack`, `mtu`, `route_address` / `route_exclude_address`
- **Mixed:** `listen`, `listen_port`

**Skip for now:** server-side protocol inbounds (vmess, trojan, hysteria…).

**Answer in your notes:**
1. What is the difference between a `mixed` inbound and a `tun` inbound?
2. What does `auto_route` do? What does `strict_route` add on top?
3. What are the three `stack` options, and which is the default?

---

### 3.2 Outbound (+ Endpoint) (about 25 min)
**Pages:**
- Overview: https://sing-box.sagernet.org/configuration/outbound/
- **Direct**: https://sing-box.sagernet.org/configuration/outbound/direct/
- **Selector** ⭐: https://sing-box.sagernet.org/configuration/outbound/selector/
- **URLTest**: https://sing-box.sagernet.org/configuration/outbound/urltest/
- **Tor**: https://sing-box.sagernet.org/configuration/outbound/tor/
- Endpoint overview: https://sing-box.sagernet.org/configuration/endpoint/
- **WireGuard endpoint** ⭐: https://sing-box.sagernet.org/configuration/endpoint/wireguard/
- Dial fields (shared): https://sing-box.sagernet.org/configuration/shared/dial/

**Focus on:**
- `direct`: the "normal internet" exit
- `selector`: `outbounds` list, `default`, `interrupt_exist_connections` (this is our **timed rotation** building block)
- `urltest`: how it auto-picks by latency (and why that is **not** timed rotation)
- `tor`: `executable_path`, `torrc` (where `ExitNodes` goes)
- WireGuard endpoint: `address`, `private_key`, `peers` (`address`, `port`, `public_key`, `allowed_ips`)
- Dial fields: `detour`, `bind_interface`, `domain_resolver`

**Answer in your notes:**
1. Why is WireGuard an **endpoint** and not an outbound in recent versions?
2. How would you switch a `selector` to a different server *without restarting*? (Hint: Clash API.)
3. What does `detour` mean, and why could it be useful (e.g. WireGuard over Tor)?

---

### 3.3 Route (about 30 min, the most important part for Vvpn)
**Pages:**
- Overview: https://sing-box.sagernet.org/configuration/route/
- **Route Rule** ⭐: https://sing-box.sagernet.org/configuration/route/rule/
- **Rule Action** ⭐: https://sing-box.sagernet.org/configuration/route/rule_action/
- Rule-set: https://sing-box.sagernet.org/configuration/rule-set/

**Focus on:**
- `rules` are checked **top to bottom, and the first match wins**
- `final`: where unmatched traffic goes (our **Include vs. Exclude mode switch**)
- `auto_detect_interface`, `default_domain_resolver`
- Rule matchers: **`process_name`**, **`process_path`**, `process_path_regex`, `ip_is_private`, `domain_suffix`, `ip_cidr`, `protocol`, `network`
- Rule actions: `route` (send to outbound), `reject`, **`sniff`**, **`hijack-dns`**, `resolve`
- How multiple matchers combine inside one rule (read the matching-logic note on the Route Rule page)

**Answer in your notes:**
1. Write (on paper) a rule that sends `chrome.exe` to an outbound tagged `SG`.
2. What should `final` be in **Include mode**? In **Exclude mode**?
3. Why do we add a `sniff` action near the top of the rules?
4. Which platforms support `process_name`? (Confirm Windows is listed.)

---

### 3.4 DNS (about 25 min, the trickiest part)
**Pages:**
- Overview: https://sing-box.sagernet.org/configuration/dns/
- **DNS Server** ⭐: https://sing-box.sagernet.org/configuration/dns/server/
- DNS Rule: https://sing-box.sagernet.org/configuration/dns/rule/
- DNS Rule Action: https://sing-box.sagernet.org/configuration/dns/rule_action/
- **FakeIP server**: https://sing-box.sagernet.org/configuration/dns/server/fakeip/

**Focus on:**
- Server types: `local`, `udp`, `tcp`, `tls`, `https`, `fakeip`
- Each server's `detour` (resolve **through** a specific outbound, e.g. the SG tunnel)
- `final` DNS server, and DNS rules choosing a server per domain
- What FakeIP is and why it helps per-app DNS (see DISCUSSIONS §5)

**Answer in your notes:**
1. On Windows, why might Chrome's DNS lookups **not** match a `process_name: chrome.exe` rule?
2. How does FakeIP + `hijack-dns` help Chrome's domains resolve in the right country?
3. What is the risk of DNS going out through your normal ISP while the app's traffic goes through a VPN?

---

### 3.5 Bonus Pages (skim only, about 10 min)
- **Migration** (how configs changed between versions): https://sing-box.sagernet.org/migration/
- **Changelog** (find the 1.14.x entries): https://sing-box.sagernet.org/changelog/
- **Clash API** (our future control channel): https://sing-box.sagernet.org/configuration/experimental/clash-api/

---

## 4. Notes Template

Create `learning-path/notes/01-notes.md` (your own words, useful for revision):
```markdown
# Step 1 Notes
- Installed version: 1.14.10
- Build tags: <paste from `sing-box version`>
- SHA-256 verified: yes/no

## Inbound
## Outbound / Endpoint
## Route
## DNS
## Open questions / things I didn't understand
```

---

## 5. Step 1 Checklist ✅

- [ ] Decided on and recorded the pinned version (**v1.14.10**) in the DISCUSSIONS.md decision log
- [ ] Downloaded `sing-box-1.14.10-windows-amd64.zip` from the official releases page
- [ ] SHA-256 hash verified
- [ ] `sing-box.exe` is in `D:\Vvpn\learning-path\bin\`, and `.\bin\sing-box.exe version` prints 1.14.10
- [ ] `learning-path/bin/` is listed in `.gitignore`
- [ ] Build **Tags** copied into notes
- [ ] Read: config overview
- [ ] Read: Inbound (TUN, Mixed) and answered 3 questions
- [ ] Read: Outbound + WireGuard endpoint and answered 3 questions
- [ ] Read: Route (Rule + Rule Action) and answered 4 questions
- [ ] Read: DNS (Server, FakeIP) and answered 3 questions
- [ ] Skimmed the Migration / Changelog / Clash API pages

**Next step:** Step 2, the first config (`mixed` inbound + `direct` outbound). Not written yet; it will come in a separate file.
