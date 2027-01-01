package instance

import (
	"strings"
	"testing"
)

func TestBuildArgsDirect(t *testing.T) {
	args := BuildArgs(`D:\Vvpn\VvpnVPN\data\profiles\my direct`, 0, true, "")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--no-proxy-server") {
		t.Errorf("expected --no-proxy-server in direct args: %v", args)
	}
	if strings.Contains(joined, "--proxy-server=") {
		t.Errorf("did not expect --proxy-server in direct args: %v", args)
	}
	if args[0] != `--user-data-dir=D:\Vvpn\VvpnVPN\data\profiles\my direct` {
		t.Errorf("expected spaces preserved in single arg, got %q", args[0])
	}
}

func TestBuildArgsTunnel(t *testing.T) {
	args := BuildArgs(`D:\Vvpn\VvpnVPN\data\profiles\warp-1`, 2081, false, "https://www.cloudflare.com/cdn-cgi/trace")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "--proxy-server=socks5://127.0.0.1:2081") {
		t.Errorf("expected SOCKS5 proxy flag: %v", args)
	}
	if !strings.Contains(joined, "--force-webrtc-ip-handling-policy=disable_non_proxied_udp") {
		t.Errorf("expected WebRTC protection flag: %v", args)
	}
}

func TestSlugifyID(t *testing.T) {
	if got := SlugifyID("  Work WARP #2! "); got != "work-warp-2" {
		t.Errorf("got %q, want %q", got, "work-warp-2")
	}
	if got := SlugifyID("!!!"); got != "instance" {
		t.Errorf("got %q, want %q", got, "instance")
	}
}
