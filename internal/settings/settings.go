// Package settings 管理 LibriKit 桌面端通用设置、外观设置与更新偏好的校验和持久化。
package settings

import (
	"path/filepath"
	"strings"

	"librikit/internal/apperr"
)

const (
	LanguageSystem = "system"
	LanguageZhCN   = "zh-CN"
	LanguageEnUS   = "en-US"

	CloseActionTray = "tray"
	CloseActionQuit = "quit"

	OutputModeBeside = "beside"
	OutputModeCustom = "custom"

	ConflictRename    = "rename"
	ConflictOverwrite = "overwrite"

	DefaultRecipeBuiltin = "builtin:default"

	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"

	AccentDefault = "kit"
	AccentPine    = "pine"
	AccentInk     = "ink"

	MinTaskConcurrency     = 1
	MaxTaskConcurrency     = 4
	DefaultTaskConcurrency = 2

	maxSkippedVersionLen = 32
)

// DefaultOutput 定义默认输出位置偏好。
type DefaultOutput struct {
	Mode string `json:"mode"` // beside | custom
	Path string `json:"path,omitempty"`
}

// Settings 是持久化在 ~/.librikit/config/settings.json 中的应用设置。
type Settings struct {
	Revision             uint64          `json:"revision,omitempty,omitzero"` // 进程内单调修订号，仅用于跨窗口去重防乱序，不落盘
	Language             string          `json:"language"`
	CloseAction          string          `json:"closeAction"`
	DefaultOutput        DefaultOutput   `json:"defaultOutput"`
	Conflict             string          `json:"conflict"`
	DefaultRecipe        string          `json:"defaultRecipe"`
	TaskConcurrency      int             `json:"taskConcurrency"`
	Theme                string          `json:"theme"`
	Accent               string          `json:"accent"`
	Reading              ReadingSettings `json:"reading"`
	AutoCheckUpdate      bool            `json:"autoCheckUpdate"`
	SkippedUpdateVersion string          `json:"skippedUpdateVersion,omitempty"`
	DebugLogging         bool            `json:"debugLogging"`
}

// Patch 表示局部设置更新载荷；未设置的指针字段保持原值不变。
type Patch struct {
	Language             *string               `json:"language,omitempty"`
	CloseAction          *string               `json:"closeAction,omitempty"`
	DefaultOutput        *DefaultOutput        `json:"defaultOutput,omitempty"`
	Conflict             *string               `json:"conflict,omitempty"`
	DefaultRecipe        *string               `json:"defaultRecipe,omitempty"`
	TaskConcurrency      *int                  `json:"taskConcurrency,omitempty"`
	Theme                *string               `json:"theme,omitempty"`
	Accent               *string               `json:"accent,omitempty"`
	Reading              *ReadingSettingsPatch `json:"reading,omitempty"`
	AutoCheckUpdate      *bool                 `json:"autoCheckUpdate,omitempty"`
	SkippedUpdateVersion *string               `json:"skippedUpdateVersion,omitempty"`
	DebugLogging         *bool                 `json:"debugLogging,omitempty"`
}

// Default 返回开箱即用的默认设置。
func Default() Settings {
	return Settings{
		Language:    LanguageSystem,
		CloseAction: CloseActionTray,
		DefaultOutput: DefaultOutput{
			Mode: OutputModeBeside,
		},
		Conflict:        ConflictRename,
		DefaultRecipe:   DefaultRecipeBuiltin,
		TaskConcurrency: DefaultTaskConcurrency,
		Theme:           ThemeSystem,
		Accent:          AccentDefault,
		Reading:         DefaultReadingSettings(),
		AutoCheckUpdate: true,
		DebugLogging:    false,
	}
}

// ApplyPatch 将局部补丁合并至当前设置的副本，返回校验通过的新设置。
func (s Settings) ApplyPatch(patch Patch) (Settings, error) {
	next := s
	if patch.Language != nil {
		next.Language = strings.TrimSpace(*patch.Language)
	}
	if patch.CloseAction != nil {
		next.CloseAction = strings.TrimSpace(*patch.CloseAction)
	}
	if patch.DefaultOutput != nil {
		next.DefaultOutput = DefaultOutput{
			Mode: strings.TrimSpace(patch.DefaultOutput.Mode),
			Path: strings.TrimSpace(patch.DefaultOutput.Path),
		}
	}
	if patch.Conflict != nil {
		next.Conflict = strings.TrimSpace(*patch.Conflict)
	}
	if patch.DefaultRecipe != nil {
		next.DefaultRecipe = strings.TrimSpace(*patch.DefaultRecipe)
	}
	if patch.TaskConcurrency != nil {
		next.TaskConcurrency = *patch.TaskConcurrency
	}
	if patch.Theme != nil {
		next.Theme = strings.TrimSpace(*patch.Theme)
	}
	if patch.Accent != nil {
		next.Accent = strings.TrimSpace(*patch.Accent)
	}
	if patch.Reading != nil {
		next.Reading = next.Reading.ApplyPatch(*patch.Reading)
	}
	if patch.AutoCheckUpdate != nil {
		next.AutoCheckUpdate = *patch.AutoCheckUpdate
	}
	if patch.SkippedUpdateVersion != nil {
		next.SkippedUpdateVersion = normalizeSkippedUpdateVersion(*patch.SkippedUpdateVersion)
	}
	if patch.DebugLogging != nil {
		next.DebugLogging = *patch.DebugLogging
	}
	next.Revision = 0
	if err := next.Validate(); err != nil {
		return Settings{}, err
	}
	return next, nil
}

// Normalize 为缺失或零值字段补齐默认值（兼容早期版本配置文件）。
func (s Settings) Normalize() Settings {
	def := Default()
	s.Revision = 0
	if strings.TrimSpace(s.Language) == "" {
		s.Language = def.Language
	}
	if strings.TrimSpace(s.CloseAction) == "" {
		s.CloseAction = def.CloseAction
	}
	if strings.TrimSpace(s.DefaultOutput.Mode) == "" {
		s.DefaultOutput.Mode = def.DefaultOutput.Mode
	}
	if strings.TrimSpace(s.Conflict) == "" {
		s.Conflict = def.Conflict
	}
	if strings.TrimSpace(s.DefaultRecipe) == "" {
		s.DefaultRecipe = def.DefaultRecipe
	}
	if s.TaskConcurrency == 0 {
		s.TaskConcurrency = def.TaskConcurrency
	}
	if strings.TrimSpace(s.Theme) == "" {
		s.Theme = def.Theme
	}
	if strings.TrimSpace(s.Accent) == "" {
		s.Accent = def.Accent
	}
	s.Reading = s.Reading.Normalize()
	s.SkippedUpdateVersion = normalizeSkippedUpdateVersion(s.SkippedUpdateVersion)
	return s
}

func normalizeSkippedUpdateVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) > 1 && (trimmed[0] == 'v' || trimmed[0] == 'V') {
		trimmed = trimmed[1:]
	}
	if trimmed == "" || len(trimmed) > maxSkippedVersionLen {
		return ""
	}
	if trimmed[0] < '0' || trimmed[0] > '9' {
		return ""
	}
	for i := range len(trimmed) {
		ch := trimmed[i]
		isDigit := ch >= '0' && ch <= '9'
		isLetter := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
		isAllowedPunct := ch == '.' || ch == '-' || ch == '+'
		if !isDigit && !isLetter && !isAllowedPunct {
			return ""
		}
	}
	return trimmed
}

// Validate 严格校验全部设置项取值范围与语义约束。
func (s Settings) Validate() error {
	switch s.Language {
	case LanguageSystem, LanguageZhCN, LanguageEnUS:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidLanguage, "unsupported language")
	}
	switch s.CloseAction {
	case CloseActionTray, CloseActionQuit:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidCloseAction, "unsupported close action")
	}
	switch s.DefaultOutput.Mode {
	case OutputModeBeside:
	case OutputModeCustom:
		if s.DefaultOutput.Path == "" || !filepath.IsAbs(filepath.Clean(s.DefaultOutput.Path)) {
			return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidOutputPath, "custom output path must be absolute")
		}
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidOutputMode, "unsupported default output mode")
	}
	switch s.Conflict {
	case ConflictRename, ConflictOverwrite:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidConflictPolicy, "unsupported conflict policy")
	}
	if strings.TrimSpace(s.DefaultRecipe) == "" {
		return apperr.New(apperr.CodeInvalidConfig, "default recipe id must not be empty")
	}
	if s.TaskConcurrency < MinTaskConcurrency || s.TaskConcurrency > MaxTaskConcurrency {
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidTaskConcurrency, "task concurrency out of range")
	}
	switch s.Theme {
	case ThemeSystem, ThemeLight, ThemeDark:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidTheme, "unsupported theme mode")
	}
	switch s.Accent {
	case AccentDefault, AccentPine, AccentInk:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidAccent, "unsupported accent preset")
	}
	if err := s.Reading.Validate(); err != nil {
		return err
	}
	return nil
}
