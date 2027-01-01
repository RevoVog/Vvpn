package singbox

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
)

func TestParseLogLineAndStripANSI(t *testing.T) {
	cases := []struct {
		raw  string
		lvl  logbus.Level
		want string
	}{
		{"\x1b[32mINFO\x1b[0m[0001] inbound/mixed[in-warp]: started", logbus.LevelInfo, "INFO[0001] inbound/mixed[in-warp]: started"},
		{"+0530 2027-01-01 23:00:00 WARN[0002] slow handshake", logbus.LevelWarn, "+0530 2027-01-01 23:00:00 WARN[0002] slow handshake"},
		{"FATAL[0000] decode config failed", logbus.LevelError, "FATAL[0000] decode config failed"},
		{"DEBUG[0003] dns lookup example.com", logbus.LevelDebug, "DEBUG[0003] dns lookup example.com"},
	}

	for _, tc := range cases {
		lvl, line := ParseLogLine(tc.raw)
		if lvl != tc.lvl || line != tc.want {
			t.Errorf("ParseLogLine(%q) = (%v, %q), want (%v, %q)", tc.raw, lvl, line, tc.lvl, tc.want)
		}
	}
}

func TestWaitReady(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	if err := WaitReady(context.Background(), ln.Addr().String(), 2*time.Second); err != nil {
		t.Fatalf("WaitReady failed on open port: %v", err)
	}
	_ = ln.Close()

	if err := WaitReady(context.Background(), ln.Addr().String(), 400*time.Millisecond); err == nil {
		t.Fatal("expected WaitReady error on closed port")
	}
}

func TestClashClientConnections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cr3t" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"downloadTotal":4096,"uploadTotal":1024,"connections":[{},{}]}`))
	}))
	defer srv.Close()

	portStr := strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	client := NewClashClient(port, "s3cr3t")
	st, err := client.Connections(context.Background())
	if err != nil {
		t.Fatalf("Connections failed: %v", err)
	}
	if st.DownloadTotal != 4096 || st.UploadTotal != 1024 || st.Connections != 2 {
		t.Errorf("unexpected stats: %+v", st)
	}
}
