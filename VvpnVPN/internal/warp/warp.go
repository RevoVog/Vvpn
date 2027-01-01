package warp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// DefaultMTU is the recommended MTU for Cloudflare WARP over WireGuard.
const DefaultMTU = 1280

// Account stores the WireGuard parameters imported from a wgcf profile.
// PrivateKey is secret and must never be logged or printed.
type Account struct {
	PrivateKey    string   `json:"private_key"`
	Addresses     []string `json:"addresses"`
	PeerPublicKey string   `json:"peer_public_key"`
	EndpointHost  string   `json:"endpoint_host"`
	EndpointPort  int      `json:"endpoint_port"`
	Reserved      []int    `json:"reserved"`
	MTU           int      `json:"mtu"`
}

// String returns a safe, redacted representation without the private key.
func (a Account) String() string {
	return fmt.Sprintf("Account{addresses=%v endpoint=%s:%d mtu=%d reserved=%v private_key=***}",
		a.Addresses, a.EndpointHost, a.EndpointPort, a.MTU, a.Reserved)
}

// IPv4Address returns the first IPv4 address (with CIDR mask) from Addresses.
func (a Account) IPv4Address() (string, error) {
	for _, raw := range a.Addresses {
		addr := strings.TrimSpace(raw)
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		ip, _, err := net.ParseCIDR(host)
		if err != nil {
			ip = net.ParseIP(host)
		}
		if ip != nil && ip.To4() != nil {
			if !strings.Contains(addr, "/") {
				return ip.To4().String() + "/32", nil
			}
			return addr, nil
		}
	}
	return "", errors.New("no IPv4 address found in WARP account")
}

// Validate checks that the Account has all required fields in valid ranges.
func (a Account) Validate() error {
	if strings.TrimSpace(a.PrivateKey) == "" {
		return errors.New("missing private_key")
	}
	if len(a.Addresses) == 0 {
		return errors.New("missing addresses")
	}
	if _, err := a.IPv4Address(); err != nil {
		return err
	}
	if strings.TrimSpace(a.PeerPublicKey) == "" {
		return errors.New("missing peer_public_key")
	}
	if strings.TrimSpace(a.EndpointHost) == "" {
		return errors.New("missing endpoint_host")
	}
	if a.EndpointPort < 1 || a.EndpointPort > 65535 {
		return fmt.Errorf("invalid endpoint_port %d: must be between 1 and 65535", a.EndpointPort)
	}
	if len(a.Reserved) != 0 && len(a.Reserved) != 3 {
		return fmt.Errorf("invalid reserved length %d: must be 0 or 3 integers", len(a.Reserved))
	}
	for i, v := range a.Reserved {
		if v < 0 || v > 255 {
			return fmt.Errorf("reserved[%d]=%d out of range (0..255)", i, v)
		}
	}
	if a.MTU < 0 || a.MTU > 9000 {
		return fmt.Errorf("invalid mtu %d", a.MTU)
	}
	return nil
}

// ParseReserved parses a comma-separated list of 3 byte values (e.g. "123,45,67").
func ParseReserved(s string) ([]int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) != 3 {
		return nil, fmt.Errorf("reserved must contain exactly 3 comma-separated integers (got %d)", len(parts))
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || n > 255 {
			return nil, fmt.Errorf("invalid reserved value %q: must be 0..255", strings.TrimSpace(p))
		}
		out[i] = n
	}
	return out, nil
}

// ParseProfile parses an INI-style wgcf-profile.conf file into an Account.
func ParseProfile(r io.Reader) (Account, error) {
	var acct Account
	acct.MTU = DefaultMTU

	scanner := bufio.NewScanner(r)
	section := ""

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:eq]))
		val := strings.TrimSpace(line[eq+1:])

		switch section {
		case "interface":
			switch key {
			case "privatekey":
				acct.PrivateKey = val
			case "address":
				for _, part := range strings.Split(val, ",") {
					addr := strings.TrimSpace(part)
					if addr != "" {
						acct.Addresses = append(acct.Addresses, addr)
					}
				}
			case "mtu":
				n, err := strconv.Atoi(val)
				if err != nil {
					return Account{}, fmt.Errorf("invalid MTU %q: %w", val, err)
				}
				acct.MTU = n
			}
		case "peer":
			switch key {
			case "publickey":
				acct.PeerPublicKey = val
			case "endpoint":
				host, portStr, err := net.SplitHostPort(val)
				if err != nil {
					return Account{}, fmt.Errorf("invalid Endpoint %q: %w", val, err)
				}
				port, err := strconv.Atoi(portStr)
				if err != nil {
					return Account{}, fmt.Errorf("invalid Endpoint port %q: %w", portStr, err)
				}
				acct.EndpointHost = host
				acct.EndpointPort = port
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Account{}, fmt.Errorf("read profile: %w", err)
	}
	if acct.MTU == 0 {
		acct.MTU = DefaultMTU
	}
	if err := acct.Validate(); err != nil {
		return Account{}, fmt.Errorf("invalid wgcf profile: %w", err)
	}
	return acct, nil
}

// ParseProfileFile opens and parses a wgcf-profile.conf file on disk.
func ParseProfileFile(path string) (Account, error) {
	f, err := os.Open(path)
	if err != nil {
		return Account{}, fmt.Errorf("open profile %q: %w", path, err)
	}
	defer f.Close()
	return ParseProfile(f)
}

// Load reads an Account JSON file from path.
func Load(path string) (Account, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Account{}, err
	}
	var acct Account
	if err := json.Unmarshal(data, &acct); err != nil {
		return Account{}, fmt.Errorf("parse account %q: %w", path, err)
	}
	if acct.MTU == 0 {
		acct.MTU = DefaultMTU
	}
	if err := acct.Validate(); err != nil {
		return Account{}, fmt.Errorf("invalid account %q: %w", path, err)
	}
	return acct, nil
}

// Save validates and writes an Account atomically to path with restricted permissions.
func Save(path string, acct Account) error {
	if acct.MTU == 0 {
		acct.MTU = DefaultMTU
	}
	if err := acct.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create warp dir: %w", err)
	}
	data, err := json.MarshalIndent(acct, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal account: %w", err)
	}
	data = append(data, '\n')

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write temp account: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace account: %w", err)
	}
	return nil
}
