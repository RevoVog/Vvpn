package logbus

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRingWraparound(t *testing.T) {
	b := New(5)
	for i := 1; i <= 12; i++ {
		b.Info("vvpn", "msg-%d", i)
	}
	snap := b.Snapshot()
	if len(snap) != 5 {
		t.Fatalf("expected 5 entries, got %d", len(snap))
	}
	for i, want := range []string{"msg-8", "msg-9", "msg-10", "msg-11", "msg-12"} {
		if snap[i].Message != want {
			t.Errorf("snap[%d] = %q, want %q", i, snap[i].Message, want)
		}
	}
}

func TestDropOldestForSlowSubscriber(t *testing.T) {
	b := New(100)
	ch, cancel := b.Subscribe(3)
	defer cancel()

	for i := 1; i <= 10; i++ {
		b.Info("singbox", "line-%d", i)
	}

	if b.Dropped() == 0 {
		t.Fatal("expected dropped > 0 for slow subscriber")
	}

	var got []string
	for i := 0; i < 3; i++ {
		got = append(got, (<-ch).Message)
	}
	// Should keep the 3 newest messages.
	for i, want := range []string{"line-8", "line-9", "line-10"} {
		if got[i] != want {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want)
		}
	}
}

func TestRedactionInBufferSinkAndSubscriber(t *testing.T) {
	b := New(10)
	secret := "SUPER_SECRET_PRIVATE_KEY=="
	b.SetRedact(secret, "")

	var sink bytes.Buffer
	b.AddSink(&sink)

	ch, cancel := b.Subscribe(4)
	defer cancel()

	b.Error("warp", "failed with key %s", secret)

	snap := b.Snapshot()
	if strings.Contains(snap[0].Message, secret) || !strings.Contains(snap[0].Message, "***") {
		t.Errorf("ring buffer did not redact secret: %q", snap[0].Message)
	}
	if strings.Contains(sink.String(), secret) || !strings.Contains(sink.String(), "***") {
		t.Errorf("sink did not redact secret: %q", sink.String())
	}
	e := <-ch
	if strings.Contains(e.Message, secret) {
		t.Errorf("subscriber received unredacted secret: %q", e.Message)
	}
}

func TestConcurrentPublish(t *testing.T) {
	b := New(500)
	ch, cancel := b.Subscribe(64)
	defer cancel()

	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				b.Info("vvpn", "g%d-%d", id, i)
			}
		}(g)
	}

	done := make(chan struct{})
	go func() {
		for range ch {
		}
		close(done)
	}()

	wg.Wait()
	cancel()
	<-done

	if len(b.Snapshot()) != 500 {
		t.Fatalf("expected full ring buffer (500), got %d", len(b.Snapshot()))
	}
}

func TestOpenDailyFileSinkAndPrune(t *testing.T) {
	dir := t.TempDir()
	oldName := fmt.Sprintf("vvpn-%s.log", time.Now().AddDate(0, 0, -20).Format("2006-01-02"))
	oldPath := filepath.Join(dir, oldName)
	if err := os.WriteFile(oldPath, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	f, err := OpenDailyFileSink(dir, 14)
	if err != nil {
		t.Fatalf("OpenDailyFileSink failed: %v", err)
	}
	defer f.Close()

	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Errorf("expected old log %q to be pruned", oldPath)
	}

	b := New(10)
	b.AddSink(f)
	b.Info("vvpn", "hello file")
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "hello file") {
		t.Errorf("expected log file to contain entry, got %q", string(data))
	}
}
