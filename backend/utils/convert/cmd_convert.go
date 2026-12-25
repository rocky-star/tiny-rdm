package convutil

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	sliceutil "tinyrdm/backend/utils/slice"
)

const (
	replaceholder = "{VALUE}"

	DecoderProtocolStdin = "stdin"
	DecoderProtocolArgv  = "argv"

	DefaultDecoderTimeoutSec = 10
	MinDecoderTimeoutSec     = 1
	MaxDecoderTimeoutSec     = 120
	AutoDetectTimeout        = 2 * time.Second

	DefaultMaxOutputMiB = 64
	MinMaxOutputMiB     = 1
	MaxMaxOutputMiB     = 512

	AutoDetectCooldown = 60 * time.Second
)

const (
	ErrKindNotFound      = "not_found"
	ErrKindLaunchError   = "launch_error"
	ErrKindTimeout       = "timeout"
	ErrKindCanceled      = "canceled"
	ErrKindOutputLimit   = "output_limit"
	ErrKindInvalidBase64 = "invalid_base64"
	ErrKindExitError     = "exit_error"
	ErrKindLegacyError   = "legacy_error"
)

var (
	ErrInvalidBase64  = errors.New("process output is not valid standard Base64")
	ErrOutputExceeded = errors.New("decoded output exceeds maximum output limit")
)

type ExecStatus int

const (
	ExecStatusOK ExecStatus = iota
	ExecStatusMismatch
	ExecStatusError
)

type ExecResult struct {
	Output       string
	OutputBase64 string
	MimeType     string
	Status       ExecStatus
	ExitCode     int
	Stderr       string
	ErrKind      string
	ErrMsg       string
	DurationMs   int64
}

func (r ExecResult) ShouldTriggerCooldown() bool {
	if r.Status != ExecStatusError {
		return false
	}
	switch r.ErrKind {
	case ErrKindNotFound, ErrKindLaunchError, ErrKindTimeout, ErrKindInvalidBase64:
		return true
	default:
		return false
	}
}

func (r ExecResult) FormatError(decoderName, action string) string {
	var parts []string
	if r.ErrMsg != "" {
		parts = append(parts, r.ErrMsg)
	} else if r.ExitCode != 0 {
		parts = append(parts, fmt.Sprintf("exit code %d", r.ExitCode))
	} else {
		parts = append(parts, "unknown error")
	}
	if r.Stderr != "" {
		parts = append(parts, "stderr: "+r.Stderr)
	}
	return fmt.Sprintf("%s %s failed: %s", decoderName, action, strings.Join(parts, "; "))
}

type CmdConvert struct {
	Name          string
	BuiltIn       bool
	Disabled      bool
	Auto          bool
	Protocol      string
	TimeoutSec    int
	MaxOutputMiB  int
	DecodePath    string
	DecodeWorkDir string
	DecodeArgs    []string
	EncodePath    string
	EncodeWorkDir string
	EncodeArgs    []string
}

func (c CmdConvert) Enable() bool {
	return !c.Disabled
}

func (c CmdConvert) EffectiveProtocol() string {
	if strings.EqualFold(strings.TrimSpace(c.Protocol), DecoderProtocolStdin) {
		return DecoderProtocolStdin
	}
	return DecoderProtocolArgv
}

func (c CmdConvert) EffectiveTimeout(autoDetect bool) time.Duration {
	sec := c.TimeoutSec
	if sec <= 0 {
		sec = DefaultDecoderTimeoutSec
	} else if sec < MinDecoderTimeoutSec {
		sec = MinDecoderTimeoutSec
	} else if sec > MaxDecoderTimeoutSec {
		sec = MaxDecoderTimeoutSec
	}
	d := time.Duration(sec) * time.Second
	if autoDetect && d > AutoDetectTimeout {
		return AutoDetectTimeout
	}
	return d
}

func (c CmdConvert) EffectiveMaxOutputBytes() int64 {
	mib := c.MaxOutputMiB
	if mib <= 0 {
		mib = DefaultMaxOutputMiB
	} else if mib < MinMaxOutputMiB {
		mib = MinMaxOutputMiB
	} else if mib > MaxMaxOutputMiB {
		mib = MaxMaxOutputMiB
	}
	return int64(mib) * 1024 * 1024
}

func (c CmdConvert) EffectiveEncodePath() string {
	if p := strings.TrimSpace(c.EncodePath); p != "" {
		return p
	}
	return strings.TrimSpace(c.DecodePath)
}

func (c CmdConvert) CooldownKey() string {
	return strings.Join([]string{
		c.Name,
		c.EffectiveProtocol(),
		strings.TrimSpace(c.DecodePath),
		strings.TrimSpace(c.DecodeWorkDir),
		strings.Join(c.DecodeArgs, "\x01"),
	}, "\x00")
}

// Auto-detect cooldown registry (60s cooldown on launch failure, timeout, or invalid Base64)
var (
	cooldownMu    sync.Mutex
	cooldownUntil = map[string]time.Time{}
)

func IsDecoderCoolingDown(key string) bool {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()
	until, ok := cooldownUntil[key]
	if !ok {
		return false
	}
	if time.Now().After(until) {
		delete(cooldownUntil, key)
		return false
	}
	return true
}

func MarkDecoderCooldown(key string) {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()
	cooldownUntil[key] = time.Now().Add(AutoDetectCooldown)
}

func ClearDecoderCooldown(key string) {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()
	delete(cooldownUntil, key)
}

func ClearAllDecoderCooldowns() {
	cooldownMu.Lock()
	defer cooldownMu.Unlock()
	clear(cooldownUntil)
}

// DecodeStrictStdBase64 strictly decodes standard Base64.
// Leading/trailing ASCII whitespace (\x20, \t, \r, \n) is allowed;
// empty input after trimming returns empty bytes without error;
// interior whitespace, newlines, trailing tokens, or URL-safe Base64 are rejected.
func DecodeStrictStdBase64(raw []byte, maxBytes int64) ([]byte, error) {
	trimmed := trimASCIIWhitespace(raw)
	if len(trimmed) == 0 {
		return []byte{}, nil
	}
	for _, b := range trimmed {
		if !isStdBase64Byte(b) {
			return nil, ErrInvalidBase64
		}
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(string(trimmed))
	if err != nil {
		return nil, ErrInvalidBase64
	}
	if maxBytes > 0 && int64(len(decoded)) > maxBytes {
		return nil, ErrOutputExceeded
	}
	return decoded, nil
}

func trimASCIIWhitespace(b []byte) []byte {
	start := 0
	for start < len(b) && isASCIIWhitespace(b[start]) {
		start++
	}
	end := len(b)
	for end > start && isASCIIWhitespace(b[end-1]) {
		end--
	}
	return b[start:end]
}

func isASCIIWhitespace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isStdBase64Byte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '+' || b == '/' || b == '='
}

func maxBase64StdoutBytes(maxDecodedBytes int64) int64 {
	// ceil(maxDecodedBytes / 3) * 4 plus allowance for leading/trailing whitespace
	return ((maxDecodedBytes+2)/3)*4 + 4096
}

func (c CmdConvert) execOperation(ctx context.Context, str, execPath, workDir string, rawArgs []string, autoDetect bool) ExecResult {
	start := time.Now()
	if ctx == nil {
		ctx = context.Background()
	}

	timeout := c.EffectiveTimeout(autoDetect)
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	maxDecodedBytes := c.EffectiveMaxOutputBytes()
	base64Input := base64.StdEncoding.EncodeToString([]byte(str))
	protocol := c.EffectiveProtocol()

	cfg := execCommandConfig{
		Path:           strings.TrimSpace(execPath),
		WorkDir:        workDir,
		MaxStdoutBytes: maxBase64StdoutBytes(maxDecodedBytes),
		MaxStderrBytes: MaxStderrBytes,
	}

	if protocol == DecoderProtocolStdin {
		// Pass arguments verbatim through OS argv without shell, quote splitting, or auto-appending
		cfg.Args = append([]string(nil), rawArgs...)
		cfg.UseStdin = true
		cfg.Stdin = []byte(base64Input)
	} else {
		// Legacy Tiny RDM argv protocol with {VALUE} placeholder
		var containHolder bool
		args := sliceutil.Map(rawArgs, func(i int) string {
			arg := strings.TrimSpace(rawArgs[i])
			if strings.Contains(arg, replaceholder) {
				arg = strings.ReplaceAll(arg, replaceholder, base64Input)
				containHolder = true
			}
			return arg
		})
		if len(args) <= 0 || !containHolder {
			args = append(args, base64Input)
		}
		cfg.Args = args
	}

	cmdOut := runExternalCommand(opCtx, cfg)
	stderrMime, cleanStderr := extractMimeFromStderr(cmdOut.Stderr)
	res := ExecResult{
		ExitCode:   cmdOut.ExitCode,
		Stderr:     cleanStderr,
		DurationMs: time.Since(start).Milliseconds(),
	}

	if cmdOut.OutputExceeded {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindOutputLimit
		res.ErrMsg = fmt.Sprintf("process output exceeded limit (%d MiB)", maxDecodedBytes/(1024*1024))
		return res
	}
	if cmdOut.TimedOut {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindTimeout
		res.ErrMsg = fmt.Sprintf("process timed out after %s", timeout)
		return res
	}
	if cmdOut.Canceled {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindCanceled
		res.ErrMsg = "process canceled"
		return res
	}
	if cmdOut.NotFound {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindNotFound
		res.ErrMsg = "executable does not exist"
		return res
	}
	if cmdOut.LaunchErr != nil {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindLaunchError
		res.ErrMsg = cmdOut.LaunchErr.Error()
		return res
	}

	if protocol == DecoderProtocolStdin {
		if cmdOut.ExitCode == 2 {
			if autoDetect {
				res.Status = ExecStatusMismatch
				return res
			}
			res.Status = ExecStatusError
			res.ErrKind = ErrKindExitError
			res.ErrMsg = "process exited with code 2 (not matched)"
			return res
		}
		if cmdOut.ExitCode != 0 {
			res.Status = ExecStatusError
			res.ErrKind = ErrKindExitError
			res.ErrMsg = fmt.Sprintf("process exited with code %d", cmdOut.ExitCode)
			return res
		}

		stdoutMime, payloadBytes := extractMimeFromStdout(cmdOut.Stdout)
		decoded, err := DecodeStrictStdBase64(payloadBytes, maxDecodedBytes)
		if err != nil {
			res.Status = ExecStatusError
			if errors.Is(err, ErrOutputExceeded) {
				res.ErrKind = ErrKindOutputLimit
				res.ErrMsg = fmt.Sprintf("decoded output exceeded limit (%d MiB)", maxDecodedBytes/(1024*1024))
			} else {
				res.ErrKind = ErrKindInvalidBase64
				res.ErrMsg = ErrInvalidBase64.Error()
			}
			return res
		}
		res.Status = ExecStatusOK
		res.Output = string(decoded)
		res.OutputBase64 = string(trimASCIIWhitespace(payloadBytes))
		if stdoutMime != "" {
			res.MimeType = stdoutMime
		} else {
			res.MimeType = stderrMime
		}
		return res
	}

	// Legacy argv protocol handling
	if cmdOut.ExitCode != 0 {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindExitError
		res.ErrMsg = fmt.Sprintf("process exited with code %d", cmdOut.ExitCode)
		return res
	}
	stdoutMime, payloadBytes := extractMimeFromStdout(cmdOut.Stdout)
	trimmedLegacy := strings.TrimRight(string(payloadBytes), "\r\n")
	if len(payloadBytes) == 0 || trimmedLegacy == "[RDM-ERROR]" {
		if autoDetect && trimmedLegacy == "[RDM-ERROR]" {
			res.Status = ExecStatusMismatch
			return res
		}
		res.Status = ExecStatusError
		res.ErrKind = ErrKindLegacyError
		res.ErrMsg = "decoder returned [RDM-ERROR] or empty output"
		return res
	}

	outputContent := make([]byte, base64.StdEncoding.DecodedLen(len(payloadBytes)))
	n, err := base64.StdEncoding.Decode(outputContent, payloadBytes)
	if err != nil {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindInvalidBase64
		res.ErrMsg = ErrInvalidBase64.Error()
		return res
	}
	if int64(n) > maxDecodedBytes {
		res.Status = ExecStatusError
		res.ErrKind = ErrKindOutputLimit
		res.ErrMsg = fmt.Sprintf("decoded output exceeded limit (%d MiB)", maxDecodedBytes/(1024*1024))
		return res
	}
	res.Status = ExecStatusOK
	res.Output = string(outputContent[:n])
	res.OutputBase64 = base64.StdEncoding.EncodeToString(outputContent[:n])
	if stdoutMime != "" {
		res.MimeType = stdoutMime
	} else {
		res.MimeType = stderrMime
	}
	return res
}

func (c CmdConvert) EncodeWithContext(ctx context.Context, str string) ExecResult {
	return c.execOperation(ctx, str, c.EffectiveEncodePath(), c.EncodeWorkDir, c.EncodeArgs, false)
}

func (c CmdConvert) DecodeWithContext(ctx context.Context, str string, autoDetect bool) ExecResult {
	return c.execOperation(ctx, str, c.DecodePath, c.DecodeWorkDir, c.DecodeArgs, autoDetect)
}

func (c CmdConvert) Encode(str string) (string, bool) {
	res := c.EncodeWithContext(context.Background(), str)
	if res.Status != ExecStatusOK {
		return str, false
	}
	return res.Output, true
}

func (c CmdConvert) Decode(str string) (string, bool) {
	res := c.DecodeWithContext(context.Background(), str, false)
	if res.Status != ExecStatusOK {
		return str, false
	}
	return res.Output, true
}
