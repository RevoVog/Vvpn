# Vvpn: Discussions & Planning Notes

> Status: **PLANNING. Nothing gets built until the plan is final.**
> **Hard constraint: ZERO COST.** Free tool, mainly for personal use. No paid servers, no paid code signing, no paid services.
> See [§16 sing-box Deep Dive](#16-sing-box-deep-dive) for core details.
> This file is the running log for decisions, open questions and things to learn.

---

## 1. The Idea (Summary)

A free Windows desktop VPN manager that:

1. **Connects to several countries at once** (for example Singapore, USA and Germany tunnels all active together).
2. **Routes each app separately**: you pick an `.exe` from a list and give it a location.
   - `chrome.exe` goes through Singapore
   - `game.exe` goes through the USA
3. **Has two routing modes**
   - **Include mode (allow-list):** only the apps you pick use a VPN. Everything else uses your normal internet.
   - **Exclude mode ("all except"):** every app uses a default VPN location, except the apps you pick, which stay on your normal internet.
4. **Changes servers on a schedule** (for example, a new server or country every N minutes).

**Planned approach:** build our own GUI and rule generator on top of **sing-box**, which does the low-level packet work.

---

## 2. Feasibility Verdict

**Short answer: yes, this is feasible, and the sing-box approach is the right call.**

| Requirement | Possible with sing-box? | How |
|---|---|---|
| Capture all PC traffic | ✅ | `tun` inbound (uses the **Wintun** driver, which is already signed) |
| Identify which app sent a packet | ✅ | Route rules `process_name` / `process_path` (Windows only looks up the connection owner) |
| Several countries at the same time | ✅ | Several outbounds/endpoints active together, each with a unique `tag` |
| Per-app location | ✅ | Rule `{ process_name: [...] } → outbound: "sg-1"` |
| Include mode | ✅ | `route.final = "direct"` |
| Exclude mode | ✅ | `route.final = "<default-vpn>"` + rule `{ process_name: [...] } → "direct"` |
| Scheduled server change | ✅ (our app's job) | `selector` outbound + Clash API (`PUT /proxies/{selector}`), switched at runtime without a restart |
| Kill switch / leak protection | ✅ (needs care) | `strict_route`, DNS hijack, IPv6 handling |

The hard part is **not** the routing engine. The real challenges are:
1. **Where the servers come from** (the "free" problem) → §4
2. **DNS and leak correctness** → §5
3. **Windows edge cases** (privileges, helper processes, UWP apps) → §6
4. **A clean architecture** (elevated service plus a normal GUI) → §7

---

## 3. How It Works (Mental Model)

```
 ┌─────────────┐   packets   ┌──────────────── sing-box ────────────────┐
 │ chrome.exe  │────────┐    │                                          │
 │ game.exe    │────────┼──▶ │  TUN inbound ──▶ Router (rules)          │
 │ discord.exe │────────┘    │                    │                     │
 └─────────────┘   (Wintun)  │    process_name=chrome  ──▶ [sg-1]  WG   │──▶ Singapore
                             │    process_name=game    ──▶ [us-1]  WG   │──▶ USA
                             │    process_name=discord ──▶ [direct]     │──▶ Your ISP
                             │    final                ──▶ [direct | default-vpn]
                             └──────────────────────────────────────────┘
                                         ▲
                                         │ JSON config + Clash API (HTTP)
                             ┌───────────┴───────────┐
                             │   Our App (GUI + Svc) │
                             └───────────────────────┘
```

**Example config sketch (concept only, real schema depends on the sing-box version we pin):**

```jsonc
{
  "inbounds": [{ "type": "tun", "tag": "tun-in", "auto_route": true, "strict_route": true,
                 "address": ["172.19.0.1/30"], "stack": "mixed" }],
  "endpoints": [
    { "type": "wireguard", "tag": "sg-1", /* keys, peer, address */ },
    { "type": "wireguard", "tag": "us-1", /* ... */ }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" },
    { "type": "selector", "tag": "SG", "outbounds": ["sg-1", "sg-2"] }  // rotation target
  ],
  "route": {
    "rules": [
      { "process_name": ["chrome.exe"], "outbound": "SG" },
      { "process_name": ["game.exe"],   "outbound": "us-1" }
    ],
    "final": "direct",            // Include mode. Exclude mode = a VPN tag
    "auto_detect_interface": true
  },
  "experimental": { "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "..." } }
}
```

> 📚 **Learning note:** The sing-box config schema has changed between versions (WireGuard moved from `outbounds` to `endpoints`, and the DNS format changed). **We must pin one sing-box version** and generate configs for that version only.

---

## 4. ⚠️ The Biggest Question: Where Do the Servers Come From?

"Free app" and "free VPN servers" are two separate things. sing-box is only a client. It needs real servers to connect to.

| Source | Countries | Cost | Works with sing-box? | Notes |
|---|---|---|---|---|
| **Bring Your Own Config (BYOC)**: user imports WireGuard `.conf` files or share links (vless://, ss://, trojan://, hy2://) | Any | User's choice | ✅ | Easiest, cleanest and legal. Recommended for v1. |
| Commercial VPN WireGuard configs (Mullvad, Proton, IVPN, Surfshark…) | Many | Paid (Proton has a limited free tier) | ✅ | Each simultaneous tunnel usually needs its **own key/device slot**. Providers limit devices. |
| Self-hosted VPS (WireGuard / sing-box server on Oracle Free Tier, cheap VPS) | Where you rent | Free to cheap | ✅ | Great learning project. One VPS per country. |
| Cloudflare WARP | Can't choose a country | Free | ✅ (WireGuard) | Useful as a "privacy" exit, not as a location changer |
| VPN Gate (volunteer servers) | Many | Free | ❌ **mostly OpenVPN/SoftEther, and sing-box does NOT support OpenVPN** | Would need a separate engine |
| Public "free proxy" lists | Many | Free | ✅ | 🚩 Unsafe (logging, MITM), unreliable. Avoid or show a loud warning. |

**Recommendation:** v1 = **BYOC** (import WireGuard configs and proxy share links / subscription URLs). The app stays free and provider-neutral. Built-in providers can come later.

### 4.1 Zero-Cost Server Options (added 2026-12-13)

Because the tool must cost **\$0**, these are the realistic sources:

| Source | Country choice | Speed | UDP | Effort | Verdict |
|---|---|---|---|---|---|
| **Tor** (sing-box `tor` outbound + `ExitNodes {sg}`) | ✅ Many countries, chosen per outbound | 🐢 Slow | ❌ TCP only | Low | ⭐ **Best free multi-country option for testing.** Some sites block Tor or show captchas. |
| **Proton VPN free tier** (WireGuard config download) | ⚠️ A few countries, limited choice, device limit | Good | ✅ | Low | One tunnel at a time on free, so it doesn't cover "many countries at once". Check current limits. |
| **Cloudflare WARP** (free WireGuard) | ❌ Exits near you | Fast | ✅ | Low | A privacy or "different IP" exit, not a location changer |
| **Cloud "always free" VMs** (Oracle Cloud Always Free, Google Cloud e2-micro) running a sing-box/WireGuard server | ⚠️ Usually **one region per account** (Oracle home region, GCP US-only free regions) | Good | ✅ | Medium–High (sign-up needs a card for verification) | Great learning, gives 1–2 real countries |
| Free proxy/VLESS subscriptions from public lists | ✅ Many | Varies | Varies | Low | 🚩 Unknown operators, can log or MITM. **Only for non-sensitive apps.** |
| Self-hosted on your own home PC/router | Only your own country | — | ✅ | Medium | Useful only as a "home" exit when travelling |

**Zero-cost conclusion:**
- The **app** can be fully free (sing-box is free, and Go/C#/.NET tools are free).
- **Fast, private, many-country servers at \$0 don't really exist.** Realistic free mix: **Tor exits (many countries, slow) + WARP (fast, local) + Proton free (1 tunnel) + 1–2 free cloud VMs**.
- The app should stay **server-agnostic**, so you can plug in better servers later without code changes.

**Consequence for "timely server changing":** rotation only works across servers the user has imported. So we need a **server pool per country** (for example, the "SG" group contains sg-1, sg-2, sg-3).

---

## 5. DNS & Leaks (Critical, Easy to Get Wrong)

1. **Windows DNS owner problem:** most apps don't send DNS themselves. The **DNS Client service (`svchost.exe`/Dnscache)** does it for them. So a `process_name: chrome.exe` rule may **not** catch Chrome's DNS lookups.
   - Fix options: TUN DNS hijack (`hijack-dns` action) so sing-box resolves everything, plus **FakeIP** so the real domain lookup happens per connection on the right outbound. Or resolve through the remote outbound.
   - Must decide: *does Singapore-routed Chrome resolve DNS in Singapore?* (It should, or geo-located CDNs will give the wrong results.)
2. **IPv6 leaks:** if the tunnel is IPv4-only, IPv6 traffic must be blocked or routed.
3. **WebRTC leaks** in browsers: outside our control. Document it.
4. **Kill switch:** if a tunnel dies, should that app's traffic **block** or **fall back to direct**? (Per-rule setting? Default to block.)
5. **Browsers with "Secure DNS" (DoH)** send DNS over HTTPS from the browser process itself, which actually helps per-app routing.

---

## 6. Windows-Specific Considerations

| Topic | Issue | Plan / Question |
|---|---|---|
| **Admin rights** | TUN needs elevation | Run sing-box from a **Windows Service**. GUI runs as a normal user. |
| **Helper processes** | Apps spawn children (`chrome.exe` is fine, but Discord has `Update.exe`, games have launchers and anti-cheat) | Let the user add several exes per "app profile". Maybe match by `process_path` folder. |
| **UWP / Store apps** | Run under `WindowsApps`, odd exe names | Show them in the picker with their real exe |
| **Services / system traffic** | Windows Update and svchost traffic follow `final` | Exclude mode: these go through the VPN (expected) |
| **Existing connections** | A rule change or server rotation **drops open TCP connections** (downloads, game sessions, calls) | Rotation warning or "don't rotate while busy" option |
| **Other VPNs / Hyper-V / WSL** | Route conflicts | Detect and warn |
| **Antivirus false positives** | Unsigned exe plus a network driver plus a service looks suspicious | Code signing later. Publish source. |
| **LAN access** | Printers and NAS must stay direct | Always route private IP ranges to `direct` |
| **Game anti-cheat** | Some block or flag TUN/VPN use | Document it, and suggest excluding those games |

---

## 7. Proposed Architecture (Draft)

```
┌──────────────────┐   IPC (named pipe / gRPC)   ┌──────────────────────┐   spawns / controls  ┌────────────┐
│  GUI (user mode) │ ◀─────────────────────────▶ │  Vvpn Service (admin)│ ───────────────────▶ │ sing-box   │
│  - app picker    │                             │  - config generator  │ ◀── Clash API (HTTP)─│ core (.exe)│
│  - servers/rules │                             │  - rotation scheduler│                      └────────────┘
│  - status/stats  │                             │  - health checks     │
└──────────────────┘                             └──────────────────────┘
         │
         └── profiles stored in %ProgramData%\Vvpn (JSON / SQLite)
```

**Modules:**
1. **Server Manager:** import, parse and store WireGuard confs, share links and subscriptions. Group by country (auto-detect with GeoIP).
2. **App Picker:** list running processes, installed apps (Start Menu shortcuts, registry), or browse to an exe.
3. **Rule Engine:** user rules → sing-box JSON (the core "rule generator").
4. **Core Controller:** start, stop and restart sing-box. Read logs. Talk to the Clash API.
5. **Rotation Scheduler:** on a timer, switch each country group's `selector` to the next healthy server (using latency tests).
6. **Health & Stats:** per-tunnel latency, traffic and connection list (the Clash API provides `/connections` and `/traffic`).

### Embed vs. separate process
- **Separate `sing-box.exe` process (recommended):** simpler, crash-isolated, easy to update, and keeps license boundaries clean.
- **Embed as a library (Go, via libbox):** tighter control, but forces Go or cgo and more complexity.

---

## 8. Tech Stack Options (Decision Needed)

| Option | Language | Pros | Cons | Learning value |
|---|---|---|---|---|
| **A. C# / .NET 8 + WPF or WinUI 3** | C# | Best Windows integration (services, process APIs, tray). Mature. | Windows only (fine here) | High for Windows dev |
| **B. Tauri (Rust backend + web UI)** | Rust + TS | Small binaries, modern UI | Rust learning curve, plus Windows service work in Rust | High, but steep |
| **C. Go + Wails** | Go + TS | Same language as sing-box (could embed later) | Smaller desktop ecosystem | Good |
| **D. Electron** | TS | Easiest UI | Heavy, and service/admin plumbing is awkward | Medium |
| **E. Flutter** | Dart | Nice UI | Windows service and process plumbing is clunky | Medium |

> My initial suggestion: **A (C#/.NET)** for the most direct Windows learning path, or **C (Go + Wails)** if you want to understand sing-box internals deeply. Your current language skills should decide this.

---

## 9. Legal / Licensing / Ethics

- **sing-box is GPL-3.0-or-later** (with extra terms, including about naming). Shipping it alongside our app as a separate executable is the common approach (v2rayN, Hiddify and others do this). **Simplest safe choice: make Vvpn GPL-3.0 open source too.** Do not name the product "sing-box something".
- **Wintun** driver: redistribution is allowed under its license (ships with sing-box builds).
- **VPN provider ToS:** using several simultaneous devices or extracted configs may break some providers' terms.
- **Local laws:** VPN use is restricted in some countries. Add a disclaimer.
- **GeoIP / geosite data:** check licenses (for example, MaxMind needs attribution and a key).

---

## 10. Prior Art: Study Before Building

| Project | What to learn from it |
|---|---|
| **v2rayN** (C#, Windows) | Supports a sing-box core and TUN. Closest to our stack if we pick C#. |
| **Hiddify** (Flutter + sing-box) | Subscription handling, UX |
| **NekoRay / Nekobox** (archived) | Per-app rules, sing-box config generation |
| **GUI.for.SingBox** (Wails/Go) | Lightweight GUI ↔ core control |
| **Mullvad / Proton split tunneling** | UX for include/exclude modes (they use kernel drivers, a different approach) |

**What makes Vvpn different:** *several countries at once, with per-app location* as the main feature, plus an easy app picker and scheduled rotation. Most existing clients treat per-app routing as an advanced rule-editor feature.

---

## 11. Risks & Unknowns to Validate (Spikes / Prototypes)

Before committing, run small **experiments by hand with sing-box only (no GUI)**:

- [ ] **Spike 1:** TUN + 2 WireGuard endpoints + `process_name` rules. Check that Chrome shows the SG IP and Edge shows the US IP *at the same time* (ipinfo.io).
- [ ] **Spike 2:** Exclude mode. Everything goes through the VPN except one app.
- [ ] **Spike 3:** DNS. Confirm per-app DNS goes through the right exit (dnsleaktest.com per browser).
- [ ] **Spike 4:** Runtime switch with the Clash API selector (`curl -X PUT`). Measure what breaks.
- [ ] **Spike 5:** Kill the tunnel's network and confirm the kill-switch behavior.
- [ ] **Spike 6:** Two WireGuard tunnels to the **same provider** (separate keys). Does it work?

These spikes are also the best **learning** path: you'll understand the core before writing any GUI.

---

## 12. Draft Roadmap (Not Final)

| Phase | Goal | Learn |
|---|---|---|
| 0 | Manual sing-box spikes (§11) | Networking basics, TUN, WireGuard, sing-box config |
| 1 | CLI tool: rules JSON → sing-box config → run | Config generation, process control |
| 2 | Windows Service + Clash API control | Services, IPC, elevation |
| 3 | GUI: server import, app picker, rule editor | Desktop UI |
| 4 | Rotation scheduler + health checks | Timers, latency tests, selectors |
| 5 | Kill switch, leak hardening, tray icon, autostart | Security hardening |
| 6 | Installer, signing, updates | Packaging |

---

## 13. ❓ Open Questions for You

> Answered so far: **Zero cost / personal use** ✅ (so Q7 licensing matters less: GPL is fine).

1. **Language/stack:** what languages do you already know? (C#, Go, Rust, JS/TS, Python?)
2. **Server source for v1:** is BYOC (import your own WireGuard/proxy configs) OK? Do you already have servers or a VPN subscription to test with?
3. **Protocols:** WireGuard only at first, or also VLESS/Trojan/Shadowsocks/Hysteria2?
4. **Rotation behavior:** rotate **within a country** (sg-1 → sg-2) or **across countries** (SG → JP → US)? Fixed interval, random interval, or both?
5. **On tunnel failure:** block the app's traffic (kill switch) or fall back to direct?
6. **DNS:** should each app's DNS resolve in its assigned country? (Recommended: yes.)
7. **Open source?** Are you OK with GPL-3.0 (the simplest fit with sing-box)?
8. **Scope:** Windows only, or keep cross-platform possible later?

---

## 14. Decision Log

| # | Date | Decision | Status |
|---|---|---|---|
| 1 | 2026-12-13 | Use sing-box as the routing core (no custom driver) | ✅ Agreed (initial) |
| 2 | 2026-12-13 | Run sing-box as a separate process, not embedded | 🟡 Proposed |
| 3 | 2026-12-13 | v1 server source = Bring Your Own Config | 🟡 Proposed |
| 4 | 2026-12-13 | Pin one sing-box version | 🟡 Proposed |
| 5 | | Tech stack | ⬜ Open |
| 6 | 2026-12-13 | Project must be **zero cost** (personal use) | ✅ Agreed |
| 7 | 2026-12-13 | Support Tor outbound as a free multi-country source | 🟡 Proposed |
| 8 | 2026-12-13 | Rule changes = regenerate config + restart core. Server rotation = Clash API selector switch (no restart). | 🟡 Proposed |

---

## 15. Discussion Log

### 2026-12-13: Session 1
- Described the idea and the sing-box wrapper approach.
- Feasibility reviewed: **the core features are feasible**. Main risks are server sourcing, DNS/leaks and Windows edge cases.
- Next: answer the §13 questions → choose a stack → run the Phase 0 spikes.

### 2026-12-13: Session 2
- New constraint: **zero cost, mainly for personal use.** (Simplifies licensing and signing. Makes server sourcing the main limit.)
- sing-box deep dive written (§16): intro, capabilities, mapping to our requirements.
- Added zero-cost server options (§4.1). Tor outbound is a free multi-country source for testing.

---

## 16. sing-box Deep Dive

### 16.1 Intro: What Is sing-box?

- **"The universal proxy platform"**: an open-source network proxy/VPN **core** written in **Go**, by the SagerNet project (author: nekohasekai).
- **License:** GPL-3.0-or-later. **Cost:** free. Source and releases: https://github.com/SagerNet/sing-box. Docs: https://sing-box.sagernet.org
- It is **not an app with a UI**. It is a single executable (`sing-box.exe`) that reads a **JSON config** and then:
  1. **accepts** traffic (*inbounds*),
  2. **decides** where each connection goes (*route rules*),
  3. **sends** it out through a chosen exit (*outbounds / endpoints*).
- Runs on Windows, Linux, macOS, Android and iOS. Many GUI clients (Hiddify, v2rayN's sing-box mode, NekoBox, the official SFA/SFI apps) use it as their engine, which is exactly what we plan to do.
- A modern alternative to the **V2Ray / Xray / Clash** cores, with a cleaner config and native TUN support.

**Core concepts (learn these first):**

| Concept | Meaning | Our use |
|---|---|---|
| **Inbound** | Where traffic enters sing-box (TUN, SOCKS, HTTP, mixed…) | `tun`, to capture all PC traffic |
| **Outbound** | Where traffic leaves (direct, a proxy protocol, a group) | One per server, plus `direct` |
| **Endpoint** | Two-way tunnel types (WireGuard, Tailscale) | Each WireGuard server |
| **Route / Rules** | Ordered "if match → action" list. First match wins. | Per-app → country |
| **Rule action** | `route`, `reject`, `hijack-dns`, `sniff`, `resolve` | Routing, DNS capture, blocking |
| **`final`** | Fallback outbound when no rule matches | Include mode vs. Exclude mode switch |
| **DNS** | Its own DNS module with servers and rules (incl. FakeIP) | Leak-free per-app DNS |
| **Group outbounds** | `selector` (manual pick) and `urltest` (auto-pick lowest latency) | Country pools + rotation |
| **Clash API** | Local HTTP API to view and switch groups, connections, traffic | GUI ↔ core control |
| **Rule-set** | Compiled lists (`.srs`), e.g. geoip-sg, geosite-netflix | Optional domain/IP rules |

**Useful CLI commands:**
```powershell
sing-box version
sing-box check  -c config.json     # validate config (great for our generator tests)
sing-box format -c config.json -w  # pretty-print / normalize
sing-box run    -c config.json     # start (TUN needs an Administrator terminal)
sing-box generate wg-keypair       # WireGuard keys
sing-box generate uuid
```

### 16.2 Capabilities

**A. Inbounds (how traffic gets in)**
- `tun`: virtual network adapter (Windows: **Wintun**). Captures all system traffic. Options: `auto_route`, `strict_route` (leak protection), `stack` (`system` / `gvisor` / `mixed`), include/exclude address ranges.
- `mixed` / `socks` / `http`: local proxy ports (apps must be configured to use them; no admin needed).
- Server-side inbounds (shadowsocks, vless, trojan, hysteria2, tuic…): used if we self-host a server on a free VM.

**B. Outbounds / Endpoints (how traffic gets out)**
- **VPN/tunnel:** WireGuard (endpoint), Tailscale (endpoint, newer versions), SSH, **Tor**.
- **Proxy protocols:** Shadowsocks, VMess, VLESS (incl. Reality), Trojan, Hysteria / Hysteria2, TUIC, ShadowTLS, AnyTLS, NaïveProxy, SOCKS, HTTP.
- **Utility:** `direct` (normal internet), `selector`, `urltest`.
- ❌ **Not supported:** OpenVPN, IKEv2/IPsec, L2TP, PPTP, SoftEther.

**C. Routing rule matchers (the heart of our app)**
- **Process:** `process_name` (e.g. `chrome.exe`), `process_path`, `process_path_regex`. ✅ Supported on Windows.
- **Destination:** `domain`, `domain_suffix`, `domain_keyword`, `domain_regex`, `ip_cidr`, `ip_is_private`, `port`, `port_range`, `rule_set` (geoip/geosite).
- **Traffic:** `network` (tcp/udp), `protocol` (sniffed: tls, http, quic, dns, bittorrent…), `inbound`.
- **Logic:** `invert`, logical `and`/`or` rules, `clash_mode` (switch rule groups at runtime via API).

**D. DNS**
- Server types: UDP, TCP, DoT, DoH, DoQ, DoH3, local/system, DHCP, hosts, **FakeIP**.
- DNS rules can pick a DNS server per domain or rule-set. Each DNS server can be **sent through a specific outbound** (e.g. resolve through the SG tunnel).
- The `hijack-dns` rule action catches all DNS traffic entering the TUN.

**E. Control & Observability**
- **Clash API** (`experimental.clash_api`): `GET /proxies`, `PUT /proxies/{group}` (switch server live), `GET /proxies/{name}/delay` (latency test), `GET /connections` (live connections, **incl. process name**), `DELETE /connections` (close all), `GET /traffic`, `GET /logs`.
- `cache_file`: remembers the selected server per group across restarts.
- Logs: level, timestamps, output to a file.

**F. Limitations to remember**
- No OpenVPN.
- The config schema **changes between versions**, so pin a version.
- **No reliable hot-reload of rules on Windows.** Changing rules means restarting the core (about 1–2 s, existing connections drop). Switching a `selector` does **not** need a restart.
- Process matching works per connection owner. DNS done by the Windows DNS service isn't attributed to the app (see §5).
- TUN requires Administrator.
- `urltest` auto-switches by **latency**, not by **time**. Timed rotation must come from our app.

### 16.3 Can We Apply It? How? (Requirement → Implementation)

**✅ Yes. Every core requirement maps to a native sing-box feature. Only timed rotation needs our own code.**

> Config snippets are **concept sketches**. Exact field names will be verified against the pinned version's docs.

#### R1: Capture all traffic of the PC
```jsonc
"inbounds": [{
  "type": "tun", "tag": "tun-in",
  "address": ["172.19.0.1/30"],
  "auto_route": true,      // add system routes automatically
  "strict_route": true,    // prevent leaks around the tunnel
  "stack": "mixed"
}]
```

#### R2: Multiple countries at the same time
Define one outbound/endpoint per server. They are all active together, and sing-box opens whichever a rule picks.
```jsonc
"endpoints": [
  { "type": "wireguard", "tag": "proton-nl-1" /* free Proton config */ },
  { "type": "wireguard", "tag": "warp"        /* free WARP config  */ }
],
"outbounds": [
  { "type": "direct", "tag": "direct" },
  { "type": "tor", "tag": "tor-sg", "torrc": { "ExitNodes": "{sg}", "StrictNodes": "1" } },
  { "type": "tor", "tag": "tor-us", "torrc": { "ExitNodes": "{us}", "StrictNodes": "1" } }
]
```
> The Tor outbound needs a `tor.exe` path (`executable_path`) or a sing-box build with embedded Tor. Each Tor outbound may run its own Tor instance, so check memory use in the spikes.

#### R3: Assign each app its own location
Our GUI turns "App → Location" rows into rules:
```jsonc
"route": {
  "rules": [
    { "action": "sniff" },
    { "protocol": "dns", "action": "hijack-dns" },
    { "ip_is_private": true, "outbound": "direct" },             // LAN always direct
    { "process_name": ["chrome.exe"],  "outbound": "SG" },
    { "process_name": ["firefox.exe"], "outbound": "US" }
  ],
  "final": "direct",
  "auto_detect_interface": true
}
```

#### R4: Include mode vs. "All except" (Exclude) mode
It's the same rule list. Only the target and `final` change:

| Mode | Picked apps → | `final` → |
|---|---|---|
| Include (only chosen apps use VPN) | their assigned location | `direct` |
| Exclude (everything uses VPN except chosen) | `direct` | default location, e.g. `SG` |

The two can be combined: in Exclude mode, some apps can still get a *different* country than the default.

#### R5: Timed automatic server changing
Wrap each country's servers in a `selector`. Our app's scheduler then calls the Clash API on a timer.
```jsonc
{ "type": "selector", "tag": "SG", "outbounds": ["tor-sg", "vm-sg-1"],
  "interrupt_exist_connections": false }   // keep old connections alive on switch
```
```powershell
# what our scheduler does every N minutes (conceptually)
curl.exe -X PUT http://127.0.0.1:9090/proxies/SG -H "Authorization: Bearer <secret>" -d '{\"name\":\"vm-sg-1\"}'
```
Rotation strategies to support:
- **Within a country:** next server in the SG pool (needs more than one SG server).
- **Across countries:** a `selector` named `ROTATE` containing `tor-sg`, `tor-us`, `tor-de`…, and the app's rule points to `ROTATE`.
- **Tor trick (free):** a new Tor circuit gives a new IP in the same country (Tor `NEWNYM` signal through its control port). Investigate later.
- Health check before switching: `GET /proxies/{name}/delay`, and skip dead servers.

#### R6: DNS without leaks, per app
- Use `hijack-dns` + **FakeIP**. The app gets a fake IP instantly, and the *real* domain is resolved through the outbound the app's rule chose. So Chrome→SG resolves in SG.
- `strict_route: true`, and block or route IPv6 consistently.

#### R7: Kill switch
- If a rule points to a dead outbound, the connection **fails** instead of silently going direct (fail-closed).
- `strict_route` stops traffic from bypassing the TUN.
- Optional per-app "fallback to direct" = a group that includes `direct` (**our choice, off by default**).

#### R8: GUI ↔ core control
- **Our app writes `config.json`**, runs `sing-box check`, then starts `sing-box run` (elevated, via our Windows service).
- **Live control** through the Clash API: switch servers, latency tests, live connection list (shows the process name, which is perfect for an "Active apps" view), traffic graph.
- **Rule edits:** regenerate the config and restart the core.

### 16.4 Summary Table

| Requirement | sing-box feature | Our code needed |
|---|---|---|
| Capture all traffic | `tun` inbound | Start as admin (service) |
| Many countries at once | Multiple outbounds/endpoints | Server import/parsing |
| Per-app location | `process_name` rules | App picker + rule generator |
| Include / Exclude mode | `route.final` | Toggle in the generator |
| Timed server change | `selector` + Clash API | **Scheduler (our main logic)** |
| Leak-free DNS | `hijack-dns`, FakeIP, DNS detour | Sensible defaults |
| Kill switch | `strict_route`, fail-closed | Option UI |
| Monitoring | Clash API `/connections`, `/traffic` | Dashboard |

### 16.5 Learning Path for sing-box (Before Any Coding)
1. Download the pinned release (`sing-box-<ver>-windows-amd64.zip`) and read the docs' **Configuration** section (inbound, outbound, route, DNS).
2. **Exercise 1:** `mixed` inbound + `direct` outbound. Set the browser proxy to `127.0.0.1:2080` and watch the logs. *(No admin needed.)*
3. **Exercise 2:** add a free WARP or Proton WireGuard endpoint. Check that browser traffic goes through it (ipinfo.io).
4. **Exercise 3:** switch to a `tun` inbound (admin) + `process_name` rule. One browser goes through the VPN, another goes direct.
5. **Exercise 4:** add 2 Tor outbounds (SG, US) + rules for 2 different browsers, and confirm **2 countries at the same time**.
6. **Exercise 5:** wrap them in a `selector`, enable the Clash API, and switch with `curl` (manual "rotation").
7. **Exercise 6:** DNS: FakeIP + hijack-dns, then test on dnsleaktest.com from each browser.

When all 6 work by hand, the concept is proven, and the app becomes "just" a GUI + config generator + scheduler around it.

---

> **Update 2026-12-26:** The plan was simplified. See [DISCUSSION_Simple.md](DISCUSSION_Simple.md) (working plan), [OPEN_PROBLEMS.md](OPEN_PROBLEMS.md) and [BROWSER_TABS_PLAN.md](BROWSER_TABS_PLAN.md) (one tunnel per browser tab group). Note: sing-box cannot connect to OpenVPN servers, which affects the free-server sources in section 4.1.
