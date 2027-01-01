# Vvpn Knowledge Guide

> **Purpose:** after reading this file you should understand **the whole of Vvpn v1.0** and **every technology around it**: networking basics, proxies, WireGuard, Cloudflare WARP, DNS, sing-box, Chrome, Go, and the terminal UI.
> It explains **why** things are built the way they are. The **exact build specs** are in the Plan docs (links everywhere below).
>
> | Plan doc | Read it for |
> |---|---|
> | [PLAN.md](../PLAN.md) | Decisions, architecture, scope |
> | [01-setup-steps.md](../01-setup-steps.md) | Hands-on setup before coding |
> | [02-backend-design.md](../02-backend-design.md) | Backend packages and specs |
> | [03-tui-design.md](../03-tui-design.md) | Terminal UI and log viewer |
> | [04-build-milestones.md](../04-build-milestones.md) | Step-by-step build order |
>
> Diagrams use **Mermaid** (they render on GitHub and in VS Code with a Mermaid preview extension).

---

## Contents

1. [Vvpn in One Page](#1-vvpn-in-one-page)
2. [Networking Basics You Need](#2-networking-basics-you-need)
3. [Proxy, VPN, Tunnel and SOCKS5](#3-proxy-vpn-tunnel-and-socks5)
4. [WireGuard](#4-wireguard)
5. [Cloudflare WARP](#5-cloudflare-warp)
6. [DNS and DNS Leaks](#6-dns-and-dns-leaks)
7. [sing-box](#7-sing-box)
8. [Chrome: Processes, Profiles and Flags](#8-chrome-processes-profiles-and-flags)
9. [Vvpn Architecture (Putting It Together)](#9-vvpn-architecture-putting-it-together)
10. [Fail-Closed: The Tunnel State Machine](#10-fail-closed-the-tunnel-state-machine)
11. [Health Checks](#11-health-checks)
12. [Logging and the Live Log Viewer](#12-logging-and-the-live-log-viewer)
13. [Go Concepts Used in Vvpn](#13-go-concepts-used-in-vvpn)
14. [Bubble Tea and the Elm Architecture](#14-bubble-tea-and-the-elm-architecture)
15. [Files, Folders and Secrets](#15-files-folders-and-secrets)
16. [Security and Privacy: What Vvpn Does and Doesn't Protect](#16-security-and-privacy-what-vvpn-does-and-doesnt-protect)
17. [Glossary](#17-glossary)
18. [Learning Resources (Videos and Docs)](#18-learning-resources-videos-and-docs)
19. [Self-Check Quiz](#19-self-check-quiz)

---

## 1. Vvpn in One Page

**Vvpn v1.0** is a small **Windows terminal app written in Go**. It lets you open **two kinds of Chrome windows at the same time**:

- a **WARP window**: its traffic goes through an encrypted **Cloudflare WARP** tunnel
- a **Direct window**: its traffic goes straight out through your normal internet

```mermaid
flowchart LR
    subgraph PC["Your Windows PC"]
        A["Chrome window: WARP<br/>(own profile)"]
        B["Chrome window: Direct<br/>(own profile)"]
        V["vvpn.exe<br/>(terminal UI + engine)"]
        S["sing-box.exe<br/>127.0.0.1:2081"]
    end
    A -- "SOCKS5 to 127.0.0.1:2081" --> S
    S -- "WireGuard, encrypted UDP" --> CF["Cloudflare WARP edge"]
    CF --> W1["Websites<br/>(see a Cloudflare IP)"]
    B -- "normal connection" --> ISP["Your ISP"]
    ISP --> W2["Websites<br/>(see your real IP)"]
    V -. "starts, stops, watches" .-> S
    V -. "launches" .-> A
    V -. "launches" .-> B
```

**The three modules** (from [PLAN.md §5](../PLAN.md#5-the-three-modules)):

| Module | What it does |
|---|---|
| **1. UI** | Turn the tunnel on/off, pick a Chrome instance and launch it |
| **2. Backend** | Makes it work: WARP account, sing-box config, runs sing-box, health checks, fail-closed logic, Chrome launching |
| **3. Live Log Viewer** | Shows every event: setup steps, connections, successes, errors |

**Key promises**
- **Zero cost.** Everything used is free.
- **No admin rights, no drivers.** Nothing changes your PC's network settings.
- **Fail-closed.** If the tunnel breaks, WARP windows **stop working** instead of silently using your real connection. You must turn the tunnel off by hand before turning it on again.

**Limitation to accept:** WARP exits from a Cloudflare data center **near you**, so websites usually still see **your country**. v1 gives you a *different IP and an encrypted path*, not a different country. (Why: [§5](#5-cloudflare-warp).)

---

## 2. Networking Basics You Need

### 2.1 IP addresses
Every device on a network has an **IP address**, like a street address.
- **Public IP:** what websites see (given by your ISP, or by Cloudflare when using WARP).
- **Private IP:** inside your home network (`192.168.x.x`, `10.x.x.x`, `172.16-31.x.x`).
- **`127.0.0.1` (localhost):** "this same computer". Traffic to it **never leaves your PC**.

### 2.2 Ports
One computer runs many network programs. A **port** (a number 1 to 65535) says **which program** on that computer should get the data.
- `127.0.0.1:2081` means "the program listening on port 2081 on this PC", which for us is **sing-box**.
- `127.0.0.1:9090` is sing-box's **Clash API** (a control/statistics interface).
- Websites use port `443` (HTTPS) and `80` (HTTP).

### 2.3 TCP and UDP
| | TCP | UDP |
|---|---|---|
| Style | Phone call: connect first, everything arrives in order | Postcards: just send, no guarantee |
| Used by | Web pages (HTTPS), most apps | Video calls, games, DNS, **WireGuard** |
| In Vvpn | Chrome to sing-box, and websites inside the tunnel | sing-box to Cloudflare (WireGuard on UDP port 2408) |

### 2.4 Packets and encryption
Data travels in small **packets**. Each packet says where it's from and where it's going. Anyone on the path (Wi-Fi owner, ISP) can see **who you talk to**, and can read the content if it isn't encrypted. HTTPS encrypts the **content** of a website visit, but the ISP still sees **which server** you connect to. A VPN tunnel hides that too (from the ISP, not from the VPN provider).

### 2.5 See it yourself
```powershell
ipconfig                                  # your private IP and adapters
netstat -ano | findstr LISTENING          # programs waiting on ports
curl.exe https://www.cloudflare.com/cdn-cgi/trace   # your public IP (ip=) and country (loc=)
```

🎬 Videos: **Network Ports Explained**, **VPN Explained** ([§18](#18-learning-resources-videos-and-docs)).

---

## 3. Proxy, VPN, Tunnel and SOCKS5

### 3.1 The three words
| Term | Simple meaning |
|---|---|
| **Proxy** | A middleman program. Your app says "please fetch this for me", and the proxy does it. **Per app**: only apps configured to use it are affected. |
| **VPN** | Usually **system-wide**: a virtual network adapter makes **all** your PC's traffic go through an encrypted link to a VPN server. |
| **Tunnel** | Packets wrapped inside other packets, usually encrypted. WireGuard is a tunnel protocol. |

**Vvpn combines them:** Chrome talks to a **local proxy** (sing-box), and sing-box sends that traffic through a **WireGuard tunnel** to WARP. Result: a VPN-quality encrypted path, but **only for the windows you choose**, with **no system-wide changes**.

### 3.2 SOCKS5
**SOCKS5** is a simple, common proxy protocol. The app connects to the proxy and says "connect me to `example.com` port 443", then the proxy relays the bytes.

```mermaid
sequenceDiagram
    participant C as Chrome (WARP window)
    participant S as sing-box :2081
    participant W as WARP tunnel
    participant E as example.com
    C->>S: Hello, I speak SOCKS5
    S-->>C: OK
    C->>S: CONNECT example.com:443 (hostname, not IP)
    S->>W: resolve example.com via DNS inside tunnel, open TCP
    W->>E: TCP connect (from a Cloudflare IP)
    S-->>C: Connected
    C->>E: HTTPS bytes (relayed through S and W)
```

**Important detail: who resolves the name?**
- If the **proxy** receives the **hostname** (as above), DNS happens at the proxy, **inside the tunnel**. ✅ No DNS leak.
- If the **app** looks up the IP first and only sends the IP, your DNS query goes to your ISP. ❌ DNS leak.
- In curl, `socks5h://` means "let the proxy resolve" (the **h** = hostname). Chrome with `--proxy-server=socks5://…` sends hostnames to the proxy.

🎬 Videos: **What is a Proxy Server?**, **Proxy vs VPN** ([§18](#18-learning-resources-videos-and-docs)).

---

## 4. WireGuard

### 4.1 What it is
**WireGuard** is a modern VPN tunnel protocol: small (~4,000 lines of code), fast, and built on modern cryptography. It runs over **UDP**.

### 4.2 Keys instead of passwords
Each side has a **key pair**:
- **Private key:** secret, never shared. (Yours is in `account.json`. **Protect it like a password.**)
- **Public key:** derived from the private key, safe to share.

You tell WireGuard: "my private key is X, the server's public key is Y". Only the right pair can talk. There are no usernames or passwords.

### 4.3 The parts of a WireGuard config (using your WARP profile)
```ini
[Interface]                 # ← YOU
PrivateKey = <secret>       # your private key
Address = 172.16.0.2/32     # your IP *inside* the tunnel
MTU = 1280                  # max packet size (smaller avoids fragmentation)

[Peer]                      # ← THE SERVER (Cloudflare)
PublicKey = bmXOC+F1...     # Cloudflare's public key
AllowedIPs = 0.0.0.0/0      # which destinations go through this peer ("everything")
Endpoint = engage.cloudflareclient.com:2408   # where to send the encrypted UDP packets
```

### 4.4 Handshake
When traffic starts, the two sides do a quick **handshake** (exchange of encrypted hello messages) to agree on session keys. It repeats every few minutes. If the handshake fails (wrong key, UDP blocked), **no traffic flows**, and that's one of the failures Vvpn detects.

```mermaid
sequenceDiagram
    participant You as sing-box (WireGuard client)
    participant CF as Cloudflare WARP server
    You->>CF: Handshake initiation (UDP 2408)
    CF-->>You: Handshake response
    Note over You,CF: Session keys agreed, encrypted data can flow
    You->>CF: Encrypted packets (your web traffic)
    CF-->>You: Encrypted replies
```

### 4.5 "Kernel/driver" vs "userspace" WireGuard
- The **official WireGuard app** installs a network driver and changes the whole PC (needs admin).
- **sing-box runs WireGuard in userspace**, inside its own process, with a software network stack. No driver, no admin, no system change. **This is why Vvpn doesn't need admin.**

### 4.6 The `reserved` bytes (WARP specific)
Cloudflare puts 3 extra bytes (from your account's *client ID*) in WireGuard packet headers. Some accounts need them to be correct, or the handshake silently fails. Setup: [01-setup-steps.md §6](../01-setup-steps.md#6-get-the-reserved-bytes).

🎬 Videos: **WireGuard Explained** (vpnMentor), optional deep dive: **Black Hat talk** ([§18](#18-learning-resources-videos-and-docs)).

---

## 5. Cloudflare WARP

### 5.1 What WARP is
**WARP** is Cloudflare's free service (part of the **1.1.1.1 app**) that tunnels your traffic to Cloudflare's network using a **WireGuard-based** protocol (newer official clients can also use a protocol called MASQUE).

### 5.2 Why no country choice
WARP sends you to the **nearest Cloudflare data center** (called a **colo**, e.g. `CMB` = Colombo, `SIN` = Singapore). It was designed for **privacy and speed**, **not** for changing location. There's no country picker on free WARP or paid WARP+. So:
- Websites see a **Cloudflare IP**, usually in **your own country**.
- A second WARP account would give a second tunnel in the **same** country.
- That's why v1 = **1 WARP tunnel + Direct** ([PLAN.md §3](../PLAN.md#3-feasibility-result-can-warp-give-two-countries)).

### 5.3 How Vvpn uses WARP without the official app
The official app would take over the **whole PC**. Instead:
1. **`wgcf`** (open-source tool) registers a **free WARP account** and writes a standard **WireGuard profile** (`wgcf-profile.conf`).
2. `vvpn warp import` copies the needed values into `data\warp\account.json`.
3. sing-box uses those values to connect **only for the WARP Chrome window**.

```mermaid
flowchart LR
    W["wgcf register / generate"] --> P["wgcf-profile.conf<br/>(private key, addresses, peer)"]
    P --> I["vvpn warp import"]
    I --> A["data/warp/account.json<br/>(secret)"]
    A --> G["sing-box config generator"]
    G --> C["data/runtime/sing-box.json"]
    C --> S["sing-box.exe run"]
```

> ⚠️ Using WARP through `wgcf` is **unofficial**. It's widely used, but Cloudflare could change things. Accepted for a personal tool.

### 5.4 The trace page (how we prove WARP is used)
`https://www.cloudflare.com/cdn-cgi/trace` returns lines like:
```
ip=104.28.xx.xx      ← your public IP as Cloudflare sees it
loc=LK               ← country code
colo=CMB             ← Cloudflare data center
warp=on              ← on/plus = through WARP, off = not through WARP
```
Vvpn's health checker reads this page **through the tunnel**. `warp=on` means healthy ([§11](#11-health-checks)).

---

## 6. DNS and DNS Leaks

### 6.1 What DNS does
Computers connect to **IP addresses**, and humans type **names**. **DNS** translates `example.com` → `93.184.x.x`. It's the "phone book of the internet".

```mermaid
flowchart LR
    A["Chrome wants example.com"] --> R["DNS resolver<br/>(e.g. 1.1.1.1)"]
    R --> Root["Root servers"] --> TLD[".com servers"] --> Auth["example.com's own DNS server"]
    Auth --> R --> A2["Answer: 93.184.x.x"]
```

### 6.2 Plain DNS vs DNS over HTTPS (DoH)
| | Plain DNS | DoH |
|---|---|---|
| Transport | UDP port 53, **readable by anyone on the path** | Inside HTTPS (port 443), **encrypted** |
| Who sees your lookups | ISP, Wi-Fi owner | Only the DNS provider |

### 6.3 What a DNS leak is
A **DNS leak** is when your web traffic goes through the tunnel, but your **DNS lookups go to your ISP**. The ISP then still learns which sites you visit.

### 6.4 Vvpn's DNS design
- Chrome sends the **hostname** to sing-box (SOCKS5). sing-box resolves it using **Cloudflare `1.1.1.1` over HTTPS, sent *through the WARP tunnel***.
- **Google `8.8.8.8` DoH** is a setting option.
- Why Cloudflare by default: WARP traffic is already inside Cloudflare's network, so this is the shortest, fastest path. M9 benchmarks both ([04-build-milestones.md M9](../04-build-milestones.md#m9-hardening-dns-benchmark-leak-tests)).
- You verify it with **dnsleaktest.com** in the WARP window: no ISP resolver should appear.

🎬 Videos: **How a DNS Server works**, **DNS over HTTPS in 2 Minutes** ([§18](#18-learning-resources-videos-and-docs)).

---

## 7. sing-box

### 7.1 What it is
**sing-box** is a free, open-source **network routing engine** (written in Go, GPL-3.0). It has no UI: it's a single program, `sing-box.exe`, that reads a **JSON config** and then:

```mermaid
flowchart LR
    IN["INBOUNDS<br/>how traffic enters<br/>(our: mixed proxy on 127.0.0.1:2081)"] --> RT["ROUTE<br/>rules decide where it goes<br/>(our: in-warp → warp, else reject)"]
    RT --> OUT["OUTBOUNDS / ENDPOINTS<br/>how traffic leaves<br/>(our: WireGuard endpoint 'warp')"]
    DNS["DNS<br/>(our: 1.1.1.1 DoH via warp)"] -.-> RT
    API["Clash API<br/>127.0.0.1:9090<br/>stats & control"] -.-> RT
```

Pinned version: **v1.14.10** (the config format changes between versions, so we fix one).

### 7.2 Vvpn's sing-box config, explained line by line
This is the shape the Go generator writes ([02-backend-design.md §4](../02-backend-design.md#4-sing-box-config-generator-internalsingbox)):

```jsonc
{
  "log": { "level": "info", "timestamp": true },      // every connection is logged → our live log viewer

  "dns": {
    "servers": [
      { "type": "https", "tag": "dns-main",
        "server": "1.1.1.1", "detour": "warp" }       // DoH to Cloudflare, sent THROUGH the tunnel
    ],
    "final": "dns-main",
    "strategy": "prefer_ipv4"
  },

  "inbounds": [
    { "type": "mixed", "tag": "in-warp",              // "mixed" = SOCKS5 + HTTP proxy on one port
      "listen": "127.0.0.1", "listen_port": 2081 }    // 127.0.0.1 only: other devices can't use it
  ],

  "endpoints": [
    { "type": "wireguard", "tag": "warp",             // the WARP tunnel (userspace WireGuard)
      "address": ["172.16.0.2/32"],                   // your in-tunnel IP (from wgcf)
      "private_key": "<secret>",
      "mtu": 1280,
      "peers": [{
        "address": "162.159.192.1", "port": 2408,     // Cloudflare's WARP server (IP, so no DNS needed to start)
        "public_key": "bmXOC+F1...",
        "allowed_ips": ["0.0.0.0/0"],
        "reserved": [0, 0, 0]                         // WARP-specific bytes (§4.6)
      }]
    }
  ],

  "outbounds": [ { "type": "direct", "tag": "direct" } ],

  "route": {
    "rules": [
      { "inbound": ["in-warp"], "outbound": "warp" }, // traffic from port 2081 → WARP tunnel
      { "action": "reject" }                          // anything else → refused (fail-closed)
    ]
  },

  "experimental": {
    "clash_api": { "external_controller": "127.0.0.1:9090", "secret": "<random>" }  // stats for the UI
  }
}
```

### 7.3 Commands you'll use
```powershell
.\bin\sing-box.exe version                         # check version and build tags
.\bin\sing-box.exe check -c data\runtime\sing-box.json   # validate a config (Vvpn always does this first)
.\bin\sing-box.exe run   -c data\runtime\sing-box.json   # start it (Vvpn does this for you)
```

### 7.4 The Clash API
A small local HTTP API. Vvpn reads `GET /connections` every second to show **upload/download speed** and **connection count** in the tunnel pane. It needs the header `Authorization: Bearer <secret>`.

📖 Docs and the learning path: [learning-path/01-download-and-read-docs.md](../../learning-path/01-download-and-read-docs.md), https://sing-box.sagernet.org/configuration/

---

## 8. Chrome: Processes, Profiles and Flags

### 8.1 Why tabs can't each have their own tunnel
Chrome uses many processes, but **one network process opens all connections** for a profile. Windows sees every tab's traffic as coming from the same process, so routing by process can't split tabs.

```mermaid
flowchart TB
    subgraph Instance["One Chrome instance (one profile)"]
        BP["Browser process (UI)"]
        R1["Renderer: tab 1"]
        R2["Renderer: tab 2"]
        R3["Renderer: tab 3"]
        NS["Network service<br/>(opens ALL connections)"]
        R1 --> NS
        R2 --> NS
        R3 --> NS
        BP --> NS
    end
    NS --> Net["Internet (or proxy)"]
```

**The solution:** run **separate Chrome instances**, each with its **own profile folder** and its **own proxy setting**. Each instance has its own network process and its own route. Details: [BROWSER_TABS_PLAN.md](../../BROWSER_TABS_PLAN.md).

### 8.2 Profiles
A **profile** = a folder with its own cookies, history, logins and settings. Vvpn uses **fresh profiles** in `data\profiles\<instance>` (decision 11). Your normal Chrome is never touched. You'll need to sign in again inside Vvpn windows, which is also a privacy plus.

### 8.3 The launch flags, explained
```text
chrome.exe
  --user-data-dir=<VvpnVPN>\data\profiles\warp-1     # use this profile folder → separate instance
  --proxy-server=socks5://127.0.0.1:2081             # send all traffic to sing-box
  --force-webrtc-ip-handling-policy=disable_non_proxied_udp  # stop WebRTC revealing your real IP
  --no-first-run --no-default-browser-check          # skip welcome screens
  --new-window https://www.cloudflare.com/cdn-cgi/trace      # open the trace page to show warp=on
```
The Direct instance uses `--no-proxy-server` instead.

### 8.4 Why this is fail-closed by design
A WARP window only knows "send everything to `127.0.0.1:2081`". If sing-box is stopped, that port is **closed**, and Chrome shows `ERR_PROXY_CONNECTION_FAILED`. It has **no way** to fall back to your real connection.

### 8.5 WebRTC
WebRTC (used by video calls in the browser) can try to find your real IP directly over UDP, bypassing the proxy. The flag above blocks that. Verify on browserleaks.com/webrtc.

📖 Read: **Inside look at modern web browser** (Chrome team) ([§18](#18-learning-resources-videos-and-docs)).

---

## 9. Vvpn Architecture (Putting It Together)

### 9.1 Components
```mermaid
flowchart TB
    subgraph VV["vvpn.exe (Go)"]
        TUI["internal/tui<br/>Bubble Tea UI<br/>(Module 1 + 3)"]
        ENG["internal/engine<br/>commands + events"]
        SET["settings"]
        WARP["warp"]
        SB["singbox<br/>config + process"]
        HL["health"]
        TN["tunnel<br/>state machine"]
        INS["instance<br/>Chrome launcher"]
        LB["logbus"]
        TUI -- "EnableTunnel, LaunchInstance..." --> ENG
        ENG -- "Events, Snapshot" --> TUI
        LB -- "log entries" --> TUI
        ENG --> SET & WARP & SB & HL & TN & INS
        SB --> LB
        HL --> LB
        TN --> LB
        INS --> LB
    end
    SB -- "start/stop, read stdout" --> SBX["sing-box.exe"]
    SB -- "Clash API" --> SBX
    HL -- "SOCKS5 probe" --> SBX
    INS -- "launch" --> CH["chrome.exe instances"]
```

**Rule:** the **engine** knows nothing about the UI. The UI only sends commands and shows events. (A web UI could be added later without touching the engine.)

### 9.2 What happens when you press `t` (enable tunnel)
```mermaid
sequenceDiagram
    actor U as You
    participant T as TUI
    participant E as Engine
    participant G as Config generator
    participant P as Process manager
    participant S as sing-box.exe
    participant H as Health checker
    U->>T: press t
    T->>E: EnableTunnel("warp")
    E->>E: state OFF → STARTING
    E->>G: build config (account + settings)
    G->>S: sing-box check -c config
    S-->>G: OK
    E->>P: start sing-box (hidden, job object)
    P->>S: sing-box run
    S-->>P: stdout lines → LogBus → log viewer
    P-->>E: port 2081 is open (ready)
    E->>H: start probing every 10 s
    H->>S: GET cdn-cgi/trace via SOCKS5
    S-->>H: warp=on, ip, loc, colo
    H-->>E: probe OK
    E->>E: state STARTING → ON
    E-->>T: event: ON + exit IP
    T-->>U: green ● ON
```

### 9.3 What happens when a WARP window loads a page
1. Chrome → SOCKS5 `CONNECT example.com:443` → sing-box (port 2081)
2. sing-box route rule: inbound `in-warp` → endpoint `warp`
3. sing-box resolves `example.com` via **1.1.1.1 DoH through the tunnel**
4. sing-box sends encrypted WireGuard UDP packets → Cloudflare → `example.com`
5. sing-box logs the connection → LogBus → live log viewer

### 9.4 What happens on failure
Covered next in [§10](#10-fail-closed-the-tunnel-state-machine).

---

## 10. Fail-Closed: The Tunnel State Machine

A **state machine** is a fixed list of states and the allowed moves between them. It makes behavior predictable and testable.

```mermaid
stateDiagram-v2
    [*] --> OFF
    OFF --> STARTING: press t (enable)
    STARTING --> ON: first health probe OK
    STARTING --> FAILED: config error / sing-box exits / no OK probe in 20 s
    ON --> FAILED: sing-box exits / 3 probes fail in a row
    ON --> OFF: press t (disable)
    STARTING --> OFF: press t (disable)
    FAILED --> OFF: press t (disable), the ONLY way out
    FAILED --> FAILED: enable is ignored
```

| State | sing-box | Port 2081 | WARP windows |
|---|---|---|---|
| OFF | stopped | closed | can't launch |
| STARTING | starting | opening | can't launch |
| ON | running | open | work ✅ |
| **FAILED** | **stopped** | **closed** | **show proxy error** (no leak) |

**Why latch in FAILED?** Your decision #4: *stop until I turn it off manually.* Auto-reconnect could hide problems and could leave you thinking you're protected when you're not.

Spec: [02-backend-design.md §7](../02-backend-design.md#7-tunnel-state-machine-internaltunnel).

---

## 11. Health Checks

**Goal:** prove the tunnel really works, not just that sing-box is running.

- Every **10 s**, Vvpn fetches `https://www.cloudflare.com/cdn-cgi/trace` **through the SOCKS5 port**, just like Chrome would.
- **Success** = HTTP 200 **and** `warp=on` (or `plus`). `warp=off` counts as a failure: traffic isn't going through WARP.
- **3 failures in a row** → FAILED.
- A separate **direct probe** (no proxy) shows your **real IP/country** in the UI for comparison.

Example log lines:
```
15:12:04 health  OK ip=104.28.x.x loc=LK colo=CMB warp=on 183ms
15:14:24 health  FAIL (1/3) context deadline exceeded
```
Spec: [02-backend-design.md §6](../02-backend-design.md#6-health-checker-internalhealth).

---

## 12. Logging and the Live Log Viewer

### 12.1 Where log lines come from
| Source | Examples |
|---|---|
| `vvpn` | app start, config generated, `check` OK, state changes |
| `singbox` | every inbound/outbound connection, DNS, handshake, errors (from sing-box's output) |
| `health` | each probe result |
| `warp` | account import, which endpoint IP was used |
| `chrome` | which Chrome path, launch, PID |

### 12.2 How it flows
```mermaid
flowchart LR
    S1["sing-box stdout/stderr"] --> LB["LogBus<br/>ring buffer (5000 lines)<br/>+ redaction of secrets"]
    S2["engine / health / chrome"] --> LB
    LB --> TUI["Live log viewer<br/>(filter, pause, search)"]
    LB --> F["data/logs/vvpn-YYYY-MM-DD.log<br/>(kept 14 days)"]
```
- **Ring buffer:** keeps only the newest 5000 lines in memory. Older ones roll off (the file keeps history).
- **Redaction:** the private key and API secret are replaced with `***` **before** anything is stored or shown.
- **Default level `info`** (decision 13): shows every connection. Use the viewer's filters to cut noise.

Specs: [02-backend-design.md §8](../02-backend-design.md#8-logbus-internallogbus), [03-tui-design.md §5](../03-tui-design.md#5-live-log-viewer-module-3-details).

---

## 13. Go Concepts Used in Vvpn

| Concept | What it is | Where Vvpn uses it |
|---|---|---|
| **Module** (`go.mod`) | A project with a name and dependency list | `github.com/RevoVog/Vvpn/VvpnVPN` |
| **Package** | A folder of Go files with one purpose | `internal/tunnel`, `internal/health`… |
| **`internal/`** | Packages only this module can import | All Vvpn code |
| **Struct + method** | Data type with functions attached | `Settings`, `Probe`, `Process` |
| **Interface** | A list of methods a type must have | `Engine` interface, so the UI depends only on methods |
| **Error values** | Functions return `(result, error)`; you check `if err != nil` | Everywhere |
| **Goroutine** | A lightweight concurrent function (`go f()`) | Reading sing-box output, health probing, the state machine loop |
| **Channel** | A pipe between goroutines (`chan T`) | Events to the UI, commands to the state machine |
| **`select`** | Wait on several channels at once | State machine loop: commands, probe results, timers, process exit |
| **`context`** | Cancel/timeout signal passed to functions | Stopping everything on quit, probe timeouts |
| **`os/exec`** | Start other programs | Running `sing-box.exe` and `chrome.exe` |
| **`net/http`** | HTTP client/server | Health probes, Clash API |
| **`golang.org/x/net/proxy`** | SOCKS5 dialer | Probing *through* the tunnel |
| **`golang.org/x/sys/windows`** | Windows system calls | **Job Object**: makes sing-box die if vvpn dies |
| **Build tags** (`//go:build windows`) | Compile a file only on some OSes | Windows-only code |
| **`testing`**, **golden files** | Unit tests; compare output with a saved "correct" file | Config generator, state machine |
| **`go test -race`** | Detects unsafe concurrent access | LogBus, state machine |

### 13.1 A tiny taste of goroutines + channels
```go
events := make(chan string)

go func() {                 // runs at the same time as main
    events <- "tunnel ON"   // send into the channel
}()

msg := <-events             // wait and receive
fmt.Println(msg)            // prints: tunnel ON
```

### 13.2 Windows Job Object (why it matters)
If `vvpn.exe` crashes, a normal child process (`sing-box.exe`) would **keep running** with the tunnel open. A **Job Object** with "kill on close" tells Windows: *when vvpn goes away, kill everything in this job.* So sing-box **never outlives** Vvpn (decision 12: stop the tunnel on quit).

🎬 Videos: **Go in 100 Seconds**, **Golang Tutorial for Beginners** (chapters listed in [§18](#18-learning-resources-videos-and-docs)).

---

## 14. Bubble Tea and the Elm Architecture

**Bubble Tea** is a Go library for terminal UIs. It follows the **Elm Architecture**, with three parts:

```mermaid
flowchart LR
    M["Model<br/>(all UI state)"] --> V["View()<br/>turns state into text"]
    V --> SCR["Terminal screen"]
    IN["Messages<br/>key presses, engine events,<br/>log lines, timers"] --> U["Update(msg)<br/>returns new Model (+ commands)"]
    U --> M
    U -. "tea.Cmd<br/>(async work, e.g. EnableTunnel)" .-> IN
```

1. **Model:** one struct holding everything the screen needs (tunnel status, instance list, log lines, which pane is focused).
2. **Update:** receives a **message** (key press, engine event, new log line) and returns the updated model. Slow work runs as a **command** (`tea.Cmd`) that later sends back a message, so the **UI never freezes**.
3. **View:** turns the model into a string (the screen). **Lip Gloss** adds colors and borders. **Bubbles** gives ready widgets (scrolling viewport, text input).

**Why TUI (not web):** no browser, no web server, great for live logs, and Bubble Tea is beginner-friendly ([03-tui-design.md §7](../03-tui-design.md#7-why-tui-and-not-web-ui-decision-note)).

🎬 Video: **Developing a Terminal App in Go with Bubble Tea** (chapters in [§18](#18-learning-resources-videos-and-docs)).

---

## 15. Files, Folders and Secrets

```text
D:\Vvpn\                          ← Git repo (docs + app)
├─ Plan\                          ← plan docs (you are here: Plan\Knowledge\)
├─ learning-path\                 ← sing-box learning
└─ VvpnVPN\                       ← THE APP (Go module)
   ├─ cmd\vvpn\main.go
   ├─ internal\...                ← Go packages
   ├─ bin\                        ← sing-box.exe, wgcf.exe        (NOT in Git)
   └─ data\                       ←                                (NOT in Git)
      ├─ settings.json            ← your settings (ports, DNS, instances)
      ├─ warp\account.json        ← 🔐 WARP private key
      ├─ warp\wgcf-account.toml   ← 🔐 WARP account token
      ├─ runtime\sing-box.json    ← 🔐 generated config (deleted when sing-box stops)
      ├─ profiles\<instance>\     ← Chrome profiles (cookies!)
      └─ logs\                    ← daily log files (secrets redacted)
```

**Rules**
- `bin\` and `data\` are **git-ignored**. Never commit or share them.
- Don't zip the whole `VvpnVPN` folder to share it: `data\` has your key. Share the **Git repo** instead.
- If a key leaks: run `wgcf register` again for a new account, then `vvpn warp import` again.

---

## 16. Security and Privacy: What Vvpn Does and Doesn't Protect

| Threat | Protected? | Why |
|---|---|---|
| Wi-Fi owner / ISP seeing which sites the **WARP window** visits | ✅ | Traffic and DNS are encrypted inside WireGuard |
| Websites seeing your **real IP** (WARP window) | ✅ | They see a Cloudflare IP |
| Websites seeing your **country** | ❌ | WARP exits near you |
| Cloudflare seeing your traffic metadata | ❌ | Cloudflare is the tunnel provider. You trust them instead of your ISP |
| Tracking by cookies/logins | ⚠️ Partly | Separate profiles per instance help. Logging in identifies you anyway |
| **Direct window** | ❌ by design | It's your normal connection |
| Tunnel failure leaking to direct | ✅ | Fail-closed: port closes, no fallback |
| Other programs on your PC using port 2081 | ⚠️ | Bound to 127.0.0.1 only. Chrome can't use SOCKS passwords. Accepted for personal use |
| WebRTC IP leak | ✅ (with flag) | Verify with browserleaks |
| Anonymity against strong adversaries | ❌ | WARP is not an anonymity network (that would be Tor) |

---

## 17. Glossary

| Term | Meaning |
|---|---|
| **Colo** | A Cloudflare data center (e.g. CMB, SIN) |
| **Clash API** | sing-box's local HTTP interface for stats and control |
| **DoH** | DNS over HTTPS: encrypted DNS |
| **Endpoint (sing-box)** | A two-way tunnel definition, like WireGuard |
| **Fail-closed** | On failure, block traffic instead of letting it go unprotected |
| **Golden file** | A saved "known good" output used in tests |
| **Inbound / Outbound** | Where traffic enters / leaves sing-box |
| **Instance** | One Chrome window set with its own profile and route |
| **Job Object** | Windows feature grouping processes so they can be killed together |
| **Localhost / 127.0.0.1** | This computer itself |
| **MTU** | Maximum packet size |
| **Peer** | The other side of a WireGuard tunnel (Cloudflare's server) |
| **Port** | Number identifying a program on a computer |
| **Profile (Chrome)** | A folder with separate cookies, history and settings |
| **Reserved bytes** | WARP-specific WireGuard header bytes |
| **Ring buffer** | Fixed-size list where new items push out the oldest |
| **SOCKS5 / socks5h** | Proxy protocol. `h` = proxy resolves hostnames (no DNS leak) |
| **State machine** | Fixed states and allowed transitions |
| **TUI** | Terminal User Interface |
| **TUN** | A virtual network adapter for system-wide VPNs (**not used** in v1) |
| **Userspace WireGuard** | WireGuard running inside a normal program, without a driver |
| **WARP** | Cloudflare's free WireGuard-based tunnel service |
| **wgcf** | Open-source tool that creates a WARP account and WireGuard profile |

---

## 18. Learning Resources (Videos and Docs)

> Video titles, channels and lengths were checked on YouTube on 2027-01-01. Chapter times are from the video descriptions.

### 18.1 Suggested watching order (about 2.5 hours for the essentials)

| # | Topic | Video | Length | Watch |
|---|---|---|---|---|
| 1 | VPN basics | [VPN (Virtual Private Network) Explained](https://www.youtube.com/watch?v=R-JUOpCgTZc) (PowerCert) | 7:11 | All |
| 2 | Ports | [Network Ports Explained](https://www.youtube.com/watch?v=g2fT-g9PX9o) (PowerCert) | 10:33 | All |
| 3 | Proxy | [What is a Proxy Server?](https://www.youtube.com/watch?v=5cPIukqXe5w) (PowerCert) | 4:43 | All |
| 4 | Proxy vs VPN | [Proxy vs VPN](https://www.youtube.com/watch?v=VhLoxxOrwIo) (Cybernews) | 6:32 | All |
| 5 | DNS | [How a DNS Server (Domain Name System) works](https://www.youtube.com/watch?v=mpQZVYPuDGU) (PowerCert) | 6:05 | All |
| 6 | DNS, quick | [DNS Explained in 100 Seconds](https://www.youtube.com/watch?v=UVR9lhUGAyU) (Fireship) | 2:16 | All |
| 7 | DoH | [DNS over HTTPS in 2 Minutes](https://www.youtube.com/watch?v=flnw78uhFkE) (Hussein Nasser) | 2:16 | All |
| 8 | DoH/DoT deeper | [DNS Encryption explained: DoT & DoH](https://www.youtube.com/watch?v=6hLHMA_tJ8k) (Christian Lempa) | 12:21 | Optional |
| 9 | WireGuard | [WireGuard Explained: The Fastest, Most Secure VPN Protocol](https://www.youtube.com/watch?v=Rrm6PnxtaUw) (vpnMentor) | 9:08 | All |
| 10 | WireGuard deep dive | [WireGuard: Next Generation Secure Network Tunnel](https://www.youtube.com/watch?v=88GyLoZbDNw) (Black Hat, by its creator) | 50:43 | Optional |
| 11 | WARP | [Is Cloudflare WARP a Real VPN?](https://www.youtube.com/watch?v=z0BsUvA93xE) (VPN Ninja) | 4:25 | All |
| 12 | Go overview | [Go in 100 Seconds](https://www.youtube.com/watch?v=446E-r0rXHI) (Fireship) | 2:30 | All |
| 13 | Go course | [Golang Tutorial for Beginners, Full Go Course](https://www.youtube.com/watch?v=yyUHQIec83I) (TechWorld with Nana) | 3:24:59 | Chapters below |
| 14 | Bubble Tea | [Developing a Terminal App in Go with Bubble Tea](https://www.youtube.com/watch?v=_gzypL-Qv-g) (package main) | 49:39 | Chapters below |

### 18.2 Chapters for the long videos

**Golang Tutorial for Beginners (TechWorld with Nana)**
| Time | Chapter | Priority |
|---|---|---|
| [02:47](https://www.youtube.com/watch?v=yyUHQIec83I&t=167s) | What is Go, why Go | ⭐ |
| [08:59](https://www.youtube.com/watch?v=yyUHQIec83I&t=539s) | Install Go and editor | ⭐ |
| [12:54](https://www.youtube.com/watch?v=yyUHQIec83I&t=774s) | First program, structure of a Go file | ⭐ |
| [22:02](https://www.youtube.com/watch?v=yyUHQIec83I&t=1322s) | Variables and constants | ⭐ |
| [33:43](https://www.youtube.com/watch?v=yyUHQIec83I&t=2023s) | Data types | ⭐ |
| [47:19](https://www.youtube.com/watch?v=yyUHQIec83I&t=2839s) | Pointers | ⭐ |
| [57:16](https://www.youtube.com/watch?v=yyUHQIec83I&t=3436s) | Arrays and slices | ⭐ |
| [1:11:12](https://www.youtube.com/watch?v=yyUHQIec83I&t=4272s) | Loops | ⭐ |
| [1:24:24](https://www.youtube.com/watch?v=yyUHQIec83I&t=5064s) | Conditionals | ⭐ |
| [1:54:02](https://www.youtube.com/watch?v=yyUHQIec83I&t=6842s) | Switch | |
| [1:58:37](https://www.youtube.com/watch?v=yyUHQIec83I&t=7117s) | Functions | ⭐ |
| [2:22:36](https://www.youtube.com/watch?v=yyUHQIec83I&t=8556s) | Packages | ⭐ |
| [2:37:16](https://www.youtube.com/watch?v=yyUHQIec83I&t=9436s) | Maps | ⭐ |
| [2:53:20](https://www.youtube.com/watch?v=yyUHQIec83I&t=10400s) | Structs | ⭐ |
| [3:02:15](https://www.youtube.com/watch?v=yyUHQIec83I&t=10935s) | **Goroutines and concurrency** | ⭐⭐ (core of Vvpn's backend) |

**Developing a Terminal App in Go with Bubble Tea (package main)**
| Time | Chapter | Priority |
|---|---|---|
| [03:00](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=180s) | Basics (Model / Update / View) | ⭐⭐ |
| [10:04](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=604s) | SQLite store | skip (not used in Vvpn) |
| [22:03](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=1323s) | List view | ⭐ (instances pane) |
| [31:55](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=1915s) | Lip Gloss styling | ⭐ |
| [39:15](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=2355s) | Text input and textarea | ⭐ (new-instance form) |
| [47:20](https://www.youtube.com/watch?v=_gzypL-Qv-g&t=2840s) | Working app | |

### 18.3 Reading (official docs and articles)

| Topic | Link |
|---|---|
| sing-box configuration (pinned v1.14.10) | https://sing-box.sagernet.org/configuration/ |
| sing-box WireGuard endpoint | https://sing-box.sagernet.org/configuration/endpoint/wireguard/ |
| sing-box mixed inbound | https://sing-box.sagernet.org/configuration/inbound/mixed/ |
| sing-box route rules | https://sing-box.sagernet.org/configuration/route/rule/ |
| sing-box DNS servers | https://sing-box.sagernet.org/configuration/dns/server/ |
| sing-box Clash API | https://sing-box.sagernet.org/configuration/experimental/clash-api/ |
| WireGuard home and quick start | https://www.wireguard.com/ , https://www.wireguard.com/quickstart/ |
| WireGuard whitepaper (deep) | https://www.wireguard.com/papers/wireguard.pdf |
| Cloudflare: announcing WARP | https://blog.cloudflare.com/1111-warp-better-vpn/ |
| Cloudflare Learning: What is DNS | https://www.cloudflare.com/learning/dns/what-is-dns/ |
| Cloudflare Learning: What is a VPN | https://www.cloudflare.com/learning/access-management/what-is-a-vpn/ |
| Cloudflare Learning: DoH vs DoT | https://www.cloudflare.com/learning/dns/dns-over-tls/ |
| wgcf (WARP account tool) | https://github.com/ViRb3/wgcf |
| SOCKS5 specification (RFC 1928) | https://www.rfc-editor.org/rfc/rfc1928 |
| Chrome: Inside look at modern web browser | https://developer.chrome.com/blog/inside-browser-part1 |
| Chromium proxy settings | https://chromium.googlesource.com/chromium/src/+/HEAD/net/docs/proxy.md |
| A Tour of Go (interactive) | https://go.dev/tour/ |
| Go by Example | https://gobyexample.com/ |
| Go `x/net/proxy` package | https://pkg.go.dev/golang.org/x/net/proxy |
| Bubble Tea (repo and basics tutorial) | https://github.com/charmbracelet/bubbletea , https://github.com/charmbracelet/bubbletea/tree/main/tutorials/basics |
| Lip Gloss / Bubbles | https://github.com/charmbracelet/lipgloss , https://github.com/charmbracelet/bubbles |
| Elm Architecture (concept) | https://guide.elm-lang.org/architecture/ |
| Windows Job Objects | https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects |
| GPL-3.0 license | https://www.gnu.org/licenses/gpl-3.0.html |

### 18.4 Hands-on practice (in this repo)
1. [learning-path/01-download-and-read-docs.md](../../learning-path/01-download-and-read-docs.md): install sing-box, read the docs
2. [SINGBOX_SETUP.md](../../SINGBOX_SETUP.md): first configs, Clash API, local proxy
3. [01-setup-steps.md](../01-setup-steps.md): WARP by hand + two Chrome windows (**the real proof before coding**)

---

## 19. Self-Check Quiz

Try to answer without looking. Answers are in the section shown.

1. Why does traffic to `127.0.0.1:2081` never leave your PC? ([§2](#2-networking-basics-you-need))
2. What's the difference between `socks5://` and `socks5h://` in curl, and why does it matter? ([§3](#3-proxy-vpn-tunnel-and-socks5))
3. Which WireGuard value must never be shared? ([§4](#4-wireguard))
4. Why can't WARP give you a Singapore IP if you're in Sri Lanka? ([§5](#5-cloudflare-warp))
5. What does `warp=off` in the trace mean when the tunnel is ON? ([§5](#5-cloudflare-warp), [§11](#11-health-checks))
6. What is a DNS leak, and how does Vvpn avoid it? ([§6](#6-dns-and-dns-leaks))
7. Name the three main parts of a sing-box config's traffic flow. ([§7](#7-sing-box))
8. Why can't two tabs in one Chrome window use different tunnels? ([§8](#8-chrome-processes-profiles-and-flags))
9. What makes a WARP window fail-closed even without any special code? ([§8.4](#84-why-this-is-fail-closed-by-design))
10. From FAILED, what's the only way back to ON? ([§10](#10-fail-closed-the-tunnel-state-machine))
11. Why does Vvpn use a Windows Job Object? ([§13.2](#132-windows-job-object-why-it-matters))
12. In Bubble Tea, where should slow work (like starting the tunnel) happen, and why? ([§14](#14-bubble-tea-and-the-elm-architecture))
13. Which folders must never be committed, and why? ([§15](#15-files-folders-and-secrets))

If you can answer all 13, you understand Vvpn v1.0. ➡ Next: [01-setup-steps.md](../01-setup-steps.md).
