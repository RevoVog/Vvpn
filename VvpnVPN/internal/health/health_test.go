package health

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTrace(t *testing.T) {
	body := "fl=123f45\nip=104.28.1.2\nloc=LK\ncolo=CMB\nwarp=on\n"
	m := ParseTrace(body)
	if m["ip"] != "104.28.1.2" || m["loc"] != "LK" || m["colo"] != "CMB" || m["warp"] != "on" {
		t.Fatalf("unexpected trace map: %v", m)
	}
}

func TestRunProbeWarpStatesAndErrors(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		body        string
		delay       time.Duration
		requireWarp bool
		wantOK      bool
		wantErrPart string
	}{
		{"warp=on passes", http.StatusOK, "ip=104.28.1.2\nloc=LK\ncolo=CMB\nwarp=on\n", 0, true, true, ""},
		{"warp=plus passes", http.StatusOK, "ip=104.28.1.2\nloc=LK\ncolo=CMB\nwarp=plus\n", 0, true, true, ""},
		{"warp=off fails when required", http.StatusOK, "ip=203.0.113.1\nloc=LK\nwarp=off\n", 0, true, false, "not going through WARP"},
		{"warp=off passes for direct", http.StatusOK, "ip=203.0.113.1\nloc=LK\nwarp=off\n", 0, false, true, ""},
		{"HTTP 500 fails", http.StatusInternalServerError, "boom", 0, false, false, "HTTP 500"},
		{"timeout fails", http.StatusOK, "ip=1.2.3.4\nwarp=on\n", 400 * time.Millisecond, true, false, "deadline"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.delay > 0 {
					time.Sleep(tc.delay)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			tr := &http.Transport{Proxy: nil, DisableKeepAlives: true}
			p := runProbe(context.Background(), tr, srv.URL, 150*time.Millisecond, tc.requireWarp)
			if p.OK != tc.wantOK {
				t.Fatalf("OK = %v, want %v (err=%q)", p.OK, tc.wantOK, p.Err)
			}
			if tc.wantErrPart != "" && !strings.Contains(strings.ToLower(p.Err), strings.ToLower(tc.wantErrPart)) {
				t.Errorf("Err = %q, want substring %q", p.Err, tc.wantErrPart)
			}
		})
	}
}
