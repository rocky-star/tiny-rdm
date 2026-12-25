package convutil

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"tinyrdm/backend/types"
	strutil "tinyrdm/backend/utils/string"
)

type DataConvert interface {
	Enable() bool
	Encode(string) (string, bool)
	Decode(string) (string, bool)
}

var (
	jsonConv    JsonConvert
	uniJsonConv UnicodeJsonConvert
	yamlConv    YamlConvert
	xmlConv     XmlConvert
	base64Conv  Base64Convert
	binaryConv  BinaryConvert
	bitSetConv  BitSetConvert
	hexConv     HexConvert
	gzipConv    GZipConvert
	deflateConv DeflateConvert
	zstdConv    ZStdConvert
	lz4Conv     LZ4Convert
	brotliConv  BrotliConvert
	msgpackConv MsgpackConvert
	phpConv     = NewPhpConvert()
	pickleConv  = NewPickleConvert()
)

var BuildInFormatters = map[string]DataConvert{
	types.FORMAT_JSON:         jsonConv,
	types.FORMAT_UNICODE_JSON: uniJsonConv,
	types.FORMAT_YAML:         yamlConv,
	types.FORMAT_XML:          xmlConv,
	types.FORMAT_HEX:          hexConv,
	types.FORMAT_BINARY:       binaryConv,
	types.FORMAT_BITSET:       bitSetConv,
}

var BuildInDecoders = map[string]DataConvert{
	types.DECODE_BASE64:  base64Conv,
	types.DECODE_GZIP:    gzipConv,
	types.DECODE_DEFLATE: deflateConv,
	types.DECODE_ZSTD:    zstdConv,
	types.DECODE_LZ4:     lz4Conv,
	types.DECODE_BROTLI:  brotliConv,
	types.DECODE_MSGPACK: msgpackConv,
	types.DECODE_PHP:     phpConv,
	types.DECODE_PICKLE:  pickleConv,
}

var DefaultBuiltInDecoderOrder = []string{
	types.DECODE_BASE64,
	types.DECODE_GZIP,
	types.DECODE_DEFLATE,
	types.DECODE_ZSTD,
	types.DECODE_LZ4,
	types.DECODE_BROTLI,
	types.DECODE_MSGPACK,
	types.DECODE_PHP,
	types.DECODE_PICKLE,
}

// DefaultBuiltInAutoDetect returns whether a built-in decoder participates in auto-detect by default.
func DefaultBuiltInAutoDetect(name string) bool {
	switch name {
	case types.DECODE_DEFLATE, types.DECODE_BROTLI:
		return false
	default:
		return true
	}
}

func hasUnifiedDecoderOrder(decoders []CmdConvert) bool {
	for _, d := range decoders {
		if d.BuiltIn {
			return true
		}
	}
	return false
}

func findCustomDecoder(decodeType string, customDecoder []CmdConvert) (CmdConvert, bool) {
	for _, decoder := range customDecoder {
		if decoder.BuiltIn || decoder.Disabled {
			continue
		}
		if decoder.Name == decodeType {
			return decoder, true
		}
	}
	for _, decoder := range customDecoder {
		if decoder.BuiltIn || decoder.Disabled {
			continue
		}
		if strings.EqualFold(decoder.Name, decodeType) {
			return decoder, true
		}
	}
	return CmdConvert{}, false
}

func tryAutoBuiltIn(ctx context.Context, name, str string) (string, bool, error) {
	switch name {
	case types.DECODE_BASE64:
		if len(str)%4 == 0 && len(str) >= 12 && !strutil.IsSameChar(str) {
			if value, ok := base64Conv.Decode(str); ok {
				return value, true, nil
			}
		}
		return "", false, nil
	case types.DECODE_PHP:
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if value, ok := phpConv.Decode(str); ok {
			return value, true, nil
		}
		return "", false, nil
	case types.DECODE_PICKLE:
		if ctx.Err() != nil {
			return "", false, ctx.Err()
		}
		if value, ok := pickleConv.Decode(str); ok {
			return value, true, nil
		}
		return "", false, nil
	default:
		if conv, ok := BuildInDecoders[name]; ok && conv.Enable() {
			if value, ok := conv.Decode(str); ok {
				return value, true, nil
			}
		}
		return "", false, nil
	}
}

type ConvertResult struct {
	Value       string
	Decode      string
	Format      string
	MimeType    string
	DecodedSize int
	Err         error
}

// ConvertTo convert string to specified type
// @param decodeType empty string indicates automatic detection
// @param formatType empty string indicates automatic detection
// @param custom decoder if any
func ConvertTo(str, decodeType, formatType string, customDecoder []CmdConvert) (value, resultDecode, resultFormat string) {
	res := ConvertValueDetail(context.Background(), str, decodeType, formatType, customDecoder)
	return res.Value, res.Decode, res.Format
}

// ConvertToWithContext converts string with cancellation support and surfaces manual custom decoder errors.
func ConvertToWithContext(ctx context.Context, str, decodeType, formatType string, customDecoder []CmdConvert) (value, resultDecode, resultFormat string, err error) {
	res := ConvertValueDetail(ctx, str, decodeType, formatType, customDecoder)
	return res.Value, res.Decode, res.Format, res.Err
}

// ConvertValueDetail converts string with full metadata including external decoder MIME directives.
func ConvertValueDetail(ctx context.Context, str, decodeType, formatType string, customDecoder []CmdConvert) ConvertResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(str) <= 0 {
		// empty content
		resFormat := formatType
		if len(resFormat) <= 0 {
			resFormat = types.FORMAT_RAW
		}
		resDecode := decodeType
		if len(resDecode) <= 0 {
			resDecode = types.DECODE_NONE
		}
		return ConvertResult{
			Decode: resDecode,
			Format: resFormat,
		}
	}

	// decode first
	decodedVal, resultDecode, mimeType, err := decodeWithContext(ctx, str, decodeType, customDecoder)
	if err != nil && errors.Is(err, context.Canceled) {
		resFormat := formatType
		if len(resFormat) <= 0 {
			resFormat = types.FORMAT_RAW
		}
		return ConvertResult{
			Value:  decodedVal,
			Decode: resultDecode,
			Format: resFormat,
			Err:    err,
		}
	}

	res := ConvertResult{
		Decode:      resultDecode,
		DecodedSize: len(decodedVal),
		Err:         err,
	}

	// Only enter Image view when external decoder explicitly reports a supported [RDM-MIME image/...] directive
	if normMime, isImg := NormalizeSupportedImageMime(mimeType); isImg {
		res.MimeType = normMime
		if len(formatType) <= 0 || formatType == types.FORMAT_IMAGE {
			res.Value = EncodeImageDataURI(normMime, []byte(decodedVal))
			res.Format = types.FORMAT_IMAGE
			return res
		}
	}

	// Format as text/hex/etc.
	if len(formatType) <= 0 || formatType == types.FORMAT_IMAGE {
		res.Value, res.Format = autoViewAs(decodedVal)
	} else {
		res.Value, res.Format = viewAs(decodedVal, formatType)
	}
	return res
}

func decodeWithContext(ctx context.Context, str, decodeType string, customDecoder []CmdConvert) (value, resultDecode, mimeType string, err error) {
	if len(decodeType) > 0 {
		value = str
		resultDecode = decodeType
		if decodeType == types.DECODE_NONE {
			return
		}

		// Custom decoders take precedence over built-in decoders if names collide
		if decoder, ok := findCustomDecoder(decodeType, customDecoder); ok {
			res := decoder.DecodeWithContext(ctx, str, false)
			if res.Status == ExecStatusOK {
				ClearDecoderCooldown(decoder.CooldownKey())
				value = res.Output
				mimeType = res.MimeType
				return
			}
			if res.ErrKind == ErrKindCanceled {
				err = context.Canceled
				return
			}
			err = errors.New(res.FormatError(decoder.Name, "decode"))
			return
		}

		if buildinDecoder, ok := BuildInDecoders[decodeType]; ok {
			if decodedStr, ok := buildinDecoder.Decode(str); ok {
				value = decodedStr
			}
		}
		return
	}

	value, resultDecode, mimeType, err = autoDecodeWithContext(ctx, str, customDecoder)
	return
}

// attempt try possible decode method
// if no decode is possible, it will return the origin string value and "none" decode type
func autoDecodeWithContext(ctx context.Context, str string, customDecoder []CmdConvert) (value, resultDecode, mimeType string, err error) {
	if len(str) > 0 {
		// pure digit content may incorrect regard as some encoded type, skip decode
		if match, _ := regexp.MatchString(`^\d+$`, str); !match {
			if hasUnifiedDecoderOrder(customDecoder) {
				// Unified built-in + external decoder priority order
				for _, decoder := range customDecoder {
					if decoder.Disabled || !decoder.Auto {
						continue
					}
					if ctx.Err() != nil {
						return str, types.DECODE_NONE, "", ctx.Err()
					}
					if decoder.BuiltIn {
						v, ok, bErr := tryAutoBuiltIn(ctx, decoder.Name, str)
						if bErr != nil {
							return str, types.DECODE_NONE, "", bErr
						}
						if ok {
							return v, decoder.Name, "", nil
						}
						continue
					}
					cooldownKey := decoder.CooldownKey()
					if IsDecoderCoolingDown(cooldownKey) {
						continue
					}
					res := decoder.DecodeWithContext(ctx, str, true)
					if res.Status == ExecStatusOK {
						return res.Output, decoder.Name, res.MimeType, nil
					}
					if res.ErrKind == ErrKindCanceled {
						return str, types.DECODE_NONE, "", context.Canceled
					}
					if res.ShouldTriggerCooldown() {
						MarkDecoderCooldown(cooldownKey)
					}
				}
				return str, types.DECODE_NONE, "", nil
			}

			// Default fallback order when caller only passes external decoders (no unified built-in rules)
			for _, name := range DefaultBuiltInDecoderOrder {
				if !DefaultBuiltInAutoDetect(name) {
					continue
				}
				v, ok, bErr := tryAutoBuiltIn(ctx, name, str)
				if bErr != nil {
					return str, types.DECODE_NONE, "", bErr
				}
				if ok {
					return v, name, "", nil
				}
			}

			// try decode with custom decoders in configured order
			for _, decoder := range customDecoder {
				if decoder.Disabled || !decoder.Auto {
					continue
				}
				if ctx.Err() != nil {
					return str, types.DECODE_NONE, "", ctx.Err()
				}
				cooldownKey := decoder.CooldownKey()
				if IsDecoderCoolingDown(cooldownKey) {
					continue
				}
				res := decoder.DecodeWithContext(ctx, str, true)
				if res.Status == ExecStatusOK {
					return res.Output, decoder.Name, res.MimeType, nil
				}
				if res.ErrKind == ErrKindCanceled {
					return str, types.DECODE_NONE, "", context.Canceled
				}
				if res.ShouldTriggerCooldown() {
					MarkDecoderCooldown(cooldownKey)
				}
			}
		}
	}

	value = str
	resultDecode = types.DECODE_NONE
	return
}

func viewAs(str, formatType string) (value, resultFormat string) {
	if len(formatType) > 0 {
		value = str
		if buildinFormatter, ok := BuildInFormatters[formatType]; ok {
			if formattedStr, ok := buildinFormatter.Decode(str); ok {
				value = formattedStr
			}
		}
		resultFormat = formatType
		return
	}
	return
}

// attempt automatic convert to possible types
// if no conversion is possible, it will return the origin string value and "plain text" type
func autoViewAs(str string) (value, resultFormat string) {
	if len(str) > 0 {
		var ok bool
		if value, ok = jsonConv.Decode(str); ok {
			resultFormat = types.FORMAT_JSON
			return
		}

		if value, ok = yamlConv.Decode(str); ok {
			resultFormat = types.FORMAT_YAML
			return
		}

		if value, ok = xmlConv.Decode(str); ok {
			resultFormat = types.FORMAT_XML
			return
		}

		if strutil.ContainsBinary(str) {
			if value, ok = hexConv.Decode(str); ok {
				resultFormat = types.FORMAT_HEX
				return
			}
		}
	}

	value = str
	resultFormat = types.FORMAT_RAW
	return
}

func SaveAs(str, format, decode string, customDecoder []CmdConvert) (value string, err error) {
	return SaveAsWithContext(context.Background(), str, format, decode, customDecoder)
}

func SaveAsWithContext(ctx context.Context, str, format, decode string, customDecoder []CmdConvert) (value string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	value = str
	if format == types.FORMAT_IMAGE {
		if raw, ok := DecodeImageDataURI(str); ok {
			value = string(raw)
		} else {
			err = errors.New("invalid image data")
			return
		}
	} else if buildingFormatter, ok := BuildInFormatters[format]; ok {
		if formattedStr, ok := buildingFormatter.Encode(str); ok {
			value = formattedStr
		} else {
			err = errors.New("invalid " + format + " data")
			return
		}
	}

	if decode == "" || decode == types.DECODE_NONE {
		return
	}

	// Custom decoders take precedence over built-in decoders if names collide
	if decoder, ok := findCustomDecoder(decode, customDecoder); ok {
		res := decoder.EncodeWithContext(ctx, value)
		if res.Status == ExecStatusOK {
			value = res.Output
			return
		}
		err = errors.New(res.FormatError(decoder.Name, "encode"))
		return
	}

	if buildinDecoder, ok := BuildInDecoders[decode]; ok {
		if encodedValue, ok := buildinDecoder.Encode(value); ok {
			value = encodedValue
		} else {
			err = fmt.Errorf("fail to build %s", decode)
		}
		return
	}
	return
}
