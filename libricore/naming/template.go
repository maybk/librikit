package naming

import (
	"fmt"
	"strconv"
	"strings"

	"librikit/libricore"
)

const (
	maxVolumeDirBytes  = 64
	subdirLeafMaxBytes = 120
)

// DefaultTemplate 按切分模式返回默认命名模板。
func DefaultTemplate(splitMode string) string {
	return DefaultTemplateFor(splitMode, 50)
}

// DefaultTemplateFor 按切分模式返回统一、清晰的默认命名模板。
// 不论单卷或多卷、是否开启按卷建子目录，默认文件名模板始终保持一致；
// 若需在文件名中附带卷名或卷内独立编号，可显式配置 {volume} / {volume_chapter} 等占位符。
func DefaultTemplateFor(splitMode string, everyN int) string {
	switch splitMode {
	case "", libricore.SplitModeNone:
		return "{name}"
	case libricore.SplitModeSize:
		return "{name}_{index}"
	case libricore.SplitModeSmart:
		return "{index}_{title_range}"
	case libricore.SplitModePerChapter:
		return "{index}_{title}"
	case libricore.SplitModeEveryN:
		if everyN == 1 {
			return "{index}_{title}"
		}
		return "{index}_{title_range}"
	default:
		return "{name}_{index}"
	}
}

// RenderVolumeDir 渲染按卷子目录的单层安全目录名（如 "01_第一卷 启程"），绝不包含路径分隔符。
func RenderVolumeDir(volumeIndex, totalVolumes int, volumeTitle string) string {
	width := adaptiveWidth(totalVolumes, 2)
	prefix := fmt.Sprintf("%0*d", width, max(1, volumeIndex))
	title := strings.TrimSpace(volumeTitle)
	if title == "" {
		return SafeStem(prefix, maxVolumeDirBytes)
	}
	return SafeStem(prefix+"_"+title, maxVolumeDirBytes)
}

// SubdirLeafMaxBytes 返回按卷子目录模式下叶文件名的安全字节上限（兼顾 Windows MAX_PATH）。
func SubdirLeafMaxBytes() int {
	return subdirLeafMaxBytes
}

type templateToken struct {
	isPlaceholder bool
	text          string
	isExt         bool
}

func parseAndResolveTokens(tmpl string, vars Variables, dateStr, ext string) ([]templateToken, bool, error) {
	var tokens []templateToken
	hasExtPlaceholder := false
	for i := 0; i < len(tmpl); {
		open := strings.IndexByte(tmpl[i:], '{')
		if open < 0 {
			if tail := tmpl[i:]; tail != "" {
				tokens = append(tokens, templateToken{text: tail})
			}
			break
		}
		if open > 0 {
			tokens = append(tokens, templateToken{text: tmpl[i : i+open]})
		}
		start := i + open + 1
		closeRel := strings.IndexByte(tmpl[start:], '}')
		if closeRel < 0 {
			return nil, false, libricore.NewError(libricore.CodeOutputUnsafeName, "unclosed placeholder in naming template")
		}
		expr := strings.TrimSpace(tmpl[start : start+closeRel])
		i = start + closeRel + 1

		val, isExt, pErr := resolvePlaceholder(expr, vars, dateStr, ext)
		if pErr != nil {
			return nil, false, pErr
		}
		if isExt {
			hasExtPlaceholder = true
			tokens = append(tokens, templateToken{isPlaceholder: true, isExt: true})
			continue
		}
		tokens = append(tokens, templateToken{isPlaceholder: true, text: val})
	}
	return tokens, hasExtPlaceholder, nil
}

// assembleTokens 拼接已解析的模板片段，并在占位符为空时自动折叠相邻冗余连接符（避免 "001__第一章" 或 "书名_001_"）。
func assembleTokens(tokens []templateToken) string {
	work := make([]templateToken, 0, len(tokens))
	for _, tok := range tokens {
		if tok.isExt {
			continue
		}
		work = append(work, tok)
	}

	hasNonEmptyBefore := func(idx int) bool {
		for j := idx - 1; j >= 0; j-- {
			if work[j].text != "" {
				return true
			}
		}
		return false
	}
	hasNonEmptyAfter := func(idx int) bool {
		for j := idx + 1; j < len(work); j++ {
			if work[j].text != "" {
				return true
			}
		}
		return false
	}
	findPrevLiteral := func(idx int) int {
		for j := idx - 1; j >= 0; j-- {
			if work[j].text == "" {
				continue
			}
			if !work[j].isPlaceholder {
				return j
			}
			return -1
		}
		return -1
	}
	findNextLiteral := func(idx int) int {
		for j := idx + 1; j < len(work); j++ {
			if work[j].text == "" {
				continue
			}
			if !work[j].isPlaceholder {
				return j
			}
			return -1
		}
		return -1
	}

	for i := range work {
		if !work[i].isPlaceholder || work[i].text != "" {
			continue
		}
		prevLit := findPrevLiteral(i)
		nextLit := findNextLiteral(i)
		before := hasNonEmptyBefore(i)
		after := hasNonEmptyAfter(i)

		switch {
		case !before && nextLit >= 0:
			work[nextLit].text = trimLeadingConnectors(work[nextLit].text)
		case !after && prevLit >= 0:
			work[prevLit].text = trimTrailingConnectors(work[prevLit].text)
		case prevLit >= 0 && nextLit >= 0 && endsWithConnector(work[prevLit].text) && startsWithConnector(work[nextLit].text):
			work[nextLit].text = trimLeadingConnectors(work[nextLit].text)
		case prevLit >= 0 && endsWithConnector(work[prevLit].text):
			work[prevLit].text = trimTrailingConnectors(work[prevLit].text)
		case nextLit >= 0 && startsWithConnector(work[nextLit].text):
			work[nextLit].text = trimLeadingConnectors(work[nextLit].text)
		}
	}

	var sb strings.Builder
	for _, tok := range work {
		sb.WriteString(tok.text)
	}
	return sb.String()
}

func isTemplateConnector(r rune) bool {
	return r == '_' || r == '-' || r == ' ' || r == '·' || r == '~'
}

func startsWithConnector(s string) bool {
	for _, r := range s {
		return isTemplateConnector(r)
	}
	return false
}

func endsWithConnector(s string) bool {
	var last rune
	has := false
	for _, r := range s {
		last = r
		has = true
	}
	return has && isTemplateConnector(last)
}

func trimLeadingConnectors(s string) string {
	return strings.TrimLeftFunc(s, isTemplateConnector)
}

func trimTrailingConnectors(s string) string {
	return strings.TrimRightFunc(s, isTemplateConnector)
}

func adaptiveWidth(total, minWidth int) int {
	if minWidth < 1 {
		minWidth = 1
	}
	if total <= 0 {
		return minWidth
	}
	digits := len(strconv.Itoa(total))
	return max(minWidth, digits)
}

func formatNumberPlaceholder(val, total, defaultMin int, widthStr string, hasWidth bool, expr string) (string, error) {
	if hasWidth {
		width, convErr := strconv.Atoi(strings.TrimSpace(widthStr))
		if convErr != nil || width < 1 || width > 10 {
			return "", libricore.NewError(libricore.CodeOutputUnsafeName, "invalid numeric width in template", "placeholder", expr)
		}
		return fmt.Sprintf("%0*d", width, val), nil
	}
	width := adaptiveWidth(total, defaultMin)
	return fmt.Sprintf("%0*d", width, val), nil
}
