package health

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// Probe holds the result of a single connectivity check against /cdn-cgi/trace.
type Probe struct {
	OK      bool
	IP      string
	Loc     string
	Colo    string
	Warp    string // "on" | "plus" | "off"
	Latency time.Duration
	Err     string
	At      time.Time
}

// ParseTrace parses Cloudflare's newline-delimited "key=value" trace output.
func ParseTrace(body string) map[string]string {
	out := make(map[string]string)
	for _, raw := range strings.Split(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])
		out[key] = val
	}
	return out
}

// ProbeTunnel fetches targetURL through the SOCKS5 proxy at socksAddr.
// It succeeds only if the response is HTTP 200 and trace reports warp=on or warp=plus.
func ProbeTunnel(ctx context.Context, socksAddr, targetURL string, timeout time.Duration) Probe {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	dialer, err := proxy.SOCKS5("tcp", socksAddr, nil, proxy.Direct)
	if err != nil {
		return Probe{OK: false, Err: fmt.Sprintf("socks5 dialer: %v", err), At: time.Now()}
	}
	ctxDialer, ok := dialer.(proxy.ContextDialer)
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if ok {
				return ctxDialer.DialContext(dctx, network, addr)
			}
			return dialer.Dial(network, addr)
		},
	}
	return runProbe(ctx, tr, targetURL, timeout, true)
}

// ProbeDirect fetches targetURL without using any proxy (ignores environment proxies).
func ProbeDirect(ctx context.Context, targetURL string, timeout time.Duration) Probe {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	tr := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
	}
	return runProbe(ctx, tr, targetURL, timeout, false)
}

func runProbe(ctx context.Context, tr *http.Transport, targetURL string, timeout time.Duration, requireWarp bool) Probe {
	start := time.Now()
	pCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	defer tr.CloseIdleConnections()

	client := &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}

	req, err := http.NewRequestWithContext(pCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return Probe{OK: false, Err: err.Error(), Latency: time.Since(start), At: time.Now()}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Probe{OK: false, Err: err.Error(), Latency: time.Since(start), At: time.Now()}
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	latency := time.Since(start)
	if err != nil {
		return Probe{OK: false, Err: err.Error(), Latency: latency, At: time.Now()}
	}
	if resp.StatusCode != http.StatusOK {
		return Probe{OK: false, Err: fmt.Sprintf("HTTP %d", resp.StatusCode), Latency: latency, At: time.Now()}
	}

	fields := ParseTrace(string(bodyBytes))
	p := Probe{
		OK:      true,
		IP:      fields["ip"],
		Loc:     fields["loc"],
		Colo:    fields["colo"],
		Warp:    fields["warp"],
		Latency: latency,
		At:      time.Now(),
	}

	if requireWarp {
		w := strings.ToLower(p.Warp)
		if w != "on" && w != "plus" {
			p.OK = false
			p.Err = fmt.Sprintf("not going through WARP (warp=%q)", p.Warp)
		}
	}
	return p
}
