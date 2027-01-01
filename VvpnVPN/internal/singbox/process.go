package singbox

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/RevoVog/Vvpn/VvpnVPN/internal/logbus"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

// StripANSI removes terminal color/escape sequences from s.
func StripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

// ParseLogLine cleans a sing-box output line and extracts its log level.
func ParseLogLine(raw string) (logbus.Level, string) {
	line := strings.TrimSpace(StripANSI(raw))
	upper := strings.ToUpper(line)

	switch {
	case strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC") || strings.HasPrefix(upper, "ERROR") || strings.Contains(upper, " ERROR[") || strings.Contains(upper, " ERROR "):
		return logbus.LevelError, line
	case strings.HasPrefix(upper, "WARN") || strings.Contains(upper, " WARN[") || strings.Contains(upper, " WARN "):
		return logbus.LevelWarn, line
	case strings.HasPrefix(upper, "DEBUG") || strings.Contains(upper, " DEBUG[") || strings.HasPrefix(upper, "TRACE") || strings.Contains(upper, " TRACE["):
		return logbus.LevelDebug, line
	default:
		return logbus.LevelInfo, line
	}
}

// Process manages a running sing-box.exe child process.
type Process struct {
	cmd        *exec.Cmd
	job        *jobObject
	cfgPath    string
	keepConfig bool
	bus        *logbus.Bus

	mu       sync.Mutex
	stopping bool
	stopped  bool
	done     chan error
	pipeWG   sync.WaitGroup
}

// Start launches sing-box.exe with the given validated config file and streams
// its stdout and stderr into bus.
func Start(ctx context.Context, singboxPath, cfgPath string, bus *logbus.Bus, keepConfig bool) (*Process, error) {
	if _, err := os.Stat(singboxPath); err != nil {
		return nil, fmt.Errorf("sing-box binary not found at %q: %w", singboxPath, err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		return nil, fmt.Errorf("sing-box config not found at %q: %w", cfgPath, err)
	}

	absBin, err := filepath.Abs(singboxPath)
	if err != nil {
		absBin = singboxPath
	}
	absCfg, err := filepath.Abs(cfgPath)
	if err != nil {
		absCfg = cfgPath
	}

	cmd := exec.Command(absBin, "run", "-c", absCfg)
	cmd.Dir = filepath.Dir(absCfg)
	cmd.SysProcAttr = hideWindowSysProcAttr()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("open sing-box stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("open sing-box stderr pipe: %w", err)
	}

	job, jobErr := newKillOnCloseJob()
	if jobErr != nil && bus != nil {
		bus.Warn("vvpn", "job object unavailable (%v); child cleanup relies on Stop()", jobErr)
	}

	if err := cmd.Start(); err != nil {
		if job != nil {
			job.close()
		}
		return nil, fmt.Errorf("start sing-box: %w", err)
	}

	if job != nil {
		if err := job.assignPID(cmd.Process.Pid); err != nil && bus != nil {
			bus.Warn("vvpn", "failed to assign sing-box PID %d to job object: %v", cmd.Process.Pid, err)
		}
	}

	p := &Process{
		cmd:        cmd,
		job:        job,
		cfgPath:    absCfg,
		keepConfig: keepConfig,
		bus:        bus,
		done:       make(chan error, 1),
	}

	p.pipeWG.Add(2)
	go p.scanPipe(stdout)
	go p.scanPipe(stderr)

	go p.wait()

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = p.Stop(3 * time.Second)
			case <-p.done:
			}
		}()
	}

	if bus != nil {
		bus.Info("vvpn", "started sing-box PID %d", cmd.Process.Pid)
	}
	return p, nil
}

func (p *Process) scanPipe(r io.Reader) {
	defer p.pipeWG.Done()
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024) // up to 1 MB per line
	for sc.Scan() {
		lvl, line := ParseLogLine(sc.Text())
		if line == "" || p.bus == nil {
			continue
		}
		p.bus.Log(lvl, "singbox", "%s", line)
	}
}

func (p *Process) wait() {
	p.pipeWG.Wait()
	err := p.cmd.Wait()

	p.mu.Lock()
	intentional := p.stopping
	p.stopped = true
	p.mu.Unlock()

	if p.job != nil {
		p.job.close()
	}
	if !p.keepConfig && p.cfgPath != "" {
		_ = os.Remove(p.cfgPath)
	}

	if intentional {
		p.done <- nil
	} else {
		p.done <- err
	}
	close(p.done)
}

// Done returns a channel that receives the process exit error (nil if stopped
// intentionally via Stop) and then closes.
func (p *Process) Done() <-chan error {
	return p.done
}

// PID returns the child process ID, or 0 if unavailable.
func (p *Process) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

// Stop terminates sing-box.exe, waits up to timeout for exit, and removes the
// generated runtime config unless keepConfig was set.
func (p *Process) Stop(timeout time.Duration) error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	if p.stopped {
		p.mu.Unlock()
		return nil
	}
	p.stopping = true
	p.mu.Unlock()

	if p.job != nil {
		p.job.close()
	}
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}

	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-p.done:
		return nil
	case <-timer.C:
		return errors.New("timed out waiting for sing-box to exit")
	}
}

// WaitReady polls addr with TCP connects until it accepts a connection or
// timeout / ctx expires.
func WaitReady(ctx context.Context, addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		d := net.Dialer{Timeout: 300 * time.Millisecond}
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("sing-box did not open %s within %s", addr, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}
