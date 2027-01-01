package logbus

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Level represents the severity of a log entry.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

// String returns the fixed-width uppercase label for a Level.
func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

// ParseLevel converts a level string (case-insensitive) into a Level.
func ParseLevel(s string) Level {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "TRACE", "DEBUG":
		return LevelDebug
	case "WARN", "WARNING":
		return LevelWarn
	case "ERROR", "FATAL", "PANIC":
		return LevelError
	default:
		return LevelInfo
	}
}

// Entry is a single structured log message flowing through the Bus.
type Entry struct {
	Time    time.Time
	Level   Level
	Source  string // "vvpn" | "singbox" | "health" | "warp" | "chrome"
	Message string
}

// FormatLine renders the entry as a single human-readable line for log files.
func (e Entry) FormatLine() string {
	return fmt.Sprintf("%s %-5s %-8s %s",
		e.Time.Format("2006-01-02 15:04:05"),
		e.Level.String(),
		e.Source,
		e.Message,
	)
}

type subscriber struct {
	ch     chan Entry
	closed bool
}

// Bus is a thread-safe log hub with a fixed-size ring buffer, non-blocking
// pub/sub channels, optional io.Writer sinks, and secret redaction.
type Bus struct {
	mu      sync.Mutex
	ring    []Entry
	cap     int
	head    int // index where the next entry will be written
	count   int // number of valid entries in ring (<= cap)
	subs    map[*subscriber]struct{}
	sinks   []io.Writer
	secrets []string
	dropped atomic.Uint64
}

// New creates a Bus holding up to capacity entries in memory.
func New(capacity int) *Bus {
	if capacity <= 0 {
		capacity = 5000
	}
	return &Bus{
		ring: make([]Entry, capacity),
		cap:  capacity,
		subs: make(map[*subscriber]struct{}),
	}
}

// SetRedact replaces the list of secrets scrubbed from all future log entries.
// Empty strings are ignored.
func (b *Bus) SetRedact(secrets ...string) {
	cleaned := make([]string, 0, len(secrets))
	for _, s := range secrets {
		if s != "" {
			cleaned = append(cleaned, s)
		}
	}
	b.mu.Lock()
	b.secrets = cleaned
	b.mu.Unlock()
}

// AddRedact appends additional secret strings to redact without clearing existing ones.
func (b *Bus) AddRedact(secrets ...string) {
	b.mu.Lock()
	for _, s := range secrets {
		if s != "" {
			b.secrets = append(b.secrets, s)
		}
	}
	b.mu.Unlock()
}

// AddSink attaches an output writer (such as a daily log file).
func (b *Bus) AddSink(w io.Writer) {
	if w == nil {
		return
	}
	b.mu.Lock()
	b.sinks = append(b.sinks, w)
	b.mu.Unlock()
}

// Dropped returns the total number of entries dropped due to slow subscribers.
func (b *Bus) Dropped() uint64 {
	return b.dropped.Load()
}

// Publish redacts, stores, writes to sinks, and broadcasts an Entry without blocking.
func (b *Bus) Publish(e Entry) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}

	b.mu.Lock()
	if len(b.secrets) > 0 {
		for _, sec := range b.secrets {
			if strings.Contains(e.Message, sec) {
				e.Message = strings.ReplaceAll(e.Message, sec, "***")
			}
		}
	}

	b.ring[b.head] = e
	b.head = (b.head + 1) % b.cap
	if b.count < b.cap {
		b.count++
	}

	// Copy sinks and fan out to subscribers under lock so order is preserved.
	line := ""
	if len(b.sinks) > 0 {
		line = e.FormatLine() + "\n"
		for _, w := range b.sinks {
			_, _ = io.WriteString(w, line)
		}
	}

	for sub := range b.subs {
		if sub.closed {
			continue
		}
		select {
		case sub.ch <- e:
		default:
			// Drop oldest message to make room for the newest one.
			select {
			case <-sub.ch:
				b.dropped.Add(1)
			default:
			}
			select {
			case sub.ch <- e:
			default:
				b.dropped.Add(1)
			}
		}
	}
	b.mu.Unlock()
}

// Log is a convenience helper to publish an entry at the given level and source.
func (b *Bus) Log(level Level, source, format string, args ...any) {
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	b.Publish(Entry{
		Time:    time.Now(),
		Level:   level,
		Source:  source,
		Message: msg,
	})
}

func (b *Bus) Debug(source, format string, args ...any) { b.Log(LevelDebug, source, format, args...) }
func (b *Bus) Info(source, format string, args ...any)  { b.Log(LevelInfo, source, format, args...) }
func (b *Bus) Warn(source, format string, args ...any)  { b.Log(LevelWarn, source, format, args...) }
func (b *Bus) Error(source, format string, args ...any) { b.Log(LevelError, source, format, args...) }

// Subscribe returns a channel receiving live entries and a cancel function.
func (b *Bus) Subscribe(buf int) (<-chan Entry, func()) {
	if buf <= 0 {
		buf = 256
	}
	sub := &subscriber{
		ch: make(chan Entry, buf),
	}
	b.mu.Lock()
	b.subs[sub] = struct{}{}
	b.mu.Unlock()

	cancel := func() {
		b.mu.Lock()
		if !sub.closed {
			sub.closed = true
			delete(b.subs, sub)
			close(sub.ch)
		}
		b.mu.Unlock()
	}
	return sub.ch, cancel
}

// Snapshot returns a copy of all entries currently in the ring buffer,
// ordered from oldest to newest.
func (b *Bus) Snapshot() []Entry {
	b.mu.Lock()
	defer b.mu.Unlock()

	out := make([]Entry, b.count)
	if b.count == 0 {
		return out
	}
	start := (b.head - b.count + b.cap) % b.cap
	for i := 0; i < b.count; i++ {
		out[i] = b.ring[(start+i)%b.cap]
	}
	return out
}

// OpenDailyFileSink creates dir if needed, deletes vvpn-*.log files older than
// retentionDays, and opens today's log file in append mode.
func OpenDailyFileSink(dir string, retentionDays int) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}
	if retentionDays > 0 {
		_ = pruneOldLogs(dir, retentionDays, time.Now())
	}
	name := fmt.Sprintf("vvpn-%s.log", time.Now().Format("2006-01-02"))
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open log file %q: %w", path, err)
	}
	return f, nil
}

func pruneOldLogs(dir string, retentionDays int, now time.Time) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	cutoff := now.AddDate(0, 0, -retentionDays)
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		if !strings.HasPrefix(name, "vvpn-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		datePart := strings.TrimSuffix(strings.TrimPrefix(name, "vvpn-"), ".log")
		t, err := time.Parse("2006-01-02", datePart)
		if err != nil {
			continue
		}
		if t.Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
	return nil
}
