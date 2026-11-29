// Package naming 负责输出文件名模板解析、自适应序号排序键、跨平台安全文件名清洗与按目录去重。
package naming

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"librikit/libricore"
)

const (
	unsafeFileNameRunes = `<>:"/\|?*`
	maxFileNameBytes    = 200
)

// Variables 描述单个输出段渲染文件名模板时可用的占位变量。
type Variables struct {
	Name          string
	Index         int // 正文从 1 递增；独立前言段为 0
	Total         int // 正文总段数（用于 {index} 自适应补零）
	IndexMinWidth int // {index} 自适应最小宽度（默认 3；按卷/部可设 2）
	Title         string
	Last          string
	TitleRange    string // 短标题范围（如 "第一章~第五十章"；为空时回退 Title）
	Range         string // 数字序号范围（如 "1-50"）
	Part          string
	Volume        string
	VolumeIndex   int    // 所属卷序号（从 1 开始；无卷为 0）
	VolumeTotal   int    // 全书总卷数（用于 {volume_index} 自适应补零）
	VolumeChapter int    // 卷内顺序号（正文从 1 开始；卷导语为 0）
	VolumeCount   int    // 所属卷内正文总段数（用于 {volume_chapter} 自适应补零）
	Date          string // YYYYMMDD，为空时取当前日期
	Ext           string // 如 ".txt" / ".md"
	MaxBytes      int    // 可选文件名总字节上限（默认 200）
}

// BatchItem 描述批量渲染时的单个输出项（支持按卷子目录分组去重）。
type BatchItem struct {
	Template string
	Subdir   string // 可选单层安全目录名（如 "01_第一卷 启程"），为空表示扁平
	Vars     Variables
}

// ResolvedPath 描述批量渲染后的单条安全相对输出路径。
type ResolvedPath struct {
	Subdir   string
	FileName string
	RelPath  string // POSIX 风格相对路径（"subdir/file" 或 "file"）
}

// ValidateTemplate 校验命名模板语法与示例渲染结果是否合法（供预设保存自检）。
func ValidateTemplate(tmpl string) (string, error) {
	trimmed := strings.TrimSpace(tmpl)
	if trimmed == "" {
		return "", libricore.NewError(libricore.CodeOutputUnsafeName, "naming template is empty")
	}
	if err := checkTemplatePlaceholders(trimmed); err != nil {
		return "", err
	}
	sample, err := Render(trimmed, Variables{
		Name:          "示例书名",
		Index:         1,
		Total:         120,
		Title:         "第一章 启程",
		Last:          "第五十章 归途",
		TitleRange:    "第一章~第五十章",
		Range:         "1-50",
		Part:          "第一部",
		Volume:        "第一卷 初章",
		VolumeIndex:   1,
		VolumeTotal:   4,
		VolumeChapter: 1,
		VolumeCount:   30,
		Date:          "20261127",
		Ext:           ".txt",
	})
	if err != nil {
		return "", err
	}
	return sample, nil
}

// Render 将命名模板渲染为跨平台安全的单个文件名（自动追加扩展名，若模板已含 {ext} 则不重复追加）。
func Render(tmpl string, vars Variables) (string, error) {
	ext, err := normalizeExt(vars.Ext)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(tmpl) == "" {
		tmpl = "{name}"
	}
	dateStr := vars.Date
	if dateStr == "" {
		dateStr = time.Now().Format("20060102")
	}

	tokens, hasExtPlaceholder, err := parseAndResolveTokens(tmpl, vars, dateStr, ext)
	if err != nil {
		return "", err
	}

	rawStem := assembleTokens(tokens)
	// 若模板末尾显式手写了扩展名，避免双扩展名。
	if !hasExtPlaceholder && strings.HasSuffix(strings.ToLower(rawStem), strings.ToLower(ext)) {
		rawStem = rawStem[:len(rawStem)-len(ext)]
	}
	limit := vars.MaxBytes
	if limit <= 0 || limit > maxFileNameBytes {
		limit = maxFileNameBytes
	}
	maxStemBytes := max(16, limit-len(ext))
	stem := SafeStem(rawStem, maxStemBytes)
	return stem + ext, nil
}

// RenderBatch 为一批扁平输出段渲染文件名，并在同批次内重名时自动追加 " (2)"、" (3)"。
func RenderBatch(tmpl string, items []Variables) ([]string, error) {
	batch := make([]BatchItem, len(items))
	for i, vars := range items {
		batch[i] = BatchItem{Template: tmpl, Vars: vars}
	}
	resolved, err := RenderBatchPaths(batch)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(resolved))
	for i, r := range resolved {
		out[i] = r.FileName
	}
	return out, nil
}

// RenderBatchPaths 批量渲染输出路径，并按目录维度（大小写不敏感）独立去重，确保多卷子目录互不干扰。
func RenderBatchPaths(items []BatchItem) ([]ResolvedPath, error) {
	out := make([]ResolvedPath, len(items))
	usedByDir := make(map[string]map[string]int, 4)

	for i, item := range items {
		subdir := strings.TrimSpace(item.Subdir)
		if subdir != "" {
			subdir = SafeStem(subdir, maxVolumeDirBytes)
		}
		vars := item.Vars
		if subdir != "" && (vars.MaxBytes <= 0 || vars.MaxBytes > subdirLeafMaxBytes) {
			vars.MaxBytes = subdirLeafMaxBytes
		}
		name, err := Render(item.Template, vars)
		if err != nil {
			return nil, err
		}
		dirKey := strings.ToLower(subdir)
		used := usedByDir[dirKey]
		if used == nil {
			used = make(map[string]int)
			usedByDir[dirKey] = used
		}
		limit := vars.MaxBytes
		if limit <= 0 || limit > maxFileNameBytes {
			limit = maxFileNameBytes
		}
		uniqueName := deduplicateFileNameWithLimit(name, used, limit)
		relPath := uniqueName
		if subdir != "" {
			relPath = subdir + "/" + uniqueName
		}
		out[i] = ResolvedPath{
			Subdir:   subdir,
			FileName: uniqueName,
			RelPath:  relPath,
		}
	}
	return out, nil
}

// DeduplicateFileName 按大小写不敏感键（适配 macOS/Windows 文件系统）为重名文件追加 " (2)"、" (3)"。
func DeduplicateFileName(fileName string, used map[string]int) string {
	return deduplicateFileNameWithLimit(fileName, used, maxFileNameBytes)
}

func deduplicateFileNameWithLimit(fileName string, used map[string]int, maxBytes int) string {
	key := strings.ToLower(fileName)
	if _, exists := used[key]; !exists {
		used[key] = 1
		return fileName
	}
	dot := strings.LastIndexByte(fileName, '.')
	stem := fileName
	ext := ""
	if dot > 0 {
		stem = fileName[:dot]
		ext = fileName[dot:]
	}
	for seq := used[key] + 1; ; seq++ {
		suffix := fmt.Sprintf(" (%d)", seq)
		budget := max(8, maxBytes-len(ext)-len(suffix))
		candidate := SafeStem(stem, budget) + suffix + ext
		candKey := strings.ToLower(candidate)
		if _, exists := used[candKey]; !exists {
			used[key] = seq
			used[candKey] = 1
			return candidate
		}
	}
}

// SafeStem 清洗单段文件名（不含扩展名），规避非法字符、控制字符、Windows 保留名及 UTF-8 超长截断。
func SafeStem(value string, maxBytes int) string {
	if maxBytes <= 0 || maxBytes > maxFileNameBytes {
		maxBytes = maxFileNameBytes
	}
	value = strings.TrimSpace(value)
	var sb strings.Builder
	sb.Grow(len(value))
	lastUnderscore := false
	for _, r := range value {
		if r < 32 || unicode.IsControl(r) || strings.ContainsRune(unsafeFileNameRunes, r) {
			if !lastUnderscore {
				sb.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		sb.WriteRune(r)
		lastUnderscore = r == '_'
	}
	cleaned := strings.Trim(sb.String(), " ._")
	cleaned = truncateUTF8(cleaned, maxBytes)
	cleaned = strings.TrimRight(cleaned, " ._")
	if cleaned == "" {
		cleaned = "untitled"
	}
	if isWindowsReservedName(cleaned) {
		cleaned = "_" + cleaned
		cleaned = truncateUTF8(cleaned, maxBytes)
	}
	return cleaned
}

func checkTemplatePlaceholders(tmpl string) error {
	_, _, err := parseAndResolveTokens(tmpl, Variables{
		Index:         1,
		Total:         10,
		VolumeIndex:   1,
		VolumeTotal:   2,
		VolumeChapter: 1,
		VolumeCount:   10,
	}, "20261127", ".txt")
	return err
}

func resolvePlaceholder(expr string, v Variables, dateStr, ext string) (val string, isExt bool, err error) {
	key, widthStr, hasWidth := strings.Cut(expr, ":")
	key = strings.TrimSpace(key)
	switch key {
	case "name":
		return v.Name, false, nil
	case "index":
		minW := v.IndexMinWidth
		if minW <= 0 {
			minW = 3
		}
		out, fErr := formatNumberPlaceholder(v.Index, v.Total, minW, widthStr, hasWidth, expr)
		return out, false, fErr
	case "total":
		return strconv.Itoa(v.Total), false, nil
	case "title":
		return v.Title, false, nil
	case "last":
		return v.Last, false, nil
	case "title_range":
		if strings.TrimSpace(v.TitleRange) != "" {
			return v.TitleRange, false, nil
		}
		return v.Title, false, nil
	case "range":
		return v.Range, false, nil
	case "part":
		return v.Part, false, nil
	case "volume":
		return strings.TrimSpace(v.Volume), false, nil
	case "volume_index":
		if v.VolumeIndex <= 0 {
			return "", false, nil
		}
		out, fErr := formatNumberPlaceholder(v.VolumeIndex, v.VolumeTotal, 2, widthStr, hasWidth, expr)
		return out, false, fErr
	case "volume_chapter":
		if v.VolumeIndex <= 0 {
			minW := v.IndexMinWidth
			if minW <= 0 {
				minW = 3
			}
			out, fErr := formatNumberPlaceholder(v.Index, v.Total, minW, widthStr, hasWidth, expr)
			return out, false, fErr
		}
		out, fErr := formatNumberPlaceholder(v.VolumeChapter, v.VolumeCount, 3, widthStr, hasWidth, expr)
		return out, false, fErr
	case "date":
		return dateStr, false, nil
	case "ext":
		return ext, true, nil
	default:
		return "", false, libricore.NewError(libricore.CodeOutputUnsafeName, "unknown placeholder in naming template", "placeholder", expr)
	}
}

func normalizeExt(ext string) (string, error) {
	ext = strings.TrimSpace(ext)
	if ext == "" {
		return ".txt", nil
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if len(ext) < 2 || len(ext) > 12 || strings.Count(ext, ".") != 1 {
		return "", libricore.NewError(libricore.CodeOutputUnsafeName, "invalid output extension", "ext", ext)
	}
	for _, r := range ext[1:] {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return "", libricore.NewError(libricore.CodeOutputUnsafeName, "invalid extension character", "ext", ext)
		}
	}
	return ext, nil
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

func isWindowsReservedName(value string) bool {
	upper := strings.ToUpper(strings.TrimRight(value, " ."))
	if dot := strings.IndexByte(upper, '.'); dot >= 0 {
		upper = upper[:dot]
	}
	switch upper {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	runes := []rune(upper)
	if len(runes) == 4 && (string(runes[:3]) == "COM" || string(runes[:3]) == "LPT") {
		last := runes[3]
		return (last >= '1' && last <= '9') || last == '¹' || last == '²' || last == '³'
	}
	return false
}
