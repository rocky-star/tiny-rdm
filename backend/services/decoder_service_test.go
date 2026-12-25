package services

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"tinyrdm/backend/types"
	convutil "tinyrdm/backend/utils/convert"
)

func TestPreferencesTestDecoderRoundtripAndValidation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "echo_codec.sh")
	body := `#!/bin/sh
mode="$1"
input="$(cat)"
if [ "$mode" = "decode" ]; then
  if [ "$input" = "bm9tYXRjaA==" ]; then
    exit 2
  fi
  raw="$(printf "%s" "$input" | base64 -d)"
  printf "DEC:%s" "$raw" | base64 | tr -d '\n'
  exit 0
elif [ "$mode" = "encode" ]; then
  raw="$(printf "%s" "$input" | base64 -d)"
  printf "%s" "${raw#DEC:}" | base64 | tr -d '\n'
  exit 0
fi
echo "bad mode" >&2
exit 1
`
	if err := os.WriteFile(script, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}

	svc := Preferences()
	decoder := types.PreferencesDecoder{
		Name:       "RoundtripTest",
		Enable:     true,
		Auto:       true,
		Protocol:   "stdin",
		TimeoutSec: 5,
		DecodePath: script,
		DecodeArgs: []string{"decode"},
		EncodePath: "", // should reuse DecodePath
		EncodeArgs: []string{"encode"},
	}

	// 1. Valid roundtrip
	inB64 := base64.StdEncoding.EncodeToString([]byte("hello world"))
	resp := svc.TestDecoder(types.TestDecoderParam{
		Decoder:     decoder,
		InputBase64: inB64,
		Mode:        "roundtrip",
	})
	if !resp.Success {
		t.Fatalf("TestDecoder failed: %s", resp.Msg)
	}
	data := resp.Data.(map[string]any)
	decStep := data["decode"].(testDecoderStepResult)
	encStep := data["encode"].(testDecoderStepResult)
	if !decStep.OK || decStep.OutputText != "DEC:hello world" {
		t.Fatalf("unexpected decode step: %+v", decStep)
	}
	if !encStep.OK || data["matched"] != true {
		t.Fatalf("unexpected encode step: %+v matched=%v", encStep, data["matched"])
	}

	// 2. Exit code 2 must be reported as failure in manual test
	resp2 := svc.TestDecoder(types.TestDecoderParam{
		Decoder:     decoder,
		InputBase64: base64.StdEncoding.EncodeToString([]byte("nomatch")),
		Mode:        "decode",
	})
	if !resp2.Success {
		t.Fatalf("TestDecoder returned RPC error: %s", resp2.Msg)
	}
	decStep2 := resp2.Data.(map[string]any)["decode"].(testDecoderStepResult)
	if decStep2.OK || decStep2.ExitCode != 2 {
		t.Fatalf("expected exit code 2 failure in manual test, got %+v", decStep2)
	}

	// 3. Invalid Base64 input rejected
	resp3 := svc.TestDecoder(types.TestDecoderParam{
		Decoder:     decoder,
		InputBase64: "SGV sbG8=",
		Mode:        "decode",
	})
	if resp3.Success {
		t.Fatalf("expected invalid Base64 test input to fail")
	}
}

func TestResolveUnifiedDecodersPriorityAndBuiltInToggles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell test scripts require POSIX sh")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "custom_first.sh")
	body := `#!/bin/sh
cat >/dev/null
printf "Y3VzdG9t"
`
	if err := os.WriteFile(script, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}

	// Base64-encoded string >= 12 chars ("Hello World!" -> "SGVsbG8gV29ybGQh")
	b64Payload := base64.StdEncoding.EncodeToString([]byte("Hello World!"))

	// Case 1: Custom decoder placed BEFORE Base64 in decoder_rules must win over built-in Base64
	pref1 := types.Preferences{
		Decoder: []types.PreferencesDecoder{
			{
				Name:       "CustomFirst",
				Enable:     true,
				Auto:       true,
				Protocol:   "stdin",
				DecodePath: script,
			},
		},
		DecoderRules: []types.PreferencesDecoderRule{
			{Name: "CustomFirst", Enable: true, Auto: true},
			{Name: types.DECODE_BASE64, Enable: true, Auto: true},
		},
	}
	unified1 := ResolveUnifiedDecoders(pref1)
	if len(unified1) < 10 || unified1[0].Name != "CustomFirst" || unified1[1].Name != types.DECODE_BASE64 {
		t.Fatalf("unexpected unified order: %+v", unified1[:3])
	}

	val1, dec1, _ := convutil.ConvertTo(b64Payload, "", "", unified1)
	if dec1 != "CustomFirst" || val1 != "custom" {
		t.Fatalf("expected CustomFirst to win before Base64, got dec=%q val=%q", dec1, val1)
	}

	// Case 2: Disabling Base64 (with no matching external decoder) leaves payload undecoded (None)
	pref2 := types.Preferences{
		DecoderRules: []types.PreferencesDecoderRule{
			{Name: types.DECODE_BASE64, Enable: false, Auto: true},
		},
	}
	unified2 := ResolveUnifiedDecoders(pref2)
	val2, dec2, _ := convutil.ConvertTo(b64Payload, "", "", unified2)
	if dec2 != types.DECODE_NONE || val2 != b64Payload {
		t.Fatalf("expected disabled Base64 to be skipped, got dec=%q val=%q", dec2, val2)
	}
}
