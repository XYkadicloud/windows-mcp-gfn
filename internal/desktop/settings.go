package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// 运行时设置：由 Settings-Tool / 图形面板读写，JSON 持久化在服务目录下。
// 所有数值都在 load / set 时做范围收敛，避免面板或 AI 传错参数把服务弄坏。
type ScreenshotSettings struct {
	Format          string  `json:"format"`
	Quality         int     `json:"quality"`
	Scale           float64 `json:"scale"`
	Compression     string  `json:"compression"`
	MinRegionPixels int     `json:"min_region_pixels"`
	MarkCursor      bool    `json:"mark_cursor"`
}

type InputSettings struct {
	CharDelayMs      int `json:"char_delay_ms"`
	DragDelayMs      int `json:"drag_delay_ms"`
	ShortcutHoldMs   int `json:"shortcut_hold_ms"`
	ScrollPreDelayMs int `json:"scroll_pre_delay_ms"`
}

type PointerSettings struct {
	Mode       string `json:"mode"`
	JitterPx   int    `json:"jitter_px"`
	Steps      int    `json:"steps"`
	DurationMs int    `json:"duration_ms"`
	Easing     string `json:"easing"`
}

type SafetySettings struct {
	HideCursorOnStream  bool `json:"hide_cursor_on_stream"`
	ReleaseOnModeSwitch bool `json:"release_on_mode_switch"`
}

type Settings struct {
	Screenshot ScreenshotSettings `json:"screenshot"`
	Input      InputSettings      `json:"input"`
	Pointer    PointerSettings    `json:"pointer"`
	Safety     SafetySettings     `json:"safety"`
}

func DefaultSettings() Settings {
	return Settings{
		Screenshot: ScreenshotSettings{
			Format: "png", Quality: 80, Scale: 1.0, Compression: "fast",
			MinRegionPixels: 4000, MarkCursor: false,
		},
		Input: InputSettings{
			CharDelayMs: 10, DragDelayMs: 100, ShortcutHoldMs: 50, ScrollPreDelayMs: 50,
		},
		Pointer: PointerSettings{
			Mode: PointerModeTeleport, JitterPx: 0, Steps: 30, DurationMs: 400, Easing: "human",
		},
		Safety: SafetySettings{
			HideCursorOnStream: false, ReleaseOnModeSwitch: true,
		},
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func oneOf(v string, allowed ...string) string {
	for _, a := range allowed {
		if v == a {
			return v
		}
	}
	return ""
}

func (s *Settings) normalize() error {
	sc := &s.Screenshot
	sc.Format = oneOf(sc.Format, "png", "jpeg")
	if sc.Format == "" {
		return fmt.Errorf("screenshot.format must be png or jpeg")
	}
	sc.Quality = clampInt(sc.Quality, 1, 100)
	sc.Scale = clampFloat(sc.Scale, 0.1, 1.0)
	sc.Compression = oneOf(sc.Compression, "fast", "default", "best")
	if sc.Compression == "" {
		return fmt.Errorf("screenshot.compression must be fast, default or best")
	}
	sc.MinRegionPixels = clampInt(sc.MinRegionPixels, 0, 1000000)

	in := &s.Input
	in.CharDelayMs = clampInt(in.CharDelayMs, 0, 200)
	in.DragDelayMs = clampInt(in.DragDelayMs, 0, 1000)
	in.ShortcutHoldMs = clampInt(in.ShortcutHoldMs, 0, 500)
	in.ScrollPreDelayMs = clampInt(in.ScrollPreDelayMs, 0, 500)

	p := &s.Pointer
	p.Mode = oneOf(p.Mode, PointerModeTeleport, PointerModeTrackpad, PointerModeTouch)
	if p.Mode == "" {
		return fmt.Errorf("pointer.mode must be teleport, trackpad or touch")
	}
	p.JitterPx = clampInt(p.JitterPx, 0, 20)
	p.Steps = clampInt(p.Steps, 2, 600)
	p.DurationMs = clampInt(p.DurationMs, 0, 60000)
	p.Easing = oneOf(p.Easing, "human", "smoothstep", "linear")
	if p.Easing == "" {
		return fmt.Errorf("pointer.easing must be human, smoothstep or linear")
	}
	return nil
}

func settingsFilePath() string {
	if p := os.Getenv("MCP_SETTINGS_FILE"); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return "windows-mcp-settings.json"
	}
	return filepath.Join(filepath.Dir(exe), "windows-mcp-settings.json")
}

// initSettings 只读取，不创建文件。设置面板第一次保存时才落盘。
func (s *Service) initSettings() {
	s.settingsPath = settingsFilePath()
	cfg := DefaultSettings()
	if b, err := os.ReadFile(s.settingsPath); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			// 坏文件时静默回退默认值，不让整个服务起不来。
			cfg = DefaultSettings()
		}
	}
	_ = cfg.normalize()
	s.settings = &cfg
}

func copySettings(in *Settings) Settings { return *in }

func deepMerge(dst map[string]interface{}, patch map[string]interface{}) {
	for k, v := range patch {
		if sub, ok := v.(map[string]interface{}); ok {
			if cur, ok := dst[k].(map[string]interface{}); ok {
				deepMerge(cur, sub)
				continue
			}
		}
		dst[k] = v
	}
}

func (s *Service) GetSettings() Settings {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	return copySettings(s.settings)
}

func (s *Service) SettingsFilePath() string { return s.settingsPath }

func (s *Service) ResetSettings() (Settings, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	cfg := DefaultSettings()
	if err := s.saveSettingsLocked(&cfg); err != nil {
		return Settings{}, err
	}
	s.settings = &cfg
	return copySettings(&cfg), nil
}

func (s *Service) ApplySettingsPatch(patch map[string]interface{}) (Settings, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	raw, err := json.Marshal(s.settings)
	if err != nil {
		return Settings{}, err
	}
	merged := map[string]interface{}{}
	if err := json.Unmarshal(raw, &merged); err != nil {
		return Settings{}, err
	}
	deepMerge(merged, patch)
	raw, err = json.Marshal(merged)
	if err != nil {
		return Settings{}, err
	}
	next := DefaultSettings()
	if err := json.Unmarshal(raw, &next); err != nil {
		return Settings{}, fmt.Errorf("settings patch has an invalid shape: %v", err)
	}
	if err := next.normalize(); err != nil {
		return Settings{}, err
	}
	if err := s.saveSettingsLocked(&next); err != nil {
		return Settings{}, err
	}
	s.settings = &next
	return copySettings(&next), nil
}

func (s *Service) saveSettingsLocked(cfg *Settings) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.settingsPath + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0600); err != nil {
		return fmt.Errorf("cannot write settings file %s: %v", tmp, err)
	}
	if err := os.Rename(tmp, s.settingsPath); err != nil {
		return fmt.Errorf("cannot commit settings file %s: %v", s.settingsPath, err)
	}
	return nil
}
