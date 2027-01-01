package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/warp"
)

const (
	appVersion         = "0.0.0"
	expectedSingboxVer = "1.14.10"
)

func main() {
	global := flag.NewFlagSet("vvpn", flag.ContinueOnError)
	dataDir := global.String("data", "data", "directory for runtime settings, account, profiles, and logs")
	if err := global.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}

	args := global.Args()
	if len(args) == 0 {
		fmt.Printf("vvpn %s (expects sing-box %s)\n", appVersion, expectedSingboxVer)
		fmt.Println("TUI is not built yet. Try: vvpn version | vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]")
		return
	}

	switch args[0] {
	case "version":
		fmt.Printf("vvpn %s (expects sing-box %s)\n", appVersion, expectedSingboxVer)
	case "warp":
		if err := runWarpCmd(*dataDir, args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", args[0])
		os.Exit(1)
	}
}

func runWarpCmd(dataDir string, args []string) error {
	if len(args) < 1 || args[0] != "import" {
		return fmt.Errorf("usage: vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]")
	}

	var profilePath string
	var reservedStr string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--reserved", "-reserved":
			if i+1 >= len(args) {
				return fmt.Errorf("missing value for --reserved")
			}
			i++
			reservedStr = args[i]
		default:
			if len(args[i]) > len("--reserved=") && args[i][:len("--reserved=")] == "--reserved=" {
				reservedStr = args[i][len("--reserved="):]
			} else if len(args[i]) > len("-reserved=") && args[i][:len("-reserved=")] == "-reserved=" {
				reservedStr = args[i][len("-reserved="):]
			} else if profilePath == "" {
				profilePath = args[i]
			} else {
				return fmt.Errorf("usage: vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]")
			}
		}
	}
	if profilePath == "" {
		return fmt.Errorf("usage: vvpn warp import <wgcf-profile.conf> [--reserved a,b,c]")
	}

	acct, err := warp.ParseProfileFile(profilePath)
	if err != nil {
		return err
	}
	if reservedStr != "" {
		res, err := warp.ParseReserved(reservedStr)
		if err != nil {
			return err
		}
		acct.Reserved = res
	}

	outPath := filepath.Join(dataDir, "warp", "account.json")
	if err := warp.Save(outPath, acct); err != nil {
		return err
	}

	// Print summary without ever printing the private key.
	fmt.Printf("Imported WARP account -> %s\n", outPath)
	fmt.Printf("  addresses: %v\n", acct.Addresses)
	fmt.Printf("  endpoint:  %s:%d\n", acct.EndpointHost, acct.EndpointPort)
	fmt.Printf("  mtu:       %d\n", acct.MTU)
	if len(acct.Reserved) == 3 {
		fmt.Printf("  reserved:  %v\n", acct.Reserved)
	}
	return nil
}
