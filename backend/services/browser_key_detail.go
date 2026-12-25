package services

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"tinyrdm/backend/types"
	convutil "tinyrdm/backend/utils/convert"
	strutil "tinyrdm/backend/utils/string"

	"github.com/redis/go-redis/v9"
)

func (b *browserService) GetKeyType(param types.KeySummaryParam) (resp types.JSResp) {
	item, err := b.getRedisClient(param.Server, param.DB)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	client, ctx := item.client, item.ctx
	key := strutil.DecodeRedisKey(param.Key)
	var keyType string
	keyType, err = client.Type(ctx, key).Result()
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	if keyType == "none" {
		resp.Msg = "key not exists"
		return
	}

	var data types.KeySummary
	switch keyType {
	case "ReJSON-RL":
		data.Type = "JSON"
	default:
		data.Type = strings.ToLower(keyType)
	}

	resp.Success = true
	resp.Data = data
	return
}

// GetKeySummary get key summary info
func (b *browserService) GetKeySummary(param types.KeySummaryParam) (resp types.JSResp) {
	item, err := b.getRedisClient(param.Server, param.DB)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	client, ctx := item.client, item.ctx
	key := strutil.DecodeRedisKey(param.Key)

	pipe := client.Pipeline()
	typeVal := pipe.Type(ctx, key)
	ttlVal := pipe.TTL(ctx, key)
	_, err = pipe.Exec(ctx)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	if typeVal.Err() != nil {
		resp.Msg = typeVal.Err().Error()
		return
	}
	size, _ := client.MemoryUsage(ctx, key, 0).Result()
	data := types.KeySummary{
		Type: typeVal.Val(),
		Size: size,
	}
	if data.Type == "none" {
		resp.Msg = "key not exists"
		return
	}

	if ttlVal.Err() != nil {
		data.TTL = -1
	} else {
		if ttlVal.Val() < 0 {
			data.TTL = -1
		} else {
			data.TTL = int64(ttlVal.Val().Seconds())
		}
	}

	switch data.Type {
	case "string":
		data.Length, err = client.StrLen(ctx, key).Result()
	case "list":
		data.Length, err = client.LLen(ctx, key).Result()
	case "hash":
		data.Length, err = client.HLen(ctx, key).Result()
	case "set":
		data.Length, err = client.SCard(ctx, key).Result()
	case "zset":
		data.Length, err = client.ZCard(ctx, key).Result()
	case "stream":
		data.Length, err = client.XLen(ctx, key).Result()
	case "ReJSON-RL":
		data.Type = "JSON"
		data.Length = 0
	default:
		err = errors.New("unknown key type")
	}

	if err != nil {
		resp.Msg = err.Error()
		return
	}

	resp.Success = true
	resp.Data = data
	return
}

type keyDetailLoader struct {
	item         *connectionItem
	client       redis.UniversalClient
	ctx          context.Context
	param        types.KeyDetailParam
	key          string
	matchPattern string
	doConvert    bool
	decoder      []convutil.CmdConvert
}

func (l *keyDetailLoader) wrapWildcardMatch() {
	if !strings.HasPrefix(l.matchPattern, "*") {
		l.matchPattern = "*" + l.matchPattern
	}
	if !strings.HasSuffix(l.matchPattern, "*") {
		l.matchPattern = l.matchPattern + "*"
	}
}

func (l *keyDetailLoader) getEntryCursor() (uint64, string, bool) {
	return l.item.getEntryCursor(l.param.DB, l.key, l.matchPattern)
}

func (l *keyDetailLoader) setEntryCursor(cursor uint64) {
	l.item.setEntryCursor(l.param.DB, entryCursor{
		DB:      l.param.DB,
		Type:    "",
		Key:     l.key,
		Pattern: l.matchPattern,
		Cursor:  cursor,
	})
}

func (l *keyDetailLoader) setEntryXLast(last string) {
	l.item.setEntryCursor(l.param.DB, entryCursor{
		DB:      l.param.DB,
		Type:    "",
		Key:     l.key,
		Pattern: l.matchPattern,
		XLast:   last,
	})
}

func (l *keyDetailLoader) loadList() ([]types.ListEntryItem, bool, bool, error) {
	var loadVal []string
	var cursor uint64
	var reset bool
	var subErr error
	doFilter := l.matchPattern != "*"
	if l.param.Full || doFilter {
		// load all
		cursor, reset = 0, true
		loadVal, subErr = l.client.LRange(l.ctx, l.key, 0, -1).Result()
	} else {
		if l.param.Reset {
			cursor, reset = 0, true
		} else {
			cursor, _, reset = l.getEntryCursor()
		}
		scanSize := int64(Preferences().GetScanSize())
		loadVal, subErr = l.client.LRange(l.ctx, l.key, int64(cursor), int64(cursor)+scanSize-1).Result()
		cursor = cursor + uint64(scanSize)
		if len(loadVal) < int(scanSize) {
			cursor = 0
		}
	}
	l.setEntryCursor(cursor)

	items := make([]types.ListEntryItem, 0, len(loadVal))
	for _, val := range loadVal {
		if doFilter && !strings.Contains(val, l.param.MatchPattern) {
			continue
		}
		items = append(items, types.ListEntryItem{
			Index: len(items),
			Value: strutil.EncodeRedisKey(val),
		})
		if l.doConvert {
			if dv, _, _ := convutil.ConvertTo(val, l.param.Decode, l.param.Format, l.decoder); dv != val {
				items[len(items)-1].DisplayValue = dv
			}
		}
	}
	if subErr != nil {
		return items, reset, false, subErr
	}
	return items, reset, cursor == 0, nil
}

func (l *keyDetailLoader) loadHash() ([]types.HashEntryItem, bool, bool, error) {
	l.wrapWildcardMatch()
	var items []types.HashEntryItem
	var loadedVal []string
	var cursor uint64
	var reset bool
	var subErr error
	scanSize := int64(Preferences().GetScanSize())
	if l.param.Full || l.matchPattern != "*" {
		// load all
		cursor, reset = 0, true
		items = []types.HashEntryItem{}
		for {
			loadedVal, cursor, subErr = l.client.HScan(l.ctx, l.key, cursor, l.matchPattern, scanSize).Result()
			if subErr != nil {
				return nil, reset, false, subErr
			}
			for i := 0; i < len(loadedVal); i += 2 {
				items = append(items, types.HashEntryItem{
					Key:   loadedVal[i],
					Value: strutil.EncodeRedisKey(loadedVal[i+1]),
				})
				if l.doConvert {
					if dv, _, _ := convutil.ConvertTo(loadedVal[i+1], l.param.Decode, l.param.Format, l.decoder); dv != loadedVal[i+1] {
						items[len(items)-1].DisplayValue = dv
					}
				}
			}
			if cursor == 0 {
				break
			}
		}
	} else {
		if l.param.Reset {
			cursor, reset = 0, true
		} else {
			cursor, _, reset = l.getEntryCursor()
		}
		loadedVal, cursor, subErr = l.client.HScan(l.ctx, l.key, cursor, l.matchPattern, scanSize).Result()
		if subErr != nil {
			return nil, reset, false, subErr
		}
		loadedLen := len(loadedVal)
		items = make([]types.HashEntryItem, loadedLen/2)
		for i := 0; i < loadedLen; i += 2 {
			items[i/2].Key = loadedVal[i]
			items[i/2].Value = strutil.EncodeRedisKey(loadedVal[i+1])
			if l.doConvert {
				if dv, _, _ := convutil.ConvertTo(loadedVal[i+1], l.param.Decode, l.param.Format, l.decoder); dv != loadedVal[i+1] {
					items[i/2].DisplayValue = dv
				}
			}
		}
	}
	l.setEntryCursor(cursor)
	return items, reset, cursor == 0, nil
}

func (l *keyDetailLoader) loadSet() ([]types.SetEntryItem, bool, bool, error) {
	l.wrapWildcardMatch()
	var items []types.SetEntryItem
	var cursor uint64
	var reset bool
	var subErr error
	var loadedKey []string
	scanSize := int64(Preferences().GetScanSize())
	if l.param.Full || l.matchPattern != "*" {
		// load all
		cursor, reset = 0, true
		items = []types.SetEntryItem{}
		for {
			loadedKey, cursor, subErr = l.client.SScan(l.ctx, l.key, cursor, l.matchPattern, scanSize).Result()
			if subErr != nil {
				return items, reset, false, subErr
			}
			for _, val := range loadedKey {
				items = append(items, types.SetEntryItem{
					Value: strutil.EncodeRedisKey(val),
				})
				if l.doConvert {
					if dv, _, _ := convutil.ConvertTo(val, l.param.Decode, l.param.Format, l.decoder); dv != val {
						items[len(items)-1].DisplayValue = dv
					}
				}
			}
			if cursor == 0 {
				break
			}
		}
	} else {
		if l.param.Reset {
			cursor, reset = 0, true
		} else {
			cursor, _, reset = l.getEntryCursor()
		}
		loadedKey, cursor, subErr = l.client.SScan(l.ctx, l.key, cursor, l.matchPattern, scanSize).Result()
		items = make([]types.SetEntryItem, len(loadedKey))
		for i, val := range loadedKey {
			items[i].Value = strutil.EncodeRedisKey(val)
			if l.doConvert {
				if dv, _, _ := convutil.ConvertTo(val, l.param.Decode, l.param.Format, l.decoder); dv != val {
					items[i].DisplayValue = dv
				}
			}
		}
	}
	l.setEntryCursor(cursor)
	return items, reset, cursor == 0, nil
}

func (l *keyDetailLoader) loadZSet() ([]types.ZSetEntryItem, bool, bool, error) {
	l.wrapWildcardMatch()
	var items []types.ZSetEntryItem
	var reset bool
	var cursor uint64
	var err error
	scanSize := int64(Preferences().GetScanSize())
	doFilter := l.matchPattern != "*"
	if l.param.Full || doFilter {
		// load all
		var loadedVal []string
		cursor, reset = 0, true
		items = []types.ZSetEntryItem{}
		for {
			loadedVal, cursor, err = l.client.ZScan(l.ctx, l.key, cursor, l.matchPattern, scanSize).Result()
			if err != nil {
				return items, reset, false, err
			}
			var score float64
			for i := 0; i < len(loadedVal); i += 2 {
				if score, err = strconv.ParseFloat(loadedVal[i+1], 64); err == nil {
					items = append(items, types.ZSetEntryItem{
						Value: strutil.EncodeRedisKey(loadedVal[i]),
						Score: score,
					})
					if l.doConvert {
						if dv, _, _ := convutil.ConvertTo(loadedVal[i], l.param.Decode, l.param.Format, l.decoder); dv != loadedVal[i] {
							items[len(items)-1].DisplayValue = dv
						}
					}
				}
			}
			if cursor == 0 {
				break
			}
		}
	} else {
		if l.param.Reset {
			cursor, reset = 0, true
		} else {
			cursor, _, reset = l.getEntryCursor()
		}
		var loadedVal []redis.Z
		loadedVal, err = l.client.ZRangeWithScores(l.ctx, l.key, int64(cursor), int64(cursor)+scanSize-1).Result()
		cursor = cursor + uint64(scanSize)
		if len(loadedVal) < int(scanSize) {
			cursor = 0
		}

		items = make([]types.ZSetEntryItem, 0, len(loadedVal))
		for _, z := range loadedVal {
			val := strutil.AnyToString(z.Member, "", 0)
			if doFilter && !strings.Contains(val, l.param.MatchPattern) {
				continue
			}
			entry := types.ZSetEntryItem{
				Value: strutil.EncodeRedisKey(val),
			}
			if math.IsInf(z.Score, 1) {
				entry.ScoreStr = "+inf"
			} else if math.IsInf(z.Score, -1) {
				entry.ScoreStr = "-inf"
			} else {
				entry.Score = z.Score
			}
			items = append(items, entry)
			if l.doConvert {
				if dv, _, _ := convutil.ConvertTo(val, l.param.Decode, l.param.Format, l.decoder); dv != val {
					items[len(items)-1].DisplayValue = dv
				}
			}
		}
	}
	l.setEntryCursor(cursor)
	return items, reset, cursor == 0, nil
}

func (l *keyDetailLoader) loadStream() ([]types.StreamEntryItem, bool, bool, error) {
	var msgs []redis.XMessage
	var last string
	var reset bool
	var err error
	doFilter := l.matchPattern != "*"
	if l.param.Full || doFilter {
		// load all
		last, reset = "", true
		msgs, err = l.client.XRevRange(l.ctx, l.key, "+", "-").Result()
	} else {
		scanSize := int64(Preferences().GetScanSize())
		if l.param.Reset {
			last = ""
		} else {
			_, last, reset = l.getEntryCursor()
		}
		if len(last) <= 0 {
			last = "+"
		}
		if last != "+" {
			// add 1 more item when continue scan
			msgs, err = l.client.XRevRangeN(l.ctx, l.key, last, "-", scanSize+1).Result()
			if len(msgs) > 0 {
				msgs = msgs[1:]
			}
		} else {
			msgs, err = l.client.XRevRangeN(l.ctx, l.key, last, "-", scanSize).Result()
		}
		scanCount := len(msgs)
		if scanCount <= 0 || scanCount < int(scanSize) {
			last = ""
		} else if scanCount > 0 {
			last = msgs[scanCount-1].ID
		}
	}
	l.setEntryXLast(last)
	items := make([]types.StreamEntryItem, 0, len(msgs))
	for _, msg := range msgs {
		it := types.StreamEntryItem{
			ID:    msg.ID,
			Value: msg.Values,
		}
		var displayValue strings.Builder
		for k, v := range msg.Values {
			if displayValue.Len() > 0 {
				displayValue.WriteString(", ")
			}
			if str, ok := v.(string); ok {
				displayValue.WriteByte('"')
				displayValue.WriteString(k)
				displayValue.WriteByte('"')
				displayValue.WriteByte(':')
				displayValue.WriteString(str)
			}
		}
		it.DisplayValue = displayValue.String()
		if doFilter && !strings.Contains(it.DisplayValue, l.param.MatchPattern) {
			continue
		}
		items = append(items, it)
	}
	if err != nil {
		return items, reset, false, err
	}
	return items, reset, last == "", nil
}

// GetKeyDetail get key detail
func (b *browserService) GetKeyDetail(param types.KeyDetailParam) (resp types.JSResp) {
	item, err := b.getRedisClient(param.Server, param.DB)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	client, ctx := item.client, item.ctx
	key := strutil.DecodeRedisKey(param.Key)
	var keyType string
	keyType, err = client.Type(ctx, key).Result()
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	if keyType == "none" {
		resp.Msg = "key not exists"
		return
	}

	matchPattern := param.MatchPattern
	if len(matchPattern) <= 0 {
		matchPattern = "*"
	}
	loader := &keyDetailLoader{
		item:         item,
		client:       client,
		ctx:          ctx,
		param:        param,
		key:          key,
		matchPattern: matchPattern,
		doConvert: (len(param.Decode) > 0 && param.Decode != types.DECODE_NONE) ||
			(len(param.Format) > 0 && param.Format != types.FORMAT_RAW),
		decoder: Preferences().GetDecoder(),
	}

	var data types.KeyDetail
	data.KeyType = strings.ToLower(keyType)

	switch data.KeyType {
	case "string":
		var str string
		str, err = client.Get(ctx, key).Result()
		data.Value = strutil.EncodeRedisKey(str)

	case "list":
		data.Value, data.Reset, data.End, err = loader.loadList()
		data.Match, data.Decode, data.Format = param.MatchPattern, param.Decode, param.Format

	case "hash":
		data.Value, data.Reset, data.End, err = loader.loadHash()
		data.Match, data.Decode, data.Format = param.MatchPattern, param.Decode, param.Format

	case "set":
		data.Value, data.Reset, data.End, err = loader.loadSet()
		data.Match, data.Decode, data.Format = param.MatchPattern, param.Decode, param.Format

	case "zset":
		data.Value, data.Reset, data.End, err = loader.loadZSet()
		data.Match, data.Decode, data.Format = param.MatchPattern, param.Decode, param.Format

	case "stream":
		data.Value, data.Reset, data.End, err = loader.loadStream()
		data.Match, data.Decode, data.Format = param.MatchPattern, param.Decode, param.Format

	case "rejson-rl":
		var jsonStr string
		data.KeyType = "JSON"
		jsonStr, err = client.JSONGet(ctx, key).Result()
		data.Value, data.Decode, data.Format = convutil.ConvertTo(jsonStr, types.DECODE_NONE, types.FORMAT_JSON, nil)
	}
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	resp.Success = true
	resp.Data = data
	return
}

// ConvertValue convert value with decode method and format
// blank decode indicate auto decode
// blank format indicate auto format
func (b *browserService) ConvertValue(value any, decode, format string) (resp types.JSResp) {
	return b.ConvertValueWithSession(value, decode, format, "")
}

// ConvertValueWithSession converts value and cancels any previous in-flight conversion for the same sessionKey.
func (b *browserService) ConvertValueWithSession(value any, decode, format, sessionKey string) (resp types.JSResp) {
	str := strutil.DecodeRedisKey(value)
	ctx := b.ctx
	if ctx == nil {
		ctx = context.Background()
	}

	if sessionKey != "" {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		b.convertMu.Lock()
		if b.convertCancels == nil {
			b.convertCancels = map[string]convertCancelEntry{}
		}
		if prev, ok := b.convertCancels[sessionKey]; ok {
			prev.cancel()
		}
		b.convertSeq++
		reqID := b.convertSeq
		b.convertCancels[sessionKey] = convertCancelEntry{id: reqID, cancel: cancel}
		b.convertMu.Unlock()

		defer func() {
			cancel()
			b.convertMu.Lock()
			if cur, ok := b.convertCancels[sessionKey]; ok && cur.id == reqID {
				delete(b.convertCancels, sessionKey)
			}
			b.convertMu.Unlock()
		}()
	}

	res := convutil.ConvertValueDetail(ctx, str, decode, format, Preferences().GetDecoder())
	data := map[string]any{
		"value":       res.Value,
		"decode":      res.Decode,
		"format":      res.Format,
		"mime":        res.MimeType,
		"decodedSize": res.DecodedSize,
	}
	if res.Err != nil {
		if errors.Is(res.Err, context.Canceled) {
			data["canceled"] = true
		} else {
			data["decodeError"] = res.Err.Error()
		}
	}
	resp.Success = true
	resp.Data = data
	return
}
