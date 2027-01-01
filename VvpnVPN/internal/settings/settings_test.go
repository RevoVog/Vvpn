package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultsValid(t *testing.T) {
	s := Defaults()
	if err := s.Validate(); err != nil {
		t.Fatalf("Defaults() failed validation: %v", err)
	}
	if s.DNS != "cloudflare" {
		t.Errorf("expected default DNS cloudflare, got %q", s.DNS)
	}
	if s.ClashAPIPort != 9090 {
		t.Errorf("expected clash_api_port 9090, got %d", s.ClashAPIPort)
	}
}

func TestValidateRejectsDuplicatePorts(t *testing.T) {
	s := Defaults()
	s.Tunnels[0].Port = s.ClashAPIPort
	err := s.Validate()
	if err == nil {
		t.Fatal("expected error for duplicate port, got nil")
	}
	if !strings.Contains(err.Error(), "already used") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateRejectsTwoTunnels(t *testing.T) {
	s := Defaults()
	s.Tunnels = append(s.Tunnels, Tunnel{
		ID:           "warp2",
		Name:         "Second WARP",
		Type:         "warp",
		Port:         2082,
		EndpointPort: 2408,
	})
	err := s.Validate()
	if err == nil {
		t.Fatal("expected error for 2 tunnels, got nil")
	}
	if !strings.Contains(err.Error(), "only 1 tunnel") {
		t.Errorf("unexpected error message: %v", err)
	}
}

func TestValidateRejectsInvalidDNSAndInstanceTunnel(t *testing.T) {
	s := Defaults()
	s.DNS = "quad9"
	if err := s.Validate(); err == nil {
		t.Error("expected error for invalid dns")
	}

	s = Defaults()
	s.Instances[1].Tunnel = "missing"
	if err := s.Validate(); err == nil {
		t.Error("expected error for unknown instance tunnel")
	}

	s = Defaults()
	s.Tunnels[0].EndpointPort = 500 // < 1024 allowed for remote WARP endpoint
	if err := s.Validate(); err != nil {
		t.Errorf("expected remote endpoint_port 500 to be allowed, got %v", err)
	}
}

func TestLoadCreatesDefaultsAndRoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	s, err := Load(path)
	if err != nil {
		t.Fatalf("Load (create) failed: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected settings.json to be created: %v", err)
	}

	s.DNS = "google"
	if err := Save(path, s); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load (reload) failed: %v", err)
	}
	if loaded.DNS != "google" {
		t.Errorf("expected reloaded DNS google, got %q", loaded.DNS)
	}
}

func TestLoadRejectsCorruptJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte("{bad json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for corrupt JSON, got nil")
	}
}
