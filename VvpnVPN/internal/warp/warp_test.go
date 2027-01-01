package warp

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParseProfileFile(t *testing.T) {
	acct, err := ParseProfileFile(filepath.Join("testdata", "sample-profile.conf"))
	if err != nil {
		t.Fatalf("ParseProfileFile failed: %v", err)
	}
	if acct.PrivateKey != "FAKE_PRIVATE_KEY_FOR_TESTING_ONLY_0000000000=" {
		t.Errorf("unexpected private key")
	}
	if len(acct.Addresses) != 2 {
		t.Fatalf("expected 2 addresses, got %d", len(acct.Addresses))
	}
	v4, err := acct.IPv4Address()
	if err != nil || v4 != "172.16.0.2/32" {
		t.Errorf("expected IPv4 172.16.0.2/32, got %q (err=%v)", v4, err)
	}
	if acct.EndpointHost != "engage.cloudflareclient.com" || acct.EndpointPort != 2408 {
		t.Errorf("unexpected endpoint: %s:%d", acct.EndpointHost, acct.EndpointPort)
	}
	if acct.MTU != 1280 {
		t.Errorf("expected MTU 1280, got %d", acct.MTU)
	}
	if strings.Contains(acct.String(), acct.PrivateKey) {
		t.Error("Account.String() leaked PrivateKey!")
	}
}

func TestParseProfileMissingFields(t *testing.T) {
	_, err := ParseProfile(strings.NewReader("[Interface]\nAddress = 172.16.0.2/32\n"))
	if err == nil {
		t.Fatal("expected error for missing private key, got nil")
	}

	_, err = ParseProfile(strings.NewReader("[Interface]\nPrivateKey = abc\nAddress = 172.16.0.2/32\n[Peer]\nPublicKey = def\n"))
	if err == nil {
		t.Fatal("expected error for missing endpoint, got nil")
	}
}

func TestParseReserved(t *testing.T) {
	r, err := ParseReserved("123, 45, 67")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(r) != 3 || r[0] != 123 || r[1] != 45 || r[2] != 67 {
		t.Errorf("unexpected reserved: %v", r)
	}

	for _, bad := range []string{"1,2", "1,2,3,4", "1,2,256", "-1,2,3", "a,b,c"} {
		if _, err := ParseReserved(bad); err == nil {
			t.Errorf("expected error for %q, got nil", bad)
		}
	}
}

func TestSaveAndLoadAccount(t *testing.T) {
	acct, err := ParseProfileFile(filepath.Join("testdata", "sample-profile.conf"))
	if err != nil {
		t.Fatal(err)
	}
	acct.Reserved = []int{10, 20, 30}

	path := filepath.Join(t.TempDir(), "warp", "account.json")
	if err := Save(path, acct); err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.EndpointHost != acct.EndpointHost || len(loaded.Reserved) != 3 || loaded.Reserved[2] != 30 {
		t.Errorf("round-trip mismatch: %s", loaded)
	}
}
