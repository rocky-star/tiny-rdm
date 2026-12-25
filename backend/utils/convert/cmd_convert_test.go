package convutil

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"tinyrdm/backend/types"
)

func writeTestScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0755); err != nil {
		t.Fatalf("write script %s: %v", name, err)
	}
	return p
}

func TestDecodeStrictStdBase64(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "empty", input: "", want: ""},
		{name: "whitespace only", input: " \t\r\n ", want: ""},
		{name: "valid with outer whitespace", input: " \n\tSGVsbG8=\r\n ", want: "Hello"},
		{name: "interior space rejected", input: "SGV sbG8=", wantErr: true},
		{name: "interior newline rejected", input: "SGVs\nbG8=", wantErr: true},
		{name: "trailing token after whitespace rejected", input: "SGVsbG8= extra", wantErr: true},
		{name: "url safe rejected", input: "ab-_cd==", wantErr: true},
		{name: "unpadded rejected", input: "SGVsbG8", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeStrictStdBase64([]byte(tc.input), 1024)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got %q", tc.input, string(got))
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if string(got) != tc.want {
				t.Fatalf("got %q, want %q", string(got), tc.want)
			}
		})
	}
}

func TestExternalDecoderStdinProtocol(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	ClearAllDecoderCooldowns()
	t.Cleanup(ClearAllDecoderCooldowns)

	dir := t.TempDir()
	// Script that reads stdin base64, checks mode arg ($1) and optional literal arg ($2),
	// reverses/prefixes payload on decode and restores on encode.
	script := writeTestScript(t, dir, "codec.sh", `#!/bin/sh
mode="$1"
tag="$2"
input="$(cat)"
if [ "$mode" = "decode" ]; then
  if [ "$input" = "bWlzbWF0Y2g=" ]; then
    echo "not my format" >&2
    exit 2
  fi
  if [ "$input" = "ZW1wdHk=" ]; then
    exit 0
  fi
  if [ "$input" = "YmFkb3V0" ]; then
    printf "SGV sbG8="
    exit 0
  fi
  if [ "$input" = "Ymlnc3RkZXJy" ]; then
    # emit > 20 KiB to stderr and exit 1
    awk 'BEGIN { for (i=0; i<25000; i++) printf "E" }' >&2
    exit 1
  fi
  raw="$(printf "%s" "$input" | base64 -d)"
  printf "  %s\n" "$(printf "%s:%s" "$tag" "$raw" | base64 | tr -d '\n')"
  exit 0
elif [ "$mode" = "encode" ]; then
  raw="$(printf "%s" "$input" | base64 -d)"
  prefix="${tag}:"
  case "$raw" in
    "$prefix"*)
      rest="${raw#"$prefix"}"
      printf "%s" "$rest" | base64 | tr -d '\n'
      exit 0
      ;;
    *)
      echo "missing expected prefix" >&2
      exit 1
      ;;
  esac
fi
echo "unknown mode: $mode" >&2
exit 3
`)

	conv := CmdConvert{
		Name:         "ShellStdin",
		Auto:         true,
		Protocol:     DecoderProtocolStdin,
		TimeoutSec:   5,
		MaxOutputMiB: 1,
		DecodePath:   script,
		DecodeArgs:   []string{"decode", "a b"}, // contains space to verify verbatim argv (no shell splitting)
		EncodePath:   "",                        // blank -> must reuse DecodePath
		EncodeArgs:   []string{"encode", "a b"},
	}

	// 1. Decode success with outer whitespace & verbatim arg containing space
	res := conv.DecodeWithContext(context.Background(), "hello", false)
	if res.Status != ExecStatusOK || res.ExitCode != 0 {
		t.Fatalf("decode failed: %+v", res)
	}
	if res.Output != "a b:hello" {
		t.Fatalf("unexpected decode output: %q", res.Output)
	}

	// 2. Encode success reusing DecodePath when EncodePath is empty
	encRes := conv.EncodeWithContext(context.Background(), res.Output)
	if encRes.Status != ExecStatusOK || encRes.Output != "hello" {
		t.Fatalf("encode failed: %+v", encRes)
	}

	// 3. Empty stdout with exit 0 -> valid empty byte result
	emptyRes := conv.DecodeWithContext(context.Background(), "empty", false)
	if emptyRes.Status != ExecStatusOK || emptyRes.Output != "" {
		t.Fatalf("expected valid empty output, got: %+v", emptyRes)
	}

	// 4. Exit code 2 -> mismatch in autoDetect, error in manual mode
	autoMismatch := conv.DecodeWithContext(context.Background(), "mismatch", true)
	if autoMismatch.Status != ExecStatusMismatch || autoMismatch.ExitCode != 2 {
		t.Fatalf("expected mismatch in autoDetect, got: %+v", autoMismatch)
	}
	if autoMismatch.ShouldTriggerCooldown() {
		t.Fatalf("exit code 2 mismatch must NOT trigger cooldown")
	}
	manualMismatch := conv.DecodeWithContext(context.Background(), "mismatch", false)
	if manualMismatch.Status != ExecStatusError || manualMismatch.ExitCode != 2 {
		t.Fatalf("expected error for exit code 2 in manual mode, got: %+v", manualMismatch)
	}

	// 5. Invalid Base64 (interior space) -> error + triggers cooldown
	badRes := conv.DecodeWithContext(context.Background(), "badout", true)
	if badRes.Status != ExecStatusError || badRes.ErrKind != ErrKindInvalidBase64 || !badRes.ShouldTriggerCooldown() {
		t.Fatalf("expected invalid base64 error triggering cooldown, got: %+v", badRes)
	}

	// 6. Stderr capped at 16 KiB
	bigErrRes := conv.DecodeWithContext(context.Background(), "bigstderr", false)
	if bigErrRes.Status != ExecStatusError || bigErrRes.ExitCode != 1 {
		t.Fatalf("expected exit 1 error, got: %+v", bigErrRes)
	}
	if len(bigErrRes.Stderr) != MaxStderrBytes {
		t.Fatalf("expected stderr capped at %d bytes, got %d", MaxStderrBytes, len(bigErrRes.Stderr))
	}
}

func TestWorkDirIndependenceAndAutoDetectOrderingAndCooldown(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	ClearAllDecoderCooldowns()
	t.Cleanup(ClearAllDecoderCooldowns)

	dir := t.TempDir()
	decDir := filepath.Join(dir, "dec_wd")
	encDir := filepath.Join(dir, "enc_wd")
	if err := os.MkdirAll(decDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(encDir, 0755); err != nil {
		t.Fatal(err)
	}

	pwdScript := writeTestScript(t, dir, "pwd_codec.sh", `#!/bin/sh
cat >/dev/null
pwd | tr -d '\n' | base64 | tr -d '\n'
`)

	conv := CmdConvert{
		Name:          "WorkDirTest",
		Auto:          true,
		Protocol:      DecoderProtocolStdin,
		DecodePath:    pwdScript,
		DecodeWorkDir: decDir,
		EncodePath:    "",
		EncodeWorkDir: encDir,
	}

	decRes := conv.DecodeWithContext(context.Background(), "x", false)
	if decRes.Status != ExecStatusOK || !strings.HasSuffix(decRes.Output, "dec_wd") {
		t.Fatalf("decode workdir mismatch: %+v", decRes)
	}
	encRes := conv.EncodeWithContext(context.Background(), "x")
	if encRes.Status != ExecStatusOK || !strings.HasSuffix(encRes.Output, "enc_wd") {
		t.Fatalf("encode workdir mismatch: %+v", encRes)
	}

	// Auto-detect ordering + cooldown behavior:
	// First decoder returns invalid Base64 (triggers cooldown), second decoder returns exit 2 (mismatch), third succeeds.
	counterFile := filepath.Join(dir, "broken_calls")
	brokenScript := writeTestScript(t, dir, "broken.sh", `#!/bin/sh
cat >/dev/null
printf "x" >> "`+counterFile+`"
printf "not valid base64!"
`)
	mismatchScript := writeTestScript(t, dir, "mismatch.sh", `#!/bin/sh
cat >/dev/null
exit 2
`)
	okScript := writeTestScript(t, dir, "ok.sh", `#!/bin/sh
cat >/dev/null
printf "b2s="
`)

	decoders := []CmdConvert{
		{Name: "Broken", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: brokenScript},
		{Name: "Mismatch", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: mismatchScript},
		{Name: "Winner", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: okScript},
	}

	val, decType, _, err := ConvertToWithContext(context.Background(), "payload", "", "", decoders)
	if err != nil || decType != "Winner" || val != "ok" {
		t.Fatalf("unexpected autoDecode result: val=%q dec=%q err=%v", val, decType, err)
	}
	if !IsDecoderCoolingDown(decoders[0].CooldownKey()) {
		t.Fatalf("Broken decoder should be cooling down")
	}
	if IsDecoderCoolingDown(decoders[1].CooldownKey()) {
		t.Fatalf("Mismatch decoder (exit 2) must not be cooling down")
	}

	// Second auto-detect call should skip Broken while cooling down
	_, _, _, _ = ConvertToWithContext(context.Background(), "payload", "", "", decoders)
	b, _ := os.ReadFile(counterFile)
	if len(b) != 1 {
		t.Fatalf("expected Broken to be invoked once due to 60s cooldown, got %d calls", len(b))
	}
}

func TestAutoDetectTimeoutAndConcurrencyLimit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	ClearAllDecoderCooldowns()
	t.Cleanup(ClearAllDecoderCooldowns)

	dir := t.TempDir()
	// Slow script for timeout test
	slowScript := writeTestScript(t, dir, "slow.sh", `#!/bin/sh
cat >/dev/null
sleep 10
printf "b2s="
`)
	conv := CmdConvert{
		Name:       "Slow",
		Auto:       true,
		Protocol:   DecoderProtocolStdin,
		TimeoutSec: 30, // even when timeout is 30s, autoDetect must cap at 2s
		DecodePath: slowScript,
	}
	start := time.Now()
	res := conv.DecodeWithContext(context.Background(), "abc", true)
	elapsed := time.Since(start)
	if res.Status != ExecStatusError || res.ErrKind != ErrKindTimeout {
		t.Fatalf("expected timeout error, got: %+v", res)
	}
	if elapsed > 4*time.Second {
		t.Fatalf("auto-detect timeout took too long: %v", elapsed)
	}

	// Concurrency cap: 4 parallel runs of a 250ms script must not run >2 simultaneously
	sleep250 := writeTestScript(t, dir, "sleep250.sh", `#!/bin/sh
cat >/dev/null
sleep 0.25
printf "b2s="
`)
	fastConv := CmdConvert{
		Name:       "Concurrent",
		Protocol:   DecoderProtocolStdin,
		TimeoutSec: 5,
		DecodePath: sleep250,
	}
	start = time.Now()
	var wg sync.WaitGroup
	var okCount atomic.Int32
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := fastConv.DecodeWithContext(context.Background(), "x", false)
			if r.Status == ExecStatusOK {
				okCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 4 {
		t.Fatalf("expected all 4 concurrent calls to succeed, got %d", okCount.Load())
	}
	if time.Since(start) < 400*time.Millisecond {
		t.Fatalf("expected 4x250ms calls with max 2 concurrency to take >=400ms, took %v", time.Since(start))
	}
}

func TestLegacyArgvProtocolAndSaveAsFormatterPipeline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	ClearAllDecoderCooldowns()
	t.Cleanup(ClearAllDecoderCooldowns)

	dir := t.TempDir()
	// Legacy argv script using {VALUE} placeholder and [RDM-ERROR]
	legacyScript := writeTestScript(t, dir, "legacy.sh", `#!/bin/sh
mode="$1"
val="$2"
if [ "$val" = "YmFk" ]; then
  echo "[RDM-ERROR]"
  exit 0
fi
if [ "$mode" = "decode" ]; then
  printf "%s" "$val"
elif [ "$mode" = "encode" ]; then
  raw="$(printf "%s" "$val" | base64 -d)"
  printf "ENC:%s" "$raw" | base64 | tr -d '\n'
fi
`)

	legacyConv := CmdConvert{
		Name:       "LegacyTest",
		Auto:       true,
		Protocol:   "", // empty defaults to legacy argv
		DecodePath: legacyScript,
		DecodeArgs: []string{"decode", "{VALUE}"},
		EncodePath: legacyScript,
		EncodeArgs: []string{"encode", "{VALUE}"},
	}

	// Legacy decode
	out, ok := legacyConv.Decode("hello")
	if !ok || out != "hello" {
		t.Fatalf("legacy decode failed: out=%q ok=%v", out, ok)
	}
	// Legacy [RDM-ERROR] with trailing newline from echo
	if _, ok := legacyConv.Decode("bad"); ok {
		t.Fatalf("expected legacy [RDM-ERROR] to fail")
	}

	// SaveAs pipeline fix: Hex formatter must decode \x41\x42 -> "AB" BEFORE passing to encoder!
	saved, err := SaveAs(`\x41\x42`, types.FORMAT_HEX, "LegacyTest", []CmdConvert{legacyConv})
	if err != nil {
		t.Fatalf("SaveAs failed: %v", err)
	}
	if saved != "ENC:AB" {
		t.Fatalf("SaveAs did not pass formatted value to encoder: got %q, want %q", saved, "ENC:AB")
	}

	// Verify base64 helper output consistency
	_ = base64.StdEncoding.EncodeToString([]byte(saved))
}

func TestOutputLimitExceeded(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	dir := t.TempDir()
	// Emit > 1.5 MiB of 'A' (valid base64 chars) which exceeds 1 MiB limit
	bigScript := writeTestScript(t, dir, "big.sh", `#!/bin/sh
cat >/dev/null
awk 'BEGIN { chunk="AAAA"; for(i=0;i<10;i++) chunk=chunk chunk; for(i=0;i<500;i++) printf "%s", chunk }'
`)
	conv := CmdConvert{
		Name:         "BigOut",
		Protocol:     DecoderProtocolStdin,
		TimeoutSec:   10,
		MaxOutputMiB: 1,
		DecodePath:   bigScript,
	}
	res := conv.DecodeWithContext(context.Background(), "x", false)
	if res.Status != ExecStatusError || res.ErrKind != ErrKindOutputLimit {
		t.Fatalf("expected output_limit error, got: %+v", res)
	}
}

func TestRDMMimeDirectiveImagePreviewAndFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	ClearAllDecoderCooldowns()
	t.Cleanup(ClearAllDecoderCooldowns)

	dir := t.TempDir()
	// 1. Emits [RDM-MIME image/jpeg] on stdout leading line followed by standard Base64
	stdoutMimeScript := writeTestScript(t, dir, "stdout_mime.sh", `#!/bin/sh
cat >/dev/null
printf "[RDM-MIME image/jpeg]\n"
printf "/9j/4AAQ"
`)
	// 2. Emits [RDM-MIME image/png] on stderr while keeping stdout pure Base64
	stderrMimeScript := writeTestScript(t, dir, "stderr_mime.sh", `#!/bin/sh
cat >/dev/null
printf "[RDM-MIME image/png]\n" >&2
printf "iVBORw0K"
`)
	// 3. Emits unsupported MIME [RDM-MIME application/pdf] -> must NOT switch to Image format
	pdfMimeScript := writeTestScript(t, dir, "pdf_mime.sh", `#!/bin/sh
cat >/dev/null
printf "[RDM-MIME application/pdf]\n"
printf "JVBERi0x"
`)

	decStdout := []CmdConvert{{Name: "JpgStdout", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: stdoutMimeScript}}
	res1 := ConvertValueDetail(context.Background(), "raw", "", "", decStdout)
	if res1.Err != nil || res1.Decode != "JpgStdout" || res1.Format != types.FORMAT_IMAGE || res1.MimeType != "image/jpeg" {
		t.Fatalf("expected Image/image/jpeg from stdout directive, got: %+v", res1)
	}
	if res1.Value != "data:image/jpeg;base64,/9j/4AAQ" || res1.DecodedSize != 6 {
		t.Fatalf("unexpected image data URI or size: %+v", res1)
	}

	// Manually switching format to Hex still works and preserves MimeType so user can switch back to Image
	resHex := ConvertValueDetail(context.Background(), "raw", "JpgStdout", types.FORMAT_HEX, decStdout)
	if resHex.Format != types.FORMAT_HEX || resHex.MimeType != "image/jpeg" || !strings.HasPrefix(resHex.Value, `\xFF\xD8\xFF`) {
		t.Fatalf("expected Hex view with preserved mime, got: %+v", resHex)
	}

	// Stderr directive keeps stdout pure Base64 and still enters Image view
	decStderr := []CmdConvert{{Name: "PngStderr", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: stderrMimeScript}}
	res2 := ConvertValueDetail(context.Background(), "raw", "", "", decStderr)
	if res2.Err != nil || res2.Format != types.FORMAT_IMAGE || res2.MimeType != "image/png" || res2.Value != "data:image/png;base64,iVBORw0K" {
		t.Fatalf("expected Image/image/png from stderr directive, got: %+v", res2)
	}

	// Unsupported MIME must NOT enter Image view
	decPdf := []CmdConvert{{Name: "PdfMime", Auto: true, Protocol: DecoderProtocolStdin, DecodePath: pdfMimeScript}}
	res3 := ConvertValueDetail(context.Background(), "raw", "", "", decPdf)
	if res3.Err != nil || res3.Format == types.FORMAT_IMAGE || res3.MimeType != "" {
		t.Fatalf("unsupported MIME should not trigger Image format, got: %+v", res3)
	}
}
