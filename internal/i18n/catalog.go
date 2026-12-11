// Package i18n 提供后端中英双语（zh-CN / en-US）词典、跨平台系统语言探测与出站文案本地化。
package i18n

import (
	"embed"
	"encoding/json/v2"
	"strings"
	"sync"

	"librikit/internal/apperr"
)

//go:embed locales/*.json
var localeFS embed.FS

// Locale 表示已解析的受支持界面语言。
type Locale string

const (
	LocaleZhCN Locale = "zh-CN"
	LocaleEnUS Locale = "en-US"
)

// SupportedLocales 返回全部受支持的已解析语言列表。
func SupportedLocales() []Locale {
	return []Locale{LocaleZhCN, LocaleEnUS}
}

// ErrorText 定义错误码对应的本地化标题与提示。
type ErrorText struct {
	Title string `json:"title"`
	Hint  string `json:"hint"`
}

// TrayLabels 定义系统托盘菜单、动态更新项与独立更新窗口标题文案。
type TrayLabels struct {
	OpenWindow             string `json:"openWindow"`
	CheckUpdate            string `json:"checkUpdate"`
	CheckingUpdate         string `json:"checkingUpdate"`
	UpdateAvailable        string `json:"updateAvailable"`
	UpdateAvailableGeneric string `json:"updateAvailableGeneric"`
	DownloadingUpdate      string `json:"downloadingUpdate"`
	InstallUpdate          string `json:"installUpdate"`
	InstallUpdateGeneric   string `json:"installUpdateGeneric"`
	InstallingUpdate       string `json:"installingUpdate"`
	UpToDate               string `json:"upToDate"`
	NoPublishedRelease     string `json:"noPublishedRelease"`
	CheckUpdateFailed      string `json:"checkUpdateFailed"`
	UpdaterWindowTitle     string `json:"updaterWindowTitle"`
	Quit                   string `json:"quit"`
	Tooltip                string `json:"tooltip"`
}

// DialogLabels 定义原生文件/目录对话框与退出确认对话框文案。
type DialogLabels struct {
	PickFilesTitle     string `json:"pickFilesTitle"`
	TextFilesFilter    string `json:"textFilesFilter"`
	PickDirectoryTitle string `json:"pickDirectoryTitle"`
	QuitConfirmTitle   string `json:"quitConfirmTitle"`
	QuitConfirmMessage string `json:"quitConfirmMessage"`
	Cancel             string `json:"cancel"`
}

// Catalog 表示单语言的完整后端词典。
type Catalog struct {
	Errors  map[apperr.Code]ErrorText `json:"errors"`
	Reasons map[apperr.Reason]string  `json:"reasons"`
	Tray    TrayLabels                `json:"tray"`
	Dialogs DialogLabels              `json:"dialogs"`
}

var (
	catalogOnce sync.Once
	catalogs    map[Locale]Catalog
)

func loadCatalogs() map[Locale]Catalog {
	catalogOnce.Do(func() {
		catalogs = make(map[Locale]Catalog, 2)
		for _, loc := range SupportedLocales() {
			raw, err := localeFS.ReadFile("locales/" + string(loc) + ".json")
			if err != nil {
				panic("missing embedded locale file: " + err.Error())
			}
			var cat Catalog
			if err := json.Unmarshal(raw, &cat); err != nil {
				panic("invalid embedded locale file " + string(loc) + ": " + err.Error())
			}
			catalogs[loc] = cat
		}
	})
	return catalogs
}

// CatalogForLocale 返回指定 Locale 的解析后词典。
func CatalogForLocale(locale Locale) Catalog {
	all := loadCatalogs()
	if cat, ok := all[locale]; ok {
		return cat
	}
	return all[LocaleZhCN]
}

// For 按用户语言偏好（"zh-CN"、"en-US" 或 "system"）解析并返回对应词典。
func For(language string) Catalog {
	return CatalogForLocale(ResolveLocale(language))
}

// Interpolate 使用 params 替换模板中的 {key} 占位符。
func Interpolate(template string, params map[string]string) string {
	if template == "" || len(params) == 0 {
		return template
	}
	pairs := make([]string, 0, len(params)*2)
	for k, v := range params {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

// LocalizeError 返回填充本地化 Title 与 Message 的结构化错误副本。
func LocalizeError(userErr *apperr.Error, language string) *apperr.Error {
	if userErr == nil {
		return nil
	}
	cloned := userErr.Clone()
	cat := For(language)
	entry, ok := cat.Errors[cloned.Code]
	if !ok {
		entry, ok = cat.Errors[apperr.CodeInternal]
		if !ok {
			entry = ErrorText{Title: "Operation incomplete", Hint: "An unexpected error occurred."}
		}
	}
	if cloned.Reason != "" {
		if reasonText, hasReason := cat.Reasons[cloned.Reason]; hasReason && reasonText != "" {
			entry.Hint = reasonText
		}
	}
	cloned.Title = Interpolate(entry.Title, cloned.Params)
	cloned.Message = Interpolate(entry.Hint, cloned.Params)
	return cloned
}

// FormatError 将结构化错误格式化为适合原生对话框展示的两行文本。
func FormatError(userErr *apperr.Error, language string) string {
	if userErr == nil {
		userErr = apperr.New(apperr.CodeInternal, "")
	}
	loc := LocalizeError(userErr, language)
	if loc.Message == "" {
		return loc.Title
	}
	return loc.Title + "\n" + loc.Message
}

// ReasonText 返回细粒度原因码在当前界面语言下的本地化说明。
func ReasonText(reason apperr.Reason, language string) string {
	if reason == "" {
		return ""
	}
	return For(language).Reasons[reason]
}

// FormatInlineError 将结构化错误格式化为适合任务记录与导入明细展示的单行本地化文案。
func FormatInlineError(userErr *apperr.Error, language string) string {
	if userErr == nil {
		return ""
	}
	loc := LocalizeError(userErr, language)
	if loc.Title == "" {
		return loc.Message
	}
	if loc.Message == "" {
		return loc.Title
	}
	if ResolveLocale(language) == LocaleZhCN {
		return loc.Title + "：" + loc.Message
	}
	return loc.Title + ": " + loc.Message
}
