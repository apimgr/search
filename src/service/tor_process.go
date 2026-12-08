package service

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cretz/bine/control"
)

var controlPortPattern = regexp.MustCompile(`^PORT=127\.0\.0\.1:([0-9]{1,5})\n$`)

type lockedBuffer struct {
	mu sync.Mutex
	b  []byte
}

const torOutputLimit = 64 * 1024

type torProcess struct {
	cmd     *exec.Cmd
	done    chan struct{}
	logFile *os.File
	mu      sync.Mutex
	err     error
}

type torControlSession struct {
	process   *torProcess
	output    *lockedBuffer
	ctrl      *control.Conn
	eventCtrl *control.Conn
}

func waitForTorRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func retryTorRuntimeLoss(
	ctx context.Context,
	wait func(context.Context, time.Duration) bool,
	restart func() error,
	onFailure func(int, error),
) bool {
	for attempt, delay := range [...]time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second} {
		if !wait(ctx, delay) {
			return false
		}
		if err := restart(); err == nil {
			return true
		} else if onFailure != nil {
			onFailure(attempt+1, err)
		}
	}
	return false
}

func authenticateTorProcessWithRetry(
	dataDir string,
	launch func() (*torProcess, *lockedBuffer, string, error),
	connect func(string) (*control.Conn, error),
) (*torControlSession, error) {
	for attempt := 0; attempt < 2; attempt++ {
		process, output, address, err := launch()
		if err != nil {
			return nil, err
		}
		ctrl, authErr := connect(address)
		var eventCtrl *control.Conn
		if authErr == nil {
			eventCtrl, authErr = connect(address)
		}
		if authErr == nil {
			return &torControlSession{process: process, output: output, ctrl: ctrl, eventCtrl: eventCtrl}, nil
		}
		lastOutput := output.String()
		_ = stopTorProcess(process, ctrl, eventCtrl)
		if attempt == 1 {
			return nil, fmt.Errorf("authenticate Tor control connection: %w; tor output: %s", authErr, strings.TrimSpace(lastOutput))
		}
		cookiePath := filepath.Join(dataDir, "control_auth_cookie")
		if err := os.Remove(cookiePath); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("remove stale Tor control cookie after authentication failure: %w", err)
		}
	}
	return nil, fmt.Errorf("tor control authentication exhausted retries")
}

func waitForDescriptorUploadEvents(
	ctx context.Context,
	events <-chan control.Event,
	eventDone <-chan error,
	address string,
	timeout time.Duration,
	warnFailure func(string),
) bool {
	if events == nil {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return false
			}
			descriptor, ok := event.(*control.HSDescEvent)
			if !ok || !strings.HasPrefix(descriptor.Address, address) {
				continue
			}
			switch descriptor.Action {
			case "UPLOADED":
				return true
			case "FAILED":
				if warnFailure != nil {
					warnFailure(descriptor.Reason)
				}
			}
		case err := <-eventDone:
			if err != nil {
				return false
			}
		case <-timer.C:
			return false
		case <-ctx.Done():
			return false
		}
	}
}

func (p *torProcess) error() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(p) >= torOutputLimit {
		b.b = append(b.b[:0], p[len(p)-torOutputLimit:]...)
		return len(p), nil
	}
	if excess := len(b.b) + len(p) - torOutputLimit; excess > 0 {
		copy(b.b, b.b[excess:])
		b.b = b.b[:len(b.b)-excess]
	}
	b.b = append(b.b, p...)
	return len(p), nil
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.b)
}

func startTorCommand(binaryPath, torrcPath string, output io.Writer, logPath ...string) (*torProcess, error) {
	cmd := exec.Command(binaryPath, "-f", torrcPath)
	var logFile *os.File
	if len(logPath) > 0 && logPath[0] != "" {
		if err := os.MkdirAll(filepath.Dir(logPath[0]), 0o700); err != nil {
			return nil, fmt.Errorf("create Tor log directory: %w", err)
		}
		var err error
		logFile, err = os.OpenFile(logPath[0], os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open Tor log: %w", err)
		}
		if err := logFile.Chmod(0o600); err != nil {
			_ = logFile.Close()
			return nil, fmt.Errorf("secure Tor log: %w", err)
		}
		output = io.MultiWriter(output, logFile)
	}
	cmd.Stdout = output
	cmd.Stderr = output
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return nil, err
	}
	process := &torProcess{cmd: cmd, done: make(chan struct{}), logFile: logFile}
	go func() {
		err := cmd.Wait()
		if process.logFile != nil {
			if closeErr := process.logFile.Close(); err == nil {
				err = closeErr
			}
		}
		process.mu.Lock()
		process.err = err
		process.mu.Unlock()
		close(process.done)
	}()
	return process, nil
}

func waitControlPort(ctx context.Context, process *torProcess, output *lockedBuffer, filename string, timeout time.Duration) (string, error) {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-process.done:
			return "", fmt.Errorf("tor exited before opening the control port: %v; stderr: %s", process.error(), strings.TrimSpace(output.String()))
		default:
		}
		if data, err := os.ReadFile(filename); err == nil {
			match := controlPortPattern.FindSubmatch(data)
			if len(match) == 2 {
				port, err := strconv.Atoi(string(match[1]))
				if err == nil && port > 0 && port <= 65535 {
					return net.JoinHostPort("127.0.0.1", string(match[1])), nil
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-deadline.C:
			return "", fmt.Errorf("control_port file not ready after %s; stderr: %s", timeout, strings.TrimSpace(output.String()))
		case <-tick.C:
		}
	}
}

func dialControl(ctx context.Context, address string) (*control.Conn, error) {
	connectCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(connectCtx, "tcp", address)
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		_ = conn.Close()
		return nil, err
	}
	controlConn := control.NewConn(textproto.NewConn(conn))
	if err := controlConn.Authenticate(""); err != nil {
		_ = controlConn.Close()
		return nil, err
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		_ = controlConn.Close()
		return nil, err
	}
	return controlConn, nil
}

func stopTorProcess(process *torProcess, ctrl, eventCtrl *control.Conn) error {
	if ctrl != nil {
		_ = ctrl.Signal("SHUTDOWN")
		_ = ctrl.Close()
	}
	if process == nil || process.cmd == nil || process.cmd.Process == nil || process.done == nil {
		if eventCtrl != nil {
			_ = eventCtrl.Close()
		}
		return nil
	}
	if ctrl == nil {
		err := process.cmd.Process.Kill()
		<-process.done
		if eventCtrl != nil {
			_ = eventCtrl.Close()
		}
		return err
	}
	select {
	case <-process.done:
		if eventCtrl != nil {
			_ = eventCtrl.Close()
		}
		return nil
	case <-time.After(10 * time.Second):
	}
	if err := signalTorProcess(process.cmd.Process); err != nil {
		_ = process.cmd.Process.Kill()
	}
	select {
	case <-process.done:
		if eventCtrl != nil {
			_ = eventCtrl.Close()
		}
		return nil
	case <-time.After(5 * time.Second):
	}
	if err := process.cmd.Process.Kill(); err != nil {
		return err
	}
	<-process.done
	if eventCtrl != nil {
		_ = eventCtrl.Close()
	}
	return nil
}
