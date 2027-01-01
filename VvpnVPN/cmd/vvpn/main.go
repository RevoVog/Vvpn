package main

import (
	"fmt"
	"os"
)

const (
	appVersion            = "0.0.0"
	expectedSingboxVer    = "1.14.10"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Printf("vvpn %s (expects sing-box %s)\n", appVersion, expectedSingboxVer)
		fmt.Println("TUI is not built yet. Try: vvpn version")
		return
	}

	switch os.Args[1] {
	case "version":
		fmt.Printf("vvpn %s (expects sing-box %s)\n", appVersion, expectedSingboxVer)
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		os.Exit(1)
	}
}
