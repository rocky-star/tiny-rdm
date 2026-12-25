package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"tinyrdm/backend/consts"
	storage2 "tinyrdm/backend/storage"
	"tinyrdm/backend/types"
	convutil "tinyrdm/backend/utils/convert"

	"github.com/adrg/sysfont"
)

type preferencesService struct {
	pref          *storage2.PreferencesStorage
	clientVersion string
}

var preferences *preferencesService
var oncePreferences sync.Once

func Preferences() *preferencesService {
	oncePreferences.Do(func() {
		preferences = &preferencesService{
			pref:          storage2.NewPreferences(),
			clientVersion: "",
		}
	})
	return preferences
}

func (p *preferencesService) GetPreferences() (resp types.JSResp) {
	resp.Data = p.pref.GetPreferences()
	resp.Success = true
	return
}

func (p *preferencesService) SetPreferences(pf types.Preferences) (resp types.JSResp) {
	err := p.pref.SetPreferences(&pf)
	if err != nil {
		resp.Msg = err.Error()
		return
	}

	convutil.ClearAllDecoderCooldowns()
	p.UpdateEnv()
	resp.Success = true
	return
}

func (p *preferencesService) UpdatePreferences(value map[string]any) (resp types.JSResp) {
	err := p.pref.UpdatePreferences(value)
	if err != nil {
		resp.Msg = err.Error()
		return
	}
	resp.Success = true
	return
}

func (p *preferencesService) RestorePreferences() (resp types.JSResp) {
	defaultPref := p.pref.RestoreDefault()
	resp.Data = map[string]any{
		"pref": defaultPref,
	}
	resp.Success = true
	return
}

type FontItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (p *preferencesService) GetFontList() (resp types.JSResp) {
	finder := sysfont.NewFinder(nil)
	seenFonts := map[string]struct{}{}
	var fontList []FontItem
	for _, font := range finder.List() {
		if len(font.Family) > 0 && !strings.HasPrefix(font.Family, ".") {
			if _, exists := seenFonts[font.Family]; !exists {
				seenFonts[font.Family] = struct{}{}
				fontList = append(fontList, FontItem{
					Name: font.Family,
					Path: font.Filename,
				})
			}
		}
	}
	sort.Slice(fontList, func(i, j int) bool {
		return fontList[i].Name < fontList[j].Name
	})
	resp.Data = map[string]any{
		"fonts": fontList,
	}
	resp.Success = true
	return
}

func (p *preferencesService) GetBuildInDecoder() (resp types.JSResp) {
	buildinDecoder := make([]string, 0, len(convutil.BuildInDecoders))
	for name, convert := range convutil.BuildInDecoders {
		if convert.Enable() {
			buildinDecoder = append(buildinDecoder, name)
		}
	}
	resp.Data = map[string]any{
		"decoder": buildinDecoder,
	}
	resp.Success = true
	return
}

func (p *preferencesService) GetLanguage() string {
	pref := p.pref.GetPreferences()
	return pref.General.Language
}

func (p *preferencesService) SetAppVersion(ver string) {
	if !strings.HasPrefix(ver, "v") {
		p.clientVersion = "v" + ver
	} else {
		p.clientVersion = ver
	}
}

func (p *preferencesService) GetAppVersion() (resp types.JSResp) {
	resp.Success = true
	resp.Data = map[string]any{
		"version": p.clientVersion,
	}
	return
}

func (p *preferencesService) SaveWindowSize(width, height int, maximised bool) {
	if maximised {
		// do not update window size if maximised state
		p.UpdatePreferences(map[string]any{
			"behavior.windowMaximised": true,
		})
	} else if width >= consts.MIN_WINDOW_WIDTH && height >= consts.MIN_WINDOW_HEIGHT {
		p.UpdatePreferences(map[string]any{
			"behavior.windowWidth":     width,
			"behavior.windowHeight":    height,
			"behavior.windowMaximised": false,
		})
	}
}

func (p *preferencesService) GetWindowSize() (width, height int, maximised bool) {
	data := p.pref.GetPreferences()
	width, height, maximised = data.Behavior.WindowWidth, data.Behavior.WindowHeight, data.Behavior.WindowMaximised
	if width <= 0 {
		width = consts.DEFAULT_WINDOW_WIDTH
	}
	if height <= 0 {
		height = consts.DEFAULT_WINDOW_HEIGHT
	}
	return
}

func (p *preferencesService) GetWindowPosition(ctx context.Context) (x, y int) {
	data := p.pref.GetPreferences()
	x, y = data.Behavior.WindowPosX, data.Behavior.WindowPosY
	width, height := data.Behavior.WindowWidth, data.Behavior.WindowHeight
	var screenWidth, screenHeight int
	if screens, err := ScreenGetAll(ctx); err == nil {
		for _, screen := range screens {
			if screen.IsCurrent {
				screenWidth, screenHeight = screen.Size.Width, screen.Size.Height
				break
			}
		}
	}
	if screenWidth <= 0 || screenHeight <= 0 {
		screenWidth, screenHeight = consts.DEFAULT_WINDOW_WIDTH, consts.DEFAULT_WINDOW_HEIGHT
	}
	if x <= 0 || x+width > screenWidth || y <= 0 || y+height > screenHeight {
		// out of screen, reset to center
		x, y = (screenWidth-width)/2, (screenHeight-height)/2
	}
	return
}

func (p *preferencesService) SaveWindowPosition(x, y int) {
	if x > 0 || y > 0 {
		p.UpdatePreferences(map[string]any{
			"behavior.windowPosX": x,
			"behavior.windowPosY": y,
		})
	}
}

func (p *preferencesService) GetScanSize() int {
	data := p.pref.GetPreferences()
	size := data.General.ScanSize
	if size <= 0 {
		size = consts.DEFAULT_SCAN_SIZE
	}
	return size
}

func toCmdConvert(d types.PreferencesDecoder) convutil.CmdConvert {
	return convutil.CmdConvert{
		Name:          d.Name,
		Disabled:      !d.Enable,
		Auto:          d.Auto,
		Protocol:      d.Protocol,
		TimeoutSec:    d.TimeoutSec,
		MaxOutputMiB:  d.MaxOutputMiB,
		DecodePath:    d.DecodePath,
		DecodeWorkDir: d.DecodeWorkDir,
		DecodeArgs:    d.DecodeArgs,
		EncodePath:    d.EncodePath,
		EncodeWorkDir: d.EncodeWorkDir,
		EncodeArgs:    d.EncodeArgs,
	}
}

// ResolveUnifiedDecoders merges decoder_rules, built-in decoders, and external decoders into a unified priority list.
func ResolveUnifiedDecoders(data types.Preferences) []convutil.CmdConvert {
	builtinByKey := make(map[string]string, len(convutil.DefaultBuiltInDecoderOrder))
	for _, name := range convutil.DefaultBuiltInDecoderOrder {
		builtinByKey[strings.ToLower(name)] = name
	}

	customByKey := make(map[string]types.PreferencesDecoder, len(data.Decoder))
	for _, d := range data.Decoder {
		key := strings.ToLower(strings.TrimSpace(d.Name))
		if key != "" {
			customByKey[key] = d
		}
	}

	seen := make(map[string]bool, len(convutil.DefaultBuiltInDecoderOrder)+len(data.Decoder))
	result := make([]convutil.CmdConvert, 0, len(convutil.DefaultBuiltInDecoderOrder)+len(data.Decoder))

	// 1. Follow saved unified rule order first
	for _, rule := range data.DecoderRules {
		key := strings.ToLower(strings.TrimSpace(rule.Name))
		if key == "" || seen[key] {
			continue
		}
		if d, ok := customByKey[key]; ok {
			cmd := toCmdConvert(d)
			cmd.Disabled = !rule.Enable
			cmd.Auto = rule.Auto
			result = append(result, cmd)
			seen[key] = true
			continue
		}
		if builtinName, ok := builtinByKey[key]; ok {
			result = append(result, convutil.CmdConvert{
				Name:     builtinName,
				BuiltIn:  true,
				Disabled: !rule.Enable,
				Auto:     rule.Auto,
			})
			seen[key] = true
		}
	}

	// 2. Append built-in decoders missing from decoder_rules in default order
	for _, name := range convutil.DefaultBuiltInDecoderOrder {
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		result = append(result, convutil.CmdConvert{
			Name:     name,
			BuiltIn:  true,
			Disabled: false,
			Auto:     convutil.DefaultBuiltInAutoDetect(name),
		})
		seen[key] = true
	}

	// 3. Append external decoders missing from decoder_rules (e.g. upgraded from legacy preferences.yaml)
	for _, d := range data.Decoder {
		key := strings.ToLower(strings.TrimSpace(d.Name))
		if key == "" || seen[key] {
			continue
		}
		result = append(result, toCmdConvert(d))
		seen[key] = true
	}

	return result
}

func (p *preferencesService) GetDecoder() []convutil.CmdConvert {
	return ResolveUnifiedDecoders(p.pref.GetPreferences())
}

type testDecoderStepResult struct {
	OK           bool   `json:"ok"`
	ExitCode     int    `json:"exitCode"`
	OutputBase64 string `json:"outputBase64"`
	OutputText   string `json:"outputText,omitempty"`
	MimeType     string `json:"mimeType,omitempty"`
	ImageDataURI string `json:"imageDataUri,omitempty"`
	DecodedSize  int    `json:"decodedSize,omitempty"`
	Stderr       string `json:"stderr"`
	ErrKind      string `json:"errKind,omitempty"`
	ErrMsg       string `json:"errMsg,omitempty"`
	DurationMs   int64  `json:"durationMs"`
}

func toTestStepResult(res convutil.ExecResult, includeText bool) testDecoderStepResult {
	step := testDecoderStepResult{
		OK:           res.Status == convutil.ExecStatusOK,
		ExitCode:     res.ExitCode,
		OutputBase64: res.OutputBase64,
		MimeType:     res.MimeType,
		Stderr:       res.Stderr,
		ErrKind:      res.ErrKind,
		ErrMsg:       res.ErrMsg,
		DurationMs:   res.DurationMs,
	}
	if includeText && step.OK {
		step.DecodedSize = len(res.Output)
		if normMime, isImg := convutil.NormalizeSupportedImageMime(res.MimeType); isImg {
			step.MimeType = normMime
			step.ImageDataURI = convutil.EncodeImageDataURI(normMime, []byte(res.Output))
		} else {
			step.OutputText = res.Output
		}
	}
	return step
}

// TestDecoder tests an unsaved or saved custom decoder configuration in "decode" or "roundtrip" mode.
func (p *preferencesService) TestDecoder(param types.TestDecoderParam) (resp types.JSResp) {
	if strings.TrimSpace(param.Decoder.DecodePath) == "" {
		resp.Msg = "decoder executable path is required"
		return
	}

	inputBytes, err := convutil.DecodeStrictStdBase64([]byte(param.InputBase64), 0)
	if err != nil {
		resp.Msg = "test input is not valid standard Base64"
		return
	}

	mode := strings.ToLower(strings.TrimSpace(param.Mode))
	if mode != "roundtrip" {
		mode = "decode"
	}

	cmdConv := toCmdConvert(param.Decoder)
	decodeRes := cmdConv.DecodeWithContext(context.Background(), string(inputBytes), false)
	decodeStep := toTestStepResult(decodeRes, true)

	data := map[string]any{
		"mode":   mode,
		"decode": decodeStep,
	}

	if decodeStep.OK {
		convutil.ClearDecoderCooldown(cmdConv.CooldownKey())
	}

	if mode == "roundtrip" && decodeStep.OK {
		encodeRes := cmdConv.EncodeWithContext(context.Background(), decodeRes.Output)
		encodeStep := toTestStepResult(encodeRes, false)
		data["encode"] = encodeStep
		if encodeStep.OK {
			data["matched"] = bytes.Equal([]byte(encodeRes.Output), inputBytes)
			data["expectedBase64"] = base64.StdEncoding.EncodeToString(inputBytes)
		} else {
			data["matched"] = false
		}
	}

	resp.Success = true
	resp.Data = data
	return
}

type sponsorItem struct {
	Name   string   `json:"name"`
	Link   string   `json:"link"`
	Region []string `json:"region"`
}

type upgradeInfo struct {
	Version      string            `json:"version"`
	Changelog    map[string]string `json:"changelog"`
	Description  map[string]string `json:"description"`
	DownloadURl  map[string]string `json:"download_url"`
	DownloadPage map[string]string `json:"download_page"`
	Sponsor      []sponsorItem     `json:"sponsor,omitempty"`
}

func (p *preferencesService) CheckForUpdate() (resp types.JSResp) {
	// request latest version
	//res, err := http.Get("https://api.github.com/repos/tiny-craft/tiny-rdm/releases/latest")
	res, err := http.Get("https://tinyrdm.com/client_version.json")
	if err != nil || res.StatusCode != http.StatusOK {
		resp.Msg = "network error"
		return
	}

	var respObj upgradeInfo
	err = json.NewDecoder(res.Body).Decode(&respObj)
	if err != nil {
		resp.Msg = "invalid content"
		return
	}

	// compare with current version
	resp.Success = true
	resp.Data = map[string]any{
		"version":       p.clientVersion,
		"latest":        respObj.Version,
		"description":   respObj.Description,
		"download_page": respObj.DownloadPage,
		"sponsor":       respObj.Sponsor,
	}
	return
}

// UpdateEnv Update System Environment
func (p *preferencesService) UpdateEnv() {
	if p.GetLanguage() == "zh" {
		os.Setenv("LANG", "zh_CN.UTF-8")
	} else {
		os.Unsetenv("LANG")
	}
}
