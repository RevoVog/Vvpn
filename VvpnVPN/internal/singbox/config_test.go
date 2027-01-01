package singbox

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/settings"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/warp"
)

func testBuildInput(dns string) BuildInput {
	return BuildInput{
		Tunnel: settings.Tunnel{
			ID:           "warp",
			Name:         "Cloudflare WARP",
			Type:         "warp",
			Port:         2081,
			EndpointPort: 2408,
		},
		Account: warp.Account{
			PrivateKey:    "FAKE_PRIVATE_KEY_FOR_TESTING_ONLY_0000000000=",
			Addresses:     []string{"172.16.0.2/32", "2606:4700:110:8000::1/128"},
			PeerPublicKey: "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
			EndpointHost:  "engage.cloudflareclient.com",
			EndpointPort:  2408,
			Reserved:      []int{1, 2, 3},
			MTU:           1280,
		},
		EndpointIP:  "162.159.192.1",
		DNS:         dns,
		LogLevel:    "info",
		ClashPort:   9090,
		ClashSecret: "test-secret",
	}
}

func TestBuildConfigCloudflareAndGoogle(t *testing.T) {
	cases := []struct {
		dns    string
		wantIP string
	}{
		{"cloudflare", "1.1.1.1"},
		{"google", "8.8.8.8"},
	}

	for _, tc := range cases {
		t.Run(tc.dns, func(t *testing.T) {
			data, err := BuildConfig(testBuildInput(tc.dns))
			if err != nil {
				t.Fatalf("BuildConfig(%s) failed: %v", tc.dns, err)
			}

			var cfg Config
			if err := json.Unmarshal(data, &cfg); err != nil {
				t.Fatalf("output is not valid JSON: %v", err)
			}

			if len(cfg.DNS.Servers) != 1 || cfg.DNS.Servers[0].Server != tc.wantIP || cfg.DNS.Servers[0].Detour != "warp" {
				t.Errorf("unexpected DNS config: %+v", cfg.DNS)
			}
			if len(cfg.Inbounds) != 1 || cfg.Inbounds[0].Listen != "127.0.0.1" || cfg.Inbounds[0].ListenPort != 2081 {
				t.Errorf("unexpected inbound config: %+v", cfg.Inbounds)
			}
			if len(cfg.Route.Rules) != 2 || cfg.Route.Rules[0].Outbound != "warp" || cfg.Route.Rules[1].Action != "reject" {
				t.Errorf("config must be fail-closed: %+v", cfg.Route.Rules)
			}
			if cfg.Experimental.ClashAPI.ExternalController != "127.0.0.1:9090" {
				t.Errorf("clash API must bind to 127.0.0.1: %+v", cfg.Experimental.ClashAPI)
			}
			if !strings.Contains(string(data), "172.16.0.2/32") || strings.Contains(string(data), "2606:4700") {
				t.Errorf("v1 config must include IPv4 only")
			}

			// Deterministic output check.
			data2, err := BuildConfig(testBuildInput(tc.dns))
			if err != nil || !bytes.Equal(data, data2) {
				t.Errorf("BuildConfig output is not deterministic")
			}
		})
	}
}

func TestBuildConfigRejectsInvalidDNS(t *testing.T) {
	in := testBuildInput("invalid")
	if _, err := BuildConfig(in); err == nil {
		t.Fatal("expected error for invalid DNS, got nil")
	}
}

func TestRealSingboxCheckIfPresent(t *testing.T) {
	bin := filepath.Join("..", "..", "bin", "sing-box.exe")
	if _, err := os.Stat(bin); err != nil {
		t.Skip("sing-box.exe not present in bin/")
	}

	// Use a valid 32-byte base64 key for sing-box's WireGuard key validation.
	in := testBuildInput("cloudflare")
	in.Account.PrivateKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

	data, err := BuildConfig(in)
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "sing-box.json")
	if err := WriteConfig(cfgPath, data); err != nil {
		t.Fatal(err)
	}
	if err := Check(t.Context(), bin, cfgPath); err != nil {
		t.Fatalf("real sing-box v1.14.10 rejected generated config: %v\nconfig:\n%s", err, string(data))
	}
}
