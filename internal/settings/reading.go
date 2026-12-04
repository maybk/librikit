package settings

import (
	"strings"

	"librikit/internal/apperr"
)

const (
	ReadingThemeSystem  = "system"
	ReadingThemePaper   = "paper"
	ReadingThemeLinen   = "linen"
	ReadingThemeCeladon = "celadon"
	ReadingThemeNight   = "night"
	ReadingThemeEmerald = "emerald"

	ReadingFontSans  = "sans"
	ReadingFontSerif = "serif"

	ReadingLineCompact  = "compact"
	ReadingLineStandard = "standard"
	ReadingLineRelaxed  = "relaxed"

	ReadingWidthNarrow   = "narrow"
	ReadingWidthStandard = "standard"
	ReadingWidthWide     = "wide"
	ReadingWidthFull     = "full"

	MinReadingFontSize     = 14
	MaxReadingFontSize     = 24
	DefaultReadingFontSize = 16
)

// ReadingSettings 定义工作台阅读态与专注阅读模式的全局排版和画布主题偏好。
type ReadingSettings struct {
	Theme              string `json:"theme"`              // system | paper | linen | celadon | night | emerald
	FontFamily         string `json:"fontFamily"`         // sans | serif
	FontSize           int    `json:"fontSize"`           // 14..24
	LineHeight         string `json:"lineHeight"`         // compact | standard | relaxed
	ContentWidth       string `json:"contentWidth"`       // narrow | standard | wide | full
	FirstLineIndent    bool   `json:"firstLineIndent"`    // 中文段落首行缩进 2em
	FocusOutlinePinned bool   `json:"focusOutlinePinned"` // 专注模式左侧目录是否常驻钉住
}

// ReadingSettingsPatch 表示阅读设置的局部补丁，未设置的指针字段保持原值不变。
type ReadingSettingsPatch struct {
	Theme              *string `json:"theme,omitempty"`
	FontFamily         *string `json:"fontFamily,omitempty"`
	FontSize           *int    `json:"fontSize,omitempty"`
	LineHeight         *string `json:"lineHeight,omitempty"`
	ContentWidth       *string `json:"contentWidth,omitempty"`
	FirstLineIndent    *bool   `json:"firstLineIndent,omitempty"`
	FocusOutlinePinned *bool   `json:"focusOutlinePinned,omitempty"`
}

// DefaultReadingSettings 返回开箱即用的阅读排版与专注主题默认值。
func DefaultReadingSettings() ReadingSettings {
	return ReadingSettings{
		Theme:              ReadingThemeSystem,
		FontFamily:         ReadingFontSans,
		FontSize:           DefaultReadingFontSize,
		LineHeight:         ReadingLineStandard,
		ContentWidth:       ReadingWidthStandard,
		FirstLineIndent:    false,
		FocusOutlinePinned: false,
	}
}

// ApplyPatch 将局部阅读设置补丁合并至当前副本。
func (r ReadingSettings) ApplyPatch(patch ReadingSettingsPatch) ReadingSettings {
	next := r
	if patch.Theme != nil {
		next.Theme = strings.TrimSpace(*patch.Theme)
	}
	if patch.FontFamily != nil {
		next.FontFamily = strings.TrimSpace(*patch.FontFamily)
	}
	if patch.FontSize != nil {
		next.FontSize = *patch.FontSize
	}
	if patch.LineHeight != nil {
		next.LineHeight = strings.TrimSpace(*patch.LineHeight)
	}
	if patch.ContentWidth != nil {
		next.ContentWidth = strings.TrimSpace(*patch.ContentWidth)
	}
	if patch.FirstLineIndent != nil {
		next.FirstLineIndent = *patch.FirstLineIndent
	}
	if patch.FocusOutlinePinned != nil {
		next.FocusOutlinePinned = *patch.FocusOutlinePinned
	}
	return next
}

// Normalize 为缺失或零值的阅读设置字段补齐默认值（兼容早期版本配置文件）。
func (r ReadingSettings) Normalize() ReadingSettings {
	def := DefaultReadingSettings()
	if strings.TrimSpace(r.Theme) == "" {
		r.Theme = def.Theme
	}
	if strings.TrimSpace(r.FontFamily) == "" {
		r.FontFamily = def.FontFamily
	}
	if r.FontSize == 0 {
		r.FontSize = def.FontSize
	}
	if strings.TrimSpace(r.LineHeight) == "" {
		r.LineHeight = def.LineHeight
	}
	if strings.TrimSpace(r.ContentWidth) == "" {
		r.ContentWidth = def.ContentWidth
	}
	return r
}

// Validate 严格校验阅读设置全部字段的取值范围与枚举约束。
func (r ReadingSettings) Validate() error {
	switch r.Theme {
	case ReadingThemeSystem,
		ReadingThemePaper,
		ReadingThemeLinen,
		ReadingThemeCeladon,
		ReadingThemeNight,
		ReadingThemeEmerald:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidReading, "unsupported reading theme")
	}
	switch r.FontFamily {
	case ReadingFontSans, ReadingFontSerif:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidReading, "unsupported reading font family")
	}
	if r.FontSize < MinReadingFontSize || r.FontSize > MaxReadingFontSize {
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidReading, "reading font size out of range")
	}
	switch r.LineHeight {
	case ReadingLineCompact, ReadingLineStandard, ReadingLineRelaxed:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidReading, "unsupported reading line height")
	}
	switch r.ContentWidth {
	case ReadingWidthNarrow, ReadingWidthStandard, ReadingWidthWide, ReadingWidthFull:
	default:
		return apperr.NewWithReason(apperr.CodeInvalidConfig, apperr.ReasonInvalidReading, "unsupported reading content width")
	}
	return nil
}
