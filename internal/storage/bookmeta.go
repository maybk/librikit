package storage

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	maxBookTitleRunes  = 120
	maxBookAuthorRunes = 80
	maxBookGenreRunes  = 64
)

// BookMetadataPatch 描述书籍基础元数据（书名、作者、题材分类）的更新载荷。
type BookMetadataPatch struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	Genre  string `json:"genre"`
}

const noiseWordPattern = `精校全本|精校版|精校|校对版|校对|全本|完结版|完结|全集|未删节|无删减|完整版|修订版|珍藏版|典藏版|出版版|带番外|含番外|番外全|txt下载|TXT下载|TXT|txt`

var (
	reFileExt          = regexp.MustCompile(`\.[A-Za-z0-9]{1,8}$`)
	reNoiseBracket     = regexp.MustCompile(`(?i)[(（\[【]\s*(?:` + noiseWordPattern + `)(?:[\s+·&/_\-、，,]*(?:` + noiseWordPattern + `))*\s*[)）\]】]`)
	reTrailingNoise    = regexp.MustCompile(`(?i)(?:[\s_\-]+(?:` + noiseWordPattern + `))+$`)
	reMultiSpace       = regexp.MustCompile(`\s{2,}`)
	reAuthorKeyword    = regexp.MustCompile(`(?i)^(.+?)(?:[\s_\-]*_作者_|[\s_\-]*作者[：:\s]+|[\s_\-]*著[：:]+|\s+by\s+)\s*(.+)$`)
	reRestAuthorKey    = regexp.MustCompile(`(?i)(?:_作者_|作者[：:\s]+|著[：:\s]+|\bby\s+)\s*(.+)`)
	reTrailingParen    = regexp.MustCompile(`^(.+?)\s*[（(]([^）)]+)[）)]$`)
	reAnyParen         = regexp.MustCompile(`[（(]([^）)]+)[）)]`)
	reTrailingZhu      = regexp.MustCompile(`\s*著$`)
	bookBracketRegexes = []*regexp.Regexp{
		regexp.MustCompile(`《([^》]+)》`),
		regexp.MustCompile(`「([^」]+)」`),
		regexp.MustCompile(`『([^』]+)』`),
		regexp.MustCompile(`〈([^〉]+)〉`),
		regexp.MustCompile(`【([^】]+)】`),
	}
)

// ParseBookFilename 从原始文件名或路径中自动清洗书名并提取作者（同时兼容 / 与 \ 路径分隔符）。
// 解析优先级：去扩展名与常见网文噪音标签 → 书名号包裹 → 作者关键词 → 末尾括号作者 → 单一 #/- 分隔 → 兜底原名。
func ParseBookFilename(filename string) (title, author string) {
	base := lastPathSegment(filename)
	if base == "" || base == "." || base == ".." {
		return "", ""
	}
	stem := normalizeMetaText(reFileExt.ReplaceAllString(base, ""), 0)
	if stem == "" {
		stem = normalizeMetaText(base, 0)
	}

	cleaned := stripFilenameNoise(stem)
	if cleaned == "" {
		return normalizeMetaText(stem, maxBookTitleRunes), ""
	}

	for _, re := range bookBracketRegexes {
		loc := re.FindStringSubmatchIndex(cleaned)
		if loc == nil {
			continue
		}
		candidateTitle := cleanTitlePart(cleaned[loc[2]:loc[3]])
		if candidateTitle == "" {
			continue
		}
		rest := strings.TrimSpace(cleaned[:loc[0]] + " " + cleaned[loc[1]:])
		return candidateTitle, cleanAuthorPart(extractAuthorFromRest(rest))
	}

	if m := reAuthorKeyword.FindStringSubmatch(cleaned); m != nil {
		t := cleanTitlePart(m[1])
		a := cleanAuthorPart(m[2])
		if t != "" {
			return t, a
		}
	}

	if m := reTrailingParen.FindStringSubmatch(cleaned); m != nil {
		t := cleanTitlePart(m[1])
		a := cleanAuthorPart(m[2])
		if t != "" {
			return t, a
		}
	}

	for _, sep := range []string{"#", "-"} {
		parts := strings.Split(cleaned, sep)
		if len(parts) != 2 {
			continue
		}
		t := cleanTitlePart(parts[0])
		a := cleanAuthorPart(parts[1])
		if t != "" && a != "" {
			return t, a
		}
	}

	fallback := cleanTitlePart(cleaned)
	if fallback == "" {
		fallback = normalizeMetaText(stem, maxBookTitleRunes)
	}
	return fallback, ""
}

func stripFilenameNoise(input string) string {
	cur := strings.TrimSpace(input)
	for range 4 {
		next := reNoiseBracket.ReplaceAllString(cur, " ")
		next = reTrailingNoise.ReplaceAllString(next, "")
		next = strings.TrimSpace(reMultiSpace.ReplaceAllString(next, " "))
		if next == cur {
			break
		}
		cur = next
	}
	return cur
}

func extractAuthorFromRest(rest string) string {
	rest = stripFilenameNoise(rest)
	if rest == "" {
		return ""
	}
	if m := reRestAuthorKey.FindStringSubmatch(rest); m != nil {
		return m[1]
	}
	if m := reAnyParen.FindStringSubmatch(rest); m != nil {
		return m[1]
	}
	if reTrailingZhu.MatchString(rest) {
		return reTrailingZhu.ReplaceAllString(rest, "")
	}
	return ""
}

func cleanTitlePart(raw string) string {
	trimmed := strings.Trim(strings.TrimSpace(raw), "-_·|｜/\\")
	return normalizeMetaText(trimmed, maxBookTitleRunes)
}

func cleanAuthorPart(raw string) string {
	cleaned := stripFilenameNoise(raw)
	cleaned = reTrailingZhu.ReplaceAllString(cleaned, "")
	cleaned = strings.Trim(strings.TrimSpace(cleaned), "-_·|｜/\\:：")
	return normalizeMetaText(cleaned, maxBookAuthorRunes)
}

// NormalizeBookMetadata 清洗书籍元数据中的控制字符、多余空白并限制长度。
func NormalizeBookMetadata(patch BookMetadataPatch) BookMetadataPatch {
	return BookMetadataPatch{
		Name:   normalizeMetaText(patch.Name, maxBookTitleRunes),
		Author: normalizeMetaText(patch.Author, maxBookAuthorRunes),
		Genre:  normalizeMetaText(patch.Genre, maxBookGenreRunes),
	}
}

func lastPathSegment(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), `/\`)
	if trimmed == "" {
		return ""
	}
	if idx := strings.LastIndexAny(trimmed, `/\`); idx >= 0 {
		return strings.TrimSpace(trimmed[idx+1:])
	}
	return trimmed
}

func normalizeMetaText(raw string, maxRunes int) string {
	sanitized := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, raw)
	compact := strings.TrimSpace(reMultiSpace.ReplaceAllString(sanitized, " "))
	if maxRunes <= 0 {
		return compact
	}
	runes := []rune(compact)
	if len(runes) <= maxRunes {
		return compact
	}
	return strings.TrimSpace(string(runes[:maxRunes]))
}
