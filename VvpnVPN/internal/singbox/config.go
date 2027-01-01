package singbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/settings"
	"github.com/RevoVog/Vvpn/VvpnVPN/internal/warp"
)

// DefaultEndpointIP is the fallback IPv4 address for engage.cloudflareclient.com.
const DefaultEndpointIP = "162.159.192.1"

// BuildInput holds all parameters needed to generate a sing-box v1.14.10 config.
type BuildInput struct {
	Tunnel      settings.Tunnel
	Account     warp.Account
	EndpointIP  string // resolved IPv4 of Account.EndpointHost
	DNS         string // "cloudflare" | "google"
	LogLevel    string
	ClashPort   int
	ClashSecret string
}

// Config is the top-level sing-box v1.14.10 JSON configuration.
type Config struct {
	Log          logConfig          `json:"log"`
	DNS          dnsConfig          `json:"dns"`
	Inbounds     []mixedInbound     `json:"inbounds"`
	Endpoints    []wireguardEndp    `json:"endpoints"`
	Outbounds    []directOutbound   `json:"outbounds"`
	Route        routeConfig        `json:"route"`
	Experimental experimentalConfig `json:"experimental"`
}

type logConfig struct {
	Level     string `json:"level"`
	Timestamp bool   `json:"timestamp"`
}

type dnsConfig struct {
	Servers  []dnsServer `json:"servers"`
	Final    string      `json:"final"`
	Strategy string      `json:"strategy"`
}

type dnsServer struct {
	Type   string `json:"type"`
	Tag    string `json:"tag"`
	Server string `json:"server"`
	Detour string `json:"detour"`
}

type mixedInbound struct {
	Type       string `json:"type"`
	Tag        string `json:"tag"`
	Listen     string `json:"listen"`
	ListenPort int    `json:"listen_port"`
}

type wireguardEndp struct {
	Type       string          `json:"type"`
	Tag        string          `json:"tag"`
	Address    []string        `json:"address"`
	PrivateKey string          `json:"private_key"`
	MTU        int             `json:"mtu"`
	Peers      []wireguardPeer `json:"peers"`
}

type wireguardPeer struct {
	Address    string   `json:"address"`
	Port       int      `json:"port"`
	PublicKey  string   `json:"public_key"`
	AllowedIPs []string `json:"allowed_ips"`
	Reserved   []int    `json:"reserved,omitempty"`
}

type directOutbound struct {
	Type string `json:"type"`
	Tag  string `json:"tag"`
}

type routeConfig struct {
	Rules []routeRule `json:"rules"`
}

type routeRule struct {
	Inbound  []string `json:"inbound,omitempty"`
	Outbound string   `json:"outbound,omitempty"`
	Action   string   `json:"action,omitempty"`
}

type experimentalConfig struct {
	ClashAPI clashAPIConfig `json:"clash_api"`
}

type clashAPIConfig struct {
	ExternalController string `json:"external_controller"`
	Secret             string `json:"secret"`
}

// BuildConfig builds a deterministic, fail-closed sing-box v1.14.10 JSON config.
func BuildConfig(in BuildInput) ([]byte, error) {
	if err := in.Account.Validate(); err != nil {
		return nil, fmt.Errorf("invalid warp account: %w", err)
	}
	if strings.TrimSpace(in.Tunnel.ID) == "" {
		return nil, errors.New("missing tunnel id")
	}
	if in.Tunnel.Port < 1024 || in.Tunnel.Port > 65535 {
		return nil, fmt.Errorf("invalid tunnel port %d", in.Tunnel.Port)
	}
	if in.ClashPort < 1024 || in.ClashPort > 65535 {
		return nil, fmt.Errorf("invalid clash_api port %d", in.ClashPort)
	}

	v4, err := in.Account.IPv4Address()
	if err != nil {
		return nil, err
	}

	dnsIP := "1.1.1.1"
	switch in.DNS {
	case "", "cloudflare":
		dnsIP = "1.1.1.1"
	case "google":
		dnsIP = "8.8.8.8"
	default:
		return nil, fmt.Errorf("unsupported dns %q: must be \"cloudflare\" or \"google\"", in.DNS)
	}

	endpointIP := strings.TrimSpace(in.EndpointIP)
	if endpointIP == "" {
		return nil, errors.New("missing endpoint IP")
	}

	endpointPort := in.Tunnel.EndpointPort
	if endpointPort == 0 {
		endpointPort = in.Account.EndpointPort
	}
	if endpointPort < 1 || endpointPort > 65535 {
		return nil, fmt.Errorf("invalid endpoint port %d", endpointPort)
	}

	logLevel := strings.ToLower(strings.TrimSpace(in.LogLevel))
	if logLevel == "" {
		logLevel = "info"
	}

	mtu := in.Account.MTU
	if mtu == 0 {
		mtu = warp.DefaultMTU
	}

	inboundTag := "in-" + in.Tunnel.ID
	endpointTag := in.Tunnel.ID

	cfg := Config{
		Log: logConfig{
			Level:     logLevel,
			Timestamp: true,
		},
		DNS: dnsConfig{
			Servers: []dnsServer{
				{
					Type:   "https",
					Tag:    "dns-main",
					Server: dnsIP,
					Detour: endpointTag,
				},
			},
			Final:    "dns-main",
			Strategy: "prefer_ipv4",
		},
		Inbounds: []mixedInbound{
			{
				Type:       "mixed",
				Tag:        inboundTag,
				Listen:     "127.0.0.1",
				ListenPort: in.Tunnel.Port,
			},
		},
		Endpoints: []wireguardEndp{
			{
				Type:       "wireguard",
				Tag:        endpointTag,
				Address:    []string{v4},
				PrivateKey: in.Account.PrivateKey,
				MTU:        mtu,
				Peers: []wireguardPeer{
					{
						Address:    endpointIP,
						Port:       endpointPort,
						PublicKey:  in.Account.PeerPublicKey,
						AllowedIPs: []string{"0.0.0.0/0"},
						Reserved:   in.Account.Reserved,
					},
				},
			},
		},
		Outbounds: []directOutbound{
			{Type: "direct", Tag: "direct"},
		},
		Route: routeConfig{
			Rules: []routeRule{
				{Inbound: []string{inboundTag}, Outbound: endpointTag},
				{Action: "reject"}, // fail-closed: nothing else allowed
			},
		},
		Experimental: experimentalConfig{
			ClashAPI: clashAPIConfig{
				ExternalController: fmt.Sprintf("127.0.0.1:%d", in.ClashPort),
				Secret:             in.ClashSecret,
			},
		},
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal sing-box config: %w", err)
	}
	return append(data, '\n'), nil
}

// ResolveEndpointIP resolves host to an IPv4 address. If resolution fails, it
// returns DefaultEndpointIP and usedFallback=true.
func ResolveEndpointIP(ctx context.Context, host string) (ip string, usedFallback bool) {
	host = strings.TrimSpace(host)
	if parsed := net.ParseIP(host); parsed != nil && parsed.To4() != nil {
		return parsed.To4().String(), false
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err == nil {
		for _, a := range addrs {
			if v4 := a.IP.To4(); v4 != nil {
				return v4.String(), false
			}
		}
	}
	return DefaultEndpointIP, true
}

// RandomSecret returns a hex-encoded 16-byte random secret for the Clash API.
func RandomSecret() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate clash secret: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// WriteConfig writes config JSON to path with restricted permissions.
func WriteConfig(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create runtime dir: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write sing-box config: %w", err)
	}
	return nil
}

// Check runs `<singboxPath> check -c <cfgPath>` and returns its error output on failure.
func Check(ctx context.Context, singboxPath, cfgPath string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(checkCtx, singboxPath, "check", "-c", cfgPath)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("sing-box check failed: %s", msg)
	}
	return nil
}
