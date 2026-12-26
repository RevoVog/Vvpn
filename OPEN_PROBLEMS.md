# Vvpn: Open Problems

> Everything we **don't know yet** or **haven't decided**, in one place.
> Source: [DISCUSSION_Simple.md](DISCUSSION_Simple.md) §3, §4, §9, plus [DISCUSSIONS.md](DISCUSSIONS.md) §5, §6.
> Update the **Status** column as problems get solved. Move solved ones to §6 with the answer.

> **Mode note (2026-12-26):** P1 to P3 apply to **App mode** (TUN + process rules). **Browser mode** ([BROWSER_TABS_PLAN.md](BROWSER_TABS_PLAN.md)) needs no TUN or process matching, so it avoids P1/P3/P12/P14 unless OpenVPN servers are used (then P1 still applies). New problems for it: P16 to P20 in §1.

**Status key:** 🔴 Blocking (design depends on it) · 🟠 Important · 🟡 Minor · ✅ Solved · ⬜ Not started

---

## 1. Summary Table

| ID | Problem | Type | Severity | Status | How we resolve it |
|---|---|---|---|---|---|
| P1 | Can sing-box send an app's traffic through an OpenVPN adapter, without OpenVPN taking over the whole PC? | Technical | 🔴 | ⬜ | Spike A |
| P2 | Can several OpenVPN connections (several countries) run at once on Windows? | Technical | 🔴 | ⬜ | Spike B |
| P3 | Does each app's DNS resolve through its own tunnel? | Technical | 🟠 | ⬜ | Spike C |
| P4 | Do HuntVPN and PublicVPNList offer a usable, free, no-account feed? | Research | 🟠 | ⬜ | Check their sites/API by hand |
| P5 | How do we keep unsafe `.ovpn` files from running code on the PC? | Security | 🟠 | ⬜ | Design a config allow-list |
| P6 | Free servers are unreliable and short-lived. How do we find a working one? | Product | 🟠 | ⬜ | Health check before connect |
| P7 | Privacy risk of volunteer servers | Security | 🟠 | ⬜ | Warn in UI, decide what apps are allowed |
| P8 | Does the user have to install OpenVPN and its driver? | Decision | 🟠 | ⬜ | Your answer (Q4) |
| P9 | Fallback if P1 or P2 fail | Decision | 🟠 | ⬜ | Your answer (Q1) |
| P10 | Tech stack / language for the app | Decision | 🟠 | ⬜ | Your answer (Q2) |
| P11 | What is the tool mainly used for (decides how much speed matters)? | Decision | 🟡 | ⬜ | Your answer (Q3) |
| P12 | Games and apps that launch helper processes or use anti-cheat | Technical | 🟡 | ⬜ | Test with your real apps |
| P13 | Terms of use and fair use of the VPN Gate feed | Legal | 🟡 | ⬜ | Read VPN Gate's terms, cache the list |
| P14 | Windows admin rights and Antivirus false positives | Technical | 🟡 | ⬜ | Run elevated, add folder exclusions |
| P15 | sing-box rule changes need a restart (open connections drop) | Technical | 🟡 | ⬜ | Accept for v1, document it |
| P16 | Do all tabs of a browser really share one network process? (assumed, not verified here) | Research | 🟠 | ⬜ | Browser Spike T1 |
| P17 | Do two browser instances with different `--proxy-server` ports really run side by side with different exit IPs? | Technical | 🔴 (browser mode) | ⬜ | Browser Spike T2 |
| P18 | DNS and WebRTC leaks inside proxied browser windows | Technical | 🟠 | ⬜ | Browser Spike T4 |
| P19 | Is a window set (profile) enough, or is true per-tab required in Chrome/Edge/Brave? Do "per-tab" Chrome extensions actually work? | Decision / Research | 🟠 | 🟢 Answered | Chrome, port-based, window-set is fine for v1 (2026-12-26). Revisit per-tab later. |
| P20 | RAM cost and usability of many browser profiles; how to keep tunnel windows visually distinct | Product | 🟡 | ⬜ | Only 2 tunnels + direct for v1, so low risk. Measure RAM in test. |

---

## 2. Blocking Technical Problems (Run These Spikes First)

### P1: OpenVPN adapter + sing-box per-app routing 🔴
**The idea:** run `openvpn.exe` so it creates a virtual adapter but does **not** change the PC's default route. sing-box then sends only the chosen app's traffic out through that adapter (a `direct` outbound bound to that adapter).

**What we don't know:**
- Does `--route-nopull` (ignore the server's "route everything through me" instruction) leave the adapter usable by sing-box?
- Does Windows need an **extra route** on that adapter (for example a high-metric default route) so bound traffic is accepted?
- Does binding to an adapter by name (`bind_interface`) behave correctly on Windows when TUN mode is also active (risk of loops)?

**Spike A, steps (by hand):**
1. Install OpenVPN. Download one VPN Gate config (for example a Japan server).
2. Connect with route pulling disabled. Confirm the normal PC IP is unchanged (check ipinfo.io).
3. Run sing-box TUN with one rule: `chrome.exe` → the OpenVPN adapter.
4. **Pass:** Chrome shows the Japan IP, while Firefox shows your real IP.
5. **Fail:** note the exact error or symptom. Try the extra-route fix once, then stop and switch to the fallback (P9).

---

### P2: Several OpenVPN connections at once 🔴
**What we don't know:**
- Can Windows run two or more OpenVPN processes together? Each needs its own virtual adapter. The TAP driver allows several adapters, but it needs setup (and OpenVPN's newer drivers behave differently).
- Do the adapters conflict (same subnet, same metric)?
- Do two VPN Gate servers from different countries stay connected together at all?

**Spike B (after P1 passes):** connect Japan and USA at once. Chrome → Japan, Firefox → USA, both showing the right IP at the same time.

---

### P3: DNS per app 🟠
**What we don't know:**
- Windows' DNS service does most lookups for apps, so a rule that names `chrome.exe` may never see Chrome's DNS queries.
- Can sing-box resolve names through the **same tunnel** as the app (so Japan-routed Chrome resolves in Japan)?
- Do IPv6 queries leak around the tunnel?

**Spike C:** open dnsleaktest.com in each browser. Pass = each browser shows resolvers from its own country only, with no home-ISP resolver.

---

## 3. Research Problems

### P4: Are HuntVPN and PublicVPNList usable? 🟠
Only VPN Gate's feed is **confirmed** (CSV with a base64 OpenVPN config in each row).
Still to check, by hand, for each site:
- [ ] Is there a documented API or export, or only web pages?
- [ ] Does it need an account, cookies or captchas? (We will not bypass any captcha or login. If it needs one, we skip that source.)
- [ ] Are the `.ovpn` links stable or short-lived?
- [ ] What do their terms say about automated downloads?
- [ ] Do the "checked" servers really connect when we try them?

**Decision rule:** start with VPN Gate only. Add the others only if they pass this checklist.

---

## 4. Security & Product Problems

### P5: Unsafe `.ovpn` files 🟠
An `.ovpn` file from a stranger can include commands (`up`, `down`, `script-security`, `plugin`, `route-up`…) that **run programs on your PC**.
- **Plan:** parse every config and **reject** any that contain script or plugin directives. Only allow a short list of known-safe options.
- **Open:** exactly which options to allow? (Cipher, auth, remote, proto, port, certs, compression.) Start from what VPN Gate's real configs contain, then trim.
- Test: feed the parser a deliberately malicious sample and confirm it is refused.

### P6: Servers die or are slow 🟠
- How do we pick a **working** server quickly? (A fast TCP/UDP reachability test, then try the handshake.)
- How many retries before telling the user it failed?
- Do we remember which servers worked yesterday? (Small local cache.)
- What happens to an app's traffic **while** the tunnel is down: blocked, or sent direct? (Default proposal: **blocked**.)

### P7: Privacy of volunteer servers 🟠
- VPN Gate servers commonly log for about 2 weeks. Directory "checks" don't audit operators.
- **Decide:** which apps may be assigned to these servers? Proposal: browsing and testing only, with a visible warning in the UI. Never banking or logins.
- Should the app warn per server when its log policy is long or unknown?

---

## 5. Decisions Needed From You

| ID | Question | Why it matters |
|---|---|---|
| P8 | Are you OK installing **OpenVPN** (free, admin once) next to sing-box? | Without it, the plan can't use these servers. |
| P9 | If P1 or P2 fail, is **one server at a time** acceptable for v1? | Decides whether we continue or redesign. |
| P10 | Which language/stack for the app? (PowerShell + Python for experiments, then C# or Python GUI?) | Decides how we build the selectors. |
| P11 | What will you use it for: browsing / gaming / downloads? | Speed of free servers is poor, so this sets expectations. |

---

## 6. Smaller Problems (Keep an Eye On)

- **P12: Helper processes and games.** Apps like Discord or launchers start extra exes. Each one needs its own rule or a folder-based rule. Anti-cheat may block VPN adapters. Test with your real apps.
- **P13: Feed etiquette.** VPN Gate is an academic project. Read its terms, cache the downloaded list (for example refresh every 10–30 minutes at most), and never poll rapidly.
- **P14: Admin and antivirus.** sing-box TUN needs an Administrator terminal. Unsigned exes can trigger Defender warnings. Fix with an exclusion for `learning-path\bin` only.
- **P15: Rule changes.** Editing the app list means regenerating the sing-box config and restarting it (about 1–2 seconds). Open downloads and calls on routed apps drop. Accept this for v1.

---

- **P16 to P20 (browser mode):** see [BROWSER_TABS_PLAN.md](BROWSER_TABS_PLAN.md) §7 to §9 for the proposed checks. Also open there: which browser you use, how many tunnels, and per-window vs per-tab.

---

## 7. Solved Problems (Move Items Here)

| ID | Problem | Answer | Date |
|---|---|---|---|
| ✅ | Can sing-box connect to OpenVPN servers directly? | **No.** OpenVPN must be a separate component. | 2026-12-26 |
| ✅ | Does VPN Gate have a machine-readable list? | **Yes**, a CSV feed with a base64 OpenVPN config in each row (log policy included). | 2026-12-26 |
| ✅ | Does sing-box support per-app routing on Windows? | **Yes**, via `process_name` rules. | 2026-12-13 |

---

## 8. Suggested Order of Work

```
P4 (research, 30 min) ─┐
                       ├─► P1 Spike A ─► P2 Spike B ─► P3 Spike C ─► decide design
P8/P9/P10/P11 (answer) ┘                      │
                                              └─ if P1 fails ─► fallback (one server, P9)
P5 + P6 + P7 are designed while building the fetcher (Phase 4 of the simple plan)
```

