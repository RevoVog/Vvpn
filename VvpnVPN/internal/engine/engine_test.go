package engine

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
)

func TestLaunchTunnelInstanceRefusedWhenOff(t *testing.T) {
	dir := t.TempDir()
	bus := logbus.New(100)
	mgr, err := New(dir, bus)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = mgr.Shutdown(ctx)
	}()

	err = mgr.LaunchInstance("warp-1")
	if err == nil {
		t.Fatal("expected error launching tunnel instance while tunnel is OFF")
	}
	if !strings.Contains(err.Error(), "OFF") {
		t.Errorf("unexpected error: %v", err)
	}

	// Add and remove instance round-trip.
	inst, err := mgr.AddInstance("Test WARP", "warp")
	if err != nil {
		t.Fatalf("AddInstance failed: %v", err)
	}
	if inst.ID != "test-warp" {
		t.Errorf("expected slug id test-warp, got %q", inst.ID)
	}
	if err := mgr.RemoveInstance(inst.ID); err != nil {
		t.Fatalf("RemoveInstance failed: %v", err)
	}
}
