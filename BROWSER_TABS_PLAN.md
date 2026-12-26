# Vvpn: Browser Tabs Plan (Separate Tunnel per Tab Group)

> Scope of this file: **only browsers**, and how to give each **tab group** (or tab) its own tunnel/country.
> Non-browser apps (games, other `.exe` files) are covered in [DISCUSSION_Simple.md](DISCUSSION_Simple.md).
> Open items are tracked in [OPEN_PROBLEMS.md](OPEN_PROBLEMS.md) (P16 to P20).
> Status: **PLANNING. Nothing built or tested yet.** Browser-internals facts below are from general knowledge and need the checks in §9.

---

## 1. Goal

- Open browser windows/tabs that each exit through a **different country at the same time**.
- Example: Group "SG" → Singapore, Group "US" → USA, everything else → normal internet.
- Zero cost, personal use, **no admin rights if possible**.

---

## 2. Why Tabs Can't Be Separated by Process

Browsers use several processes, but only some of them matter for networking:

| Process | Job | One per tab? |
|---|---|---|
| Browser (main) | Window, UI, profile | No |
| Renderer(s) | Run pages and scripts | Roughly (by site), **but they don't open connections** |
| GPU / utility | Graphics, helpers | No |
| **Network service** (Chrome, Edge, Brave) / **socket process** (Firefox) | **Opens all internet connections** | **No, one per browser instance** |

**Consequences**
1. Windows (and sing-box) sees all tabs' connections as coming from **one process**.
2. sing-box rules on `process_name` / `process_path` **cannot** split tabs. Two Chrome instances are both `chrome.exe`.
3. Chrome's "tab groups" are visual only and have **no network meaning**.
4. So tab separation must come from **the browser itself** (proxy per container/profile) or from **separate browser instances**.

---

## 3. The Options

| # | Method | Granularity | Browsers | Admin? | Verdict |
|---|---|---|---|---|---|
| A | **One browser instance per tunnel** (own profile + own proxy port) | Window set ("tab group") | Chrome, Edge, Brave, Firefox | No | ⭐ **Main plan** |
| B | **Firefox containers + proxy-per-container extension** | **Per tab** | Firefox only | No | ✅ Best true per-tab option |
| C | Per-site proxy extensions (FoxyProxy, SwitchyOmega) | Per website/URL pattern | Chromium, Firefox | No | ⚠️ Not per-tab. Use only as a helper. |
| D | "Per-tab" Chrome extensions | Claimed per tab | Chromium | No | ❓ Unverified. Chrome's proxy API sees URLs, not tabs. Test before trusting. |
| E | Copy the browser exe to different names + `process_name` rules | Per copy | Any | Yes (TUN) | ❌ Fragile (updates, signatures). Avoid. |

**Chosen design: A as the main mechanism, B as an optional per-tab extra for Firefox.**

---

## 4. Architecture

```
 Browser instance "SG"  ──► socks5://127.0.0.1:2081 ─┐
 Browser instance "US"  ──► socks5://127.0.0.1:2082 ─┼─► sing-box ─► rule by INBOUND ─► SG tunnel
 Firefox container "DE" ──► socks5://127.0.0.1:2083 ─┘                                ► US tunnel
 Everything else (normal tabs)  ──► direct internet                                    ► DE tunnel
```

- sing-box exposes **one local SOCKS/mixed port per tunnel** (`127.0.0.1` only).
- A rule maps **inbound tag → outbound** (not process → outbound). This needs **no TUN, no admin, no driver**.
- The **Browser Launcher** (part of our app) starts a browser instance with the right profile and proxy flag.

### sing-box config sketch (concept; verify field names for pinned v1.14.x)
```jsonc
{
  "inbounds": [
    { "type": "mixed", "tag": "in-sg", "listen": "127.0.0.1", "listen_port": 2081 },
    { "type": "mixed", "tag": "in-us", "listen": "127.0.0.1", "listen_port": 2082 }
  ],
  "outbounds": [
    { "type": "direct", "tag": "direct" },
    /* tunnel outbounds: "sg" and "us" (see §6 for what can fill these) */
  ],
  "route": {
    "rules": [
      { "inbound": ["in-sg"], "outbound": "sg" },
      { "inbound": ["in-us"], "outbound": "us" }
    ],
    "final": "direct"
  }
}
```

---

## 5. Launching the Browsers

### Chrome / Edge / Brave (one instance per tunnel)
```powershell
chrome.exe --user-data-dir="D:\Vvpn\profiles\sg" --proxy-server="socks5://127.0.0.1:2081" --new-window
chrome.exe --user-data-dir="D:\Vvpn\profiles\us" --proxy-server="socks5://127.0.0.1:2082" --new-window
```
- A different `--user-data-dir` makes a **separate instance** (own cookies, own network process).
- Edge: `msedge.exe`, same flags. Brave: `brave.exe`, same flags.
- Tabs opened in that window all use that tunnel. A new tab for another country goes in the other window set.

### Firefox (one profile per tunnel)
```powershell
firefox.exe -no-remote -profile "D:\Vvpn\profiles\ff-sg"
```
Put these in that profile's `user.js`:
```js
user_pref("network.proxy.type", 1);
user_pref("network.proxy.socks", "127.0.0.1");
user_pref("network.proxy.socks_port", 2081);
user_pref("network.proxy.socks_version", 5);
user_pref("network.proxy.socks_remote_dns", true);
```

### Firefox containers (per tab, option B)
1. Install **Multi-Account Containers** and **Container Proxy** (both free).
2. Create containers "SG", "US", "DE". In Container Proxy assign each one `127.0.0.1` + its port, type SOCKS5, with proxy DNS enabled.
3. Open a tab in a container: that tab uses that tunnel.

---

## 6. What Feeds the Tunnels (Server Source Impact)

| Server source | Works in browser mode? | Notes |
|---|---|---|
| Tor (sing-box `tor` outbound, `ExitNodes {sg}`) | ✅ Directly | Free, many countries, slow, TCP only |
| WireGuard (WARP, Proton free) | ✅ Directly | Country choice limited on free plans |
| Shadowsocks / VLESS / Trojan etc. links | ✅ Directly | Free lists are of unknown trustworthiness |
| **OpenVPN** (VPN Gate, HuntVPN, PublicVPNList) | ⚠️ **Needs the OpenVPN bridge** | sing-box can't speak OpenVPN. Same unproven problem as **P1** in OPEN_PROBLEMS.md: run `openvpn.exe` per server and have sing-box send that port's traffic out through its adapter. |

> Browser mode removes the **process-matching** and most of the **DNS** problems, but **not** the OpenVPN-adapter problem. If the OpenVPN bridge fails, we can still ship browser mode using Tor, WARP and proxy servers.

---

## 7. Leaks and Safety

| Risk | Detail | Mitigation |
|---|---|---|
| **DNS leak** | A browser might resolve names locally instead of through the tunnel. | Chrome normally passes hostnames to a SOCKS5 proxy, and Firefox does it with `socks_remote_dns`. **Verify with dnsleaktest.com per instance.** |
| **WebRTC leak** | Can reveal your real IP regardless of proxy. | Disable WebRTC IP exposure (Firefox: `media.peerconnection.enabled=false`; Chrome: an extension that restricts WebRTC). |
| **Proxy bypass** | A browser instance started *without* the flag goes direct. | Launcher is the only way to start tunnel browsers. Visually label windows (distinct profile themes/names). |
| **Local port abuse** | Other programs on the PC could use `127.0.0.1:2081`. | Bind to `127.0.0.1` only. Optionally require a username/password on each port. |
| **Tunnel down** | Behavior if a server dies. | Outbound fails, so the page fails to load (does **not** fall back to direct). Good default. |
| **Free server trust** | Operators can see unencrypted traffic. | Don't log in to sensitive sites in tunnel windows (see DISCUSSION_Simple.md §4). |

---

## 8. Limits to Accept

- **Not true per-tab in Chrome/Edge/Brave.** The unit is the window set (profile).
- Each Chrome profile uses significant extra RAM.
- Cookies/logins are **separate per profile**, so you'd sign in again per tunnel (this is also a privacy plus).
- Only works for browsers (and any app that accepts a proxy setting). Games and normal `.exe` apps are **not** covered.
- Changing which tunnel a window uses means closing it and relaunching with another port (or changing the sing-box rule for that inbound, which needs a sing-box restart).

---

## 9. Checks Before Building (Spikes)

| Spike | Steps | Pass condition |
|---|---|---|
| **T1: Network-process check** | Open 3 tabs in Chrome. Run `netstat -ano \| findstr ESTABLISHED`. Match PIDs in Task Manager. | Confirms connections belong to **one** process (the network service), not to each tab. |
| **T2: Two proxies, two windows** | Run sing-box with 2 mixed inbounds using different *test exits* (e.g. `direct` and a local proxy). Launch 2 Chrome instances with different `--proxy-server`. | Each window shows its own exit IP on ipinfo.io, at the same time. |
| **T3: Firefox containers** | Two containers with different ports. | Two tabs side by side show different exits. |
| **T4: DNS and WebRTC** | dnsleaktest.com and browserleaks.com/webrtc in each window. | No home-ISP resolver, no real IP. |
| **T5: Real country tunnels** | Replace test exits with Tor SG / Tor US. | Two countries at the same time. |

> T1 to T4 need **no VPN server at all** (any two different exits are enough), so they can start right after the sing-box learning path.

---

## 10. Simple Roadmap (Browser Mode)

| Phase | Goal |
|---|---|
| 1 | T1 + T2: prove two windows can use two different sing-box ports |
| 2 | T3 + T4: Firefox containers, leak checks |
| 3 | T5: real tunnels (Tor first, since it's free and sing-box-native) |
| 4 | Script: list of "groups" (name, browser, port, country) → sing-box config + launch commands |
| 5 | GUI: "Browser Groups" screen, one row per tunnel, **Launch** button |
| 6 | (Optional) OpenVPN-fed tunnels, depending on OPEN_PROBLEMS P1 |

---

## 11. Decision Log

| # | Date | Decision | Status |
|---|---|---|---|
| B1 | 2026-12-26 | Browser separation = **proxy per browser instance/profile**, not process rules | 🟡 Proposed |
| B2 | 2026-12-26 | Use sing-box `mixed` inbounds, one per tunnel, rule by inbound tag | 🟡 Proposed |
| B3 | 2026-12-26 | Firefox containers = optional per-tab mode | 🟡 Proposed |
| B4 | 2026-12-26 | No per-tab promise for Chromium browsers | 🟡 Proposed |
| B5 | 2026-12-26 | Browser mode first, using Tor/WireGuard/proxy exits, before the OpenVPN bridge | 🟡 Proposed |
| B6 | 2026-12-26 | Test browser = **Chrome** | ✅ Agreed |
| B7 | 2026-12-26 | Unit of separation = window set / profile via **port-based tunneling** | ✅ Agreed (revisit per-tab later) |
| B8 | 2026-12-26 | v1 size = **2 tunnels + direct** | ✅ Agreed |

---

## 12. Answers & Open Questions

### Answered (2026-12-26)
| Question | Answer | Effect |
|---|---|---|
| Main browser | **Chrome** (for testing) | Use `chrome.exe --user-data-dir ... --proxy-server ...`. Firefox containers stay optional. |
| Is "per window set" OK? | Unsure, but **port-based tunneling is a good start** | Window-set (profile) separation is the v1 unit. Revisit per-tab later if it feels limiting. |
| How many tunnels? | **2 tunnels + direct (3 windows total)** | Start with 2 sing-box ports (2081, 2082) plus one normal Chrome window on direct. Low RAM cost. |

### First test setup (3 Chrome windows)
| Window | Profile folder | Proxy | Exit |
|---|---|---|---|
| **Direct** | your normal Chrome | none | Your real IP |
| **Tunnel 1** | `D:\Vvpn\profiles\t1` | `socks5://127.0.0.1:2081` | Exit A |
| **Tunnel 2** | `D:\Vvpn\profiles\t2` | `socks5://127.0.0.1:2082` | Exit B |

For spikes T1 and T2, Exit A and B can be any two different exits (for example `direct` and a free WARP/Tor exit), since the goal is to prove the separation, not the country.

### Still open
1. OK to start with Tor/WARP exits (free, sing-box-native) while the OpenVPN question is open?
2. Add `learning-path/profiles/` to `.gitignore` (Chrome profiles hold cookies and must never be committed)? Suggested: yes.
