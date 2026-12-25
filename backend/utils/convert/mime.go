package convutil

import (
	"bytes"
	"encoding/base64"
	"regexp"
	"strings"
)

var rdmMimeDirectiveRegex = regexp.MustCompile(`(?i)^\[RDM-MIME\s+([a-z0-9.+_-]+/[a-z0-9.+_-]+)\]$`)

var supportedImageMimes = map[string]string{
	"image/jpeg":               "image/jpeg",
	"image/jpg":                "image/jpeg",
	"image/png":                "image/png",
	"image/gif":                "image/gif",
	"image/webp":               "image/webp",
	"image/bmp":                "image/bmp",
	"image/x-ms-bmp":           "image/bmp",
	"image/x-icon":             "image/x-icon",
	"image/vnd.microsoft.icon": "image/vnd.microsoft.icon",
	"image/avif":               "image/avif",
	"image/jxl":                "image/jxl",
	"image/svg+xml":            "image/svg+xml",
}

// NormalizeSupportedImageMime normalizes a MIME string and reports whether it is a supported image type.
func NormalizeSupportedImageMime(mime string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(mime))
	if semi := strings.IndexByte(key, ';'); semi >= 0 {
		key = strings.TrimSpace(key[:semi])
	}
	norm, ok := supportedImageMimes[key]
	return norm, ok
}

// extractMimeFromStdout checks if the first non-empty line of stdout is a [RDM-MIME <type>] directive.
// If matched, it returns the lowercased MIME type and the remaining payload bytes after that line.
func extractMimeFromStdout(raw []byte) (string, []byte) {
	// Skip leading blank lines (\r or \n)
	i := 0
	for i < len(raw) && (raw[i] == '\r' || raw[i] == '\n') {
		i++
	}
	rest := raw[i:]
	if len(rest) == 0 {
		return "", raw
	}

	lineEnd := bytes.IndexByte(rest, '\n')
	var firstLine []byte
	var after []byte
	if lineEnd >= 0 {
		firstLine = rest[:lineEnd]
		after = rest[lineEnd+1:]
	} else {
		firstLine = rest
		after = nil
	}

	trimmedLine := strings.TrimSpace(string(firstLine))
	matches := rdmMimeDirectiveRegex.FindStringSubmatch(trimmedLine)
	if len(matches) == 2 {
		return strings.ToLower(matches[1]), after
	}
	return "", raw
}

// extractMimeFromStderr extracts any [RDM-MIME <type>] directive line from stderr
// and returns the remaining diagnostic text without the directive line.
func extractMimeFromStderr(stderr string) (string, string) {
	if stderr == "" {
		return "", ""
	}
	lines := strings.Split(stderr, "\n")
	var mime string
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if matches := rdmMimeDirectiveRegex.FindStringSubmatch(trimmed); len(matches) == 2 {
			if mime == "" {
				mime = strings.ToLower(matches[1])
			}
			continue
		}
		kept = append(kept, line)
	}
	return mime, strings.TrimSpace(strings.Join(kept, "\n"))
}

// EncodeImageDataURI encodes raw image bytes as a data URI for frontend rendering.
func EncodeImageDataURI(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

// DecodeImageDataURI decodes a data:image/...;base64,... string back to raw bytes.
func DecodeImageDataURI(dataURI string) ([]byte, bool) {
	const prefix = "data:image/"
	if !strings.HasPrefix(dataURI, prefix) {
		return nil, false
	}
	idx := strings.Index(dataURI, ";base64,")
	if idx < 0 {
		return nil, false
	}
	b64 := dataURI[idx+len(";base64,"):]
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, false
	}
	return raw, true
}
