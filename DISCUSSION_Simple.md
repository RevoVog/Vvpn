# Vvpn: Simplified Plan (DISCUSSION_Simple)

> Status: **PLANNING. No building yet.**
> This is the **short version** of [DISCUSSIONS.md](DISCUSSIONS.md). The long file stays as background. **This file is the working plan.**
> Constraint: **zero cost, personal use.**

---

## 1. The Simplified Plan

Only two pieces:

1. **App Selector:** pick the `.exe` files (browser, game, etc.) that should use a VPN.
2. **VPN Selector:** pick which free VPN server each of those apps uses.

Everything else from the old plan (timed rotation, include/exclude mode, kill switch, many protocols) is **parked** for later (§8).

### 1.1 Two Modes (added 2026-12-26)

| Mode | For | How it routes | Admin? | Details |
|---|---|---|---|---|
| **App mode** | Any `.exe` (games, tools) | sing-box TUN + `process_name` rules | Yes | This file |
| **Browser mode** | Browsers: one tunnel per **window set / tab group** (per tab in Firefox containers) | One local proxy port per tunnel, rule by inbound, browser launched with `--proxy-server` | No | [BROWSER_TABS_PLAN.md](BROWSER_TABS_PLAN.md) |

Why a separate browser mode: all tabs of a browser share **one network process**, so process rules cannot separate tabs. Proxy ports can.

---

## 2. Is It Possible? Verdict

**Yes, with one important change: the free servers you named speak OpenVPN, and sing-box cannot.**

| Piece | Possible? | Notes |
|---|---|---|
| App Selector (choose `.exe` files) | ✅ Easy | File picker + a list of running processes. Output is just a list of exe names. |
| Per-app routing (each app → its own server) | ✅ with sing-box | `process_name` rules. This part of the old plan still holds. |
| VPN Selector (list and pick a server) | ✅ | Fetch the lists, show country/ping/speed, user picks. |
| Using **VPN Gate / PublicVPNList / HuntVPN** servers | ⚠️ **Possible, but needs an extra component** | These servers are **OpenVPN**. sing-box has **no OpenVPN support** (see §3). |
| Several countries at the same time | ⚠️ Possible, needs testing | One OpenVPN connection per country, all running together (see §3). |

### The free server sources (what each really is)

| Source | What it gives | Checked? | Notes |
|---|---|---|---|
| **VPN Gate** (University of Tsukuba, Japan) | Volunteer servers. Free CSV feed at `vpngate.net/api/iphone/`, with a **ready-made OpenVPN config inside each row** (base64). Also fields: country, ping, speed, score, **log policy**. | ✅ Confirmed | Best source for automation. No sign-up. Server counts change daily (thousands listed). |
| **HuntVPN** (`huntvpn.dev`) | Directory of free OpenVPN servers with `.ovpn` downloads. Says it tests handshakes every 5 min and full tunnels every 15 min. | ⚠️ Claims from their site, **not verified by us** | Check if it has a usable API or only web pages. |
| **PublicVPNList** (`publicvpnlist.com`) | Directory with latency/speed filters, `.ovpn` links and JSON/CSV export (per their site). | ⚠️ **Not verified by us** | Same: confirm the export works without an account before relying on it. |

> 📝 The "5000+", "900+" counts quoted in the request are marketing numbers that change daily. Don't build around them. Treat each list as "whatever is online today".

---

## 3. The Main Problem and the Fix

### Problem
- sing-box supports WireGuard, Shadowsocks, VLESS, Trojan, Hysteria2, Tor and more, but **not OpenVPN** (nor SoftEther, L2TP or IKEv2).
- Every server in your three sources is OpenVPN (VPN Gate also has SoftEther/L2TP, which sing-box doesn't support either).
- So sing-box **alone cannot connect to them**.

### Fix: use two tools, each doing what it's good at

```
 chrome.exe ─┐                         ┌─ openvpn.exe #1 ─► adapter "vvpn-jp" ─► Japan server
 game.exe   ─┼─► sing-box (router) ────┤
 firefox.exe─┘   process_name rules    └─ openvpn.exe #2 ─► adapter "vvpn-us" ─► USA server
                                       └─ direct (normal internet)
```

1. **OpenVPN (`openvpn.exe`, free)** makes the actual VPN connections. One process per chosen server, each creating its **own virtual network adapter**.
2. **sing-box** captures the PC's traffic (TUN) and decides per app: "chrome.exe → use adapter `vvpn-jp`". It does this with a `direct` outbound that is **bound to a specific network adapter** (`bind_interface`).
3. **Our app** (the two selectors) downloads server lists, writes the OpenVPN and sing-box configs, and starts/stops both.

### What is unproven (must be tested before committing to this design)
| Risk | Why it matters | How we test it |
|---|---|---|
| **OpenVPN must not take over the whole PC.** The servers push "send everything through me". We must ignore that (`--route-nopull`) and only let sing-box send chosen apps. | Otherwise the whole PC goes through one server. | Spike A |
| **Binding sing-box traffic to an OpenVPN adapter** may need an extra route on that adapter so Windows accepts it. | The core of the idea. If this fails, the design changes. | Spike A |
| **Several OpenVPN adapters at once** need several virtual adapters (the TAP driver can have more than one). | Needed for "two countries at the same time". | Spike B |
| **DNS** for each app should resolve through its own tunnel. | Avoid leaks and wrong-country results. | Spike C |

> If Spike A fails, the fallback is a simpler product: **one OpenVPN server at a time**, with only the chosen apps going through it and everything else direct. That is still a useful tool.

### Drivers and files you'd install (all free)
- **OpenVPN** (community edition, includes the TAP driver / Wintun). Needs admin once to install.
- **sing-box** (`1.14.10`, already chosen in the learning path).

---

## 4. Honest Warnings About These Free Servers

| Issue | Detail |
|---|---|
| **Privacy** | Volunteer operators can see your unencrypted traffic. VPN Gate servers typically **keep logs for ~2 weeks**. "Checked" lists only test that the tunnel *works*, **not** that the operator is trustworthy. |
| **Do not use for** | Banking, email logins, anything sensitive. Use for geo-switching, casual browsing, testing. |
| **Reliability** | Servers disappear, slow down or change port at any time. The app must handle "server is dead, pick another". |
| **Speed** | Often low. Fine for browsing, poor for gaming or large downloads. |
| **Blocked** | Many streaming sites and banks block these IP ranges. |
| **Config trust** | Downloaded `.ovpn` files can contain script hooks. **We must refuse configs with `up`, `down`, `script-security` or `plugin` lines**, and only allow a safe set of options. |
| **Legal** | VPN Gate is an academic project with its own terms. Read them. Don't abuse the feed (cache the list, don't poll every second). |

---

## 5. Simplified Architecture

```
┌─────────────────────────────── Vvpn app ───────────────────────────────┐
│  App Selector            VPN Selector             Engine (admin)        │
│  - running processes     - fetch server lists     - writes configs      │
│  - browse for .exe       - filter by country/ping - starts openvpn(s)   │
│  - "chrome.exe → JP"     - pick a server          - starts sing-box     │
│                          - test if it's alive     - shows status        │
└─────────────────────────────────────────────────────────────────────────┘
```

**Data kept by the app (one small JSON file):**
```json
{
  "assignments": [
    { "exe": "chrome.exe",  "server": "vpngate:public-vpn-65" },
    { "exe": "firefox.exe", "server": "vpngate:public-vpn-12" }
  ]
}
```
Everything not listed uses the normal internet (**include-mode only** for now).

---

## 6. Simplified Roadmap

| Phase | Goal | Done when |
|---|---|---|
| **0 (learning)** | Finish `learning-path` step 1: sing-box installed and docs read | Checklist ticked |
| **1: Spike A** | By hand: 1 VPN Gate `.ovpn` + `--route-nopull` + sing-box rule → only `chrome.exe` shows the Japan IP | ipinfo.io shows JP in Chrome, your real IP in Firefox |
| **2: Spike B** | Two OpenVPN connections (2 countries) at once, each used by a different browser | Two different countries at the same time |
| **3: Spike C** | DNS check per app | dnsleaktest shows the right country |
| **4: Server fetcher** | Small script: download VPN Gate CSV → list of servers → save chosen `.ovpn` | Prints top servers by country |
| **5: Config generator** | Script: (apps + servers) → OpenVPN configs + sing-box config | Same result as Spike B without hand-editing |
| **6: GUI** | App Selector and VPN Selector screens | Pick app + server, press Connect |

Tools stay free: PowerShell and Python (or C#) for scripts, OpenVPN, sing-box.

---

## 7. What Changed From the Old Plan

| Old plan | Simple plan |
|---|---|
| WireGuard / Tor / proxy links | **OpenVPN servers** (VPN Gate, HuntVPN, PublicVPNList) |
| sing-box does everything | **sing-box routes, OpenVPN connects** |
| Timed auto-rotation | Parked |
| Include **and** exclude ("all except") mode | Include only first |
| Kill switch, DNS hardening, Windows service | Later (basic DNS check only) |
| Fancy GUI first | Scripts first, GUI last |

---

## 8. Parked Features (Later)

- Timed server rotation (needs a "pick next healthy server" function, which is easy once Phase 4 exists)
- "All apps except…" mode
- Kill switch / block-if-tunnel-down
- Auto-pick the fastest server per country
- Tray icon, autostart, installer
- Other server types (WireGuard, Tor) via sing-box, which can be added without redesign

---

## 9. Open Questions

1. **Fallback acceptable?** If several simultaneous OpenVPN adapters don't work, is "one server at a time" OK for v1?
2. **Language** for the scripts and app: PowerShell + Python for the spikes, then C# or Python (with a GUI toolkit) for the app?
3. **What will you use it for?** (Browsing/geo-switching vs. gaming vs. downloads) This decides how much speed matters when choosing servers.
4. Are you OK installing **OpenVPN** (free, one-time admin install) alongside sing-box?

---

## 10. Decision Log

| # | Date | Decision | Status |
|---|---|---|---|
| S1 | 2026-12-26 | Simplified to two selectors: App Selector and VPN Selector | ✅ Agreed |
| S2 | 2026-12-26 | Free servers = OpenVPN lists (VPN Gate first) | ✅ Agreed |
| S3 | 2026-12-26 | Use **OpenVPN for connections + sing-box for per-app routing** | 🟡 Proposed, depends on Spike A |
| S4 | 2026-12-26 | Start with VPN Gate (confirmed machine-readable feed) | 🟡 Proposed |
| S5 | 2026-12-26 | Reject `.ovpn` files with script/plugin directives | 🟡 Proposed |
| S6 | 2026-12-26 | Include-mode only, no rotation in v1 | 🟡 Proposed |
| S7 | 2026-12-26 | Add **Browser mode** (proxy port per tab group) next to App mode. See BROWSER_TABS_PLAN.md | 🟡 Proposed |
| S9 | 2026-12-26 | Browser mode v1: **Chrome**, port-based, **2 tunnels + direct** (details in BROWSER_TABS_PLAN.md §12) | ✅ Agreed |
| S8 | 2026-12-26 | Build Browser mode first (no admin, no TUN, avoids P1 to P3 for non-OpenVPN exits) | 🟡 Proposed |

---

## 11. Discussion Log

### 2026-12-26
- Requested a simpler plan: App Selector + VPN Selector, using free OpenVPN directories.
- Verdict: feasible, but **sing-box cannot speak OpenVPN**, so OpenVPN is needed as a second component. The idea hinges on Spike A.
- VPN Gate's machine-readable feed was confirmed. HuntVPN and PublicVPNList features are **unverified** and need a check.
- Next: answer §9, then run Spike A by hand.

### 2026-12-26 (later)
- Question: can browser tabs get separate tunnels? Answer: not by process (all tabs share one network process), but yes by **proxy port per browser instance/profile**, or per tab with Firefox containers.
- Created [BROWSER_TABS_PLAN.md](BROWSER_TABS_PLAN.md) and [OPEN_PROBLEMS.md](OPEN_PROBLEMS.md). Added Browser mode as a second mode (§1.1).
