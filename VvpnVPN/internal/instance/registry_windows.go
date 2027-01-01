//go:build windows

package instance

import "golang.org/x/sys/windows/registry"

func chromePathFromRegistry() (string, error) {
	k, err := registry.OpenKey(
		registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\chrome.exe`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return "", err
	}
	defer k.Close()

	val, _, err := k.GetStringValue("")
	return val, err
}
