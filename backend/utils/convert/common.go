package convutil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"tinyrdm/backend/consts"

	"github.com/vrischmann/userdir"
)

const (
	MaxStderrBytes                 = 16 * 1024
	MaxConcurrentExternalProcesses = 2
	commandWaitDelay               = 500 * time.Millisecond
)

var (
	errOutputLimitExceeded = errors.New("process output exceeded limit")
	externalProcessSem     = make(chan struct{}, MaxConcurrentExternalProcesses)
)

type execCommandConfig struct {
	Path           string
	Args           []string
	WorkDir        string
	Stdin          []byte
	UseStdin       bool
	MaxStdoutBytes int64
	MaxStderrBytes int64
}

type execCommandOutput struct {
	Stdout         []byte
	Stderr         string
	ExitCode       int
	TimedOut       bool
	Canceled       bool
	OutputExceeded bool
	NotFound       bool
	LaunchErr      error
}

type limitedStdoutWriter struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int64
	exceeded atomic.Bool
	cancel   context.CancelFunc
}

func (w *limitedStdoutWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.limit > 0 && int64(w.buf.Len())+int64(len(p)) > w.limit {
		w.exceeded.Store(true)
		if w.cancel != nil {
			w.cancel()
		}
		return 0, errOutputLimitExceeded
	}
	return w.buf.Write(p)
}

func (w *limitedStdoutWriter) Bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]byte, w.buf.Len())
	copy(out, w.buf.Bytes())
	return out
}

type cappedStderrWriter struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	limit int64
}

func (w *cappedStderrWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.limit <= 0 {
		return len(p), nil
	}
	remain := w.limit - int64(w.buf.Len())
	if remain > 0 {
		if int64(len(p)) > remain {
			_, _ = w.buf.Write(p[:remain])
		} else {
			_, _ = w.buf.Write(p)
		}
	}
	return len(p), nil
}

func (w *cappedStderrWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(w.buf.String(), "\uFFFD"))
}

func runExternalCommand(ctx context.Context, cfg execCommandConfig) (out execCommandOutput) {
	if strings.TrimSpace(cfg.Path) == "" {
		out.ExitCode = -1
		out.NotFound = true
		out.LaunchErr = errors.New("executable path is empty")
		return out
	}

	if workDir := strings.TrimSpace(cfg.WorkDir); workDir != "" {
		info, err := os.Stat(workDir)
		if err != nil {
			out.ExitCode = -1
			out.LaunchErr = fmt.Errorf("working directory error: %w", err)
			return out
		}
		if !info.IsDir() {
			out.ExitCode = -1
			out.LaunchErr = fmt.Errorf("working directory is not a directory: %s", workDir)
			return out
		}
	}

	// Enforce maximum concurrent external process limit while respecting context cancellation
	select {
	case externalProcessSem <- struct{}{}:
		defer func() { <-externalProcessSem }()
	case <-ctx.Done():
		out.ExitCode = -1
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			out.TimedOut = true
		} else {
			out.Canceled = true
		}
		return out
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(runCtx, cfg.Path, cfg.Args...)
	configureCommand(cmd)
	if workDir := strings.TrimSpace(cfg.WorkDir); workDir != "" {
		cmd.Dir = workDir
	}
	if cfg.UseStdin {
		cmd.Stdin = bytes.NewReader(cfg.Stdin)
	}

	stdoutWriter := &limitedStdoutWriter{
		limit:  cfg.MaxStdoutBytes,
		cancel: cancel,
	}
	stderrLimit := cfg.MaxStderrBytes
	if stderrLimit <= 0 {
		stderrLimit = MaxStderrBytes
	}
	stderrWriter := &cappedStderrWriter{limit: stderrLimit}

	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	err := cmd.Run()
	out.Stderr = stderrWriter.String()

	if stdoutWriter.exceeded.Load() {
		out.ExitCode = -1
		out.OutputExceeded = true
		return out
	}

	if ctx.Err() != nil {
		out.ExitCode = -1
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			out.TimedOut = true
		} else {
			out.Canceled = true
		}
		return out
	}

	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			out.ExitCode = exitErr.ExitCode()
			out.Stdout = stdoutWriter.Bytes()
			return out
		}
		out.ExitCode = -1
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			out.NotFound = true
		}
		out.LaunchErr = err
		return out
	}

	out.ExitCode = 0
	out.Stdout = stdoutWriter.Bytes()
	return out
}

func writeExecuteFile(content []byte, filename string) (string, error) {
	filepath := path.Join(userdir.GetConfigHome(), consts.APP_DATA_FOLDER, "decoder", filename)
	_ = os.Mkdir(path.Dir(filepath), 0777)
	err := os.WriteFile(filepath, content, 0777)
	if err != nil {
		return "", err
	}
	return filepath, nil
}
