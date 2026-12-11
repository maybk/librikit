package outline

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultMaxTitleRunes 是标题候选行默认最大字符长度。
const DefaultMaxTitleRunes = 120

// candidateLine 表示通过快速预检的候选标题行。
type candidateLine struct {
	Index          int
	Raw            string
	Cleaned        string // 清除不可见字符并去除首尾空白
	RuneLen        int
	HasSentenceEnd bool
	CommaCount     int
}

// StripInvisible 清除零宽与不可见字符（U+200B–U+200F、U+2060、U+00AD、U+FEFF、U+FFF9–U+FFFB）。
func StripInvisible(s string) string {
	hasInv := false
	for _, r := range s {
		if isInvisibleRune(r) {
			hasInv = true
			break
		}
	}
	if !hasInv {
		return s
	}
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if !isInvisibleRune(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func isInvisibleRune(r rune) bool {
	return (r >= 0x200B && r <= 0x200F) ||
		r == 0x2060 ||
		r == 0x00AD ||
		r == 0xFEFF ||
		(r >= 0xFFF9 && r <= 0xFFFB)
}

// IsCandidateLine 判断单行是否可能是章节标题候选（供 clean.unwrap 与 diagnose 通过回调复用）。
func IsCandidateLine(raw string, maxRunes int) bool {
	_, ok := inspectCandidateLine(0, raw, maxRunes)
	return ok
}

// IsNoiseLine 判断清理后的单行文本是否命中内置噪声排除规则（供 diagnose 复用）。
func IsNoiseLine(cleaned string) bool {
	return isNoiseLine(cleaned)
}

// IsSentenceEndPunct 判断字符是否为常见句末标点（供 diagnose 正文长句误判检测复用）。
func IsSentenceEndPunct(r rune) bool {
	return isSentenceEndPunct(r)
}

func inspectCandidateLine(index int, raw string, maxRunes int) (candidateLine, bool) {
	if maxRunes <= 0 {
		maxRunes = DefaultMaxTitleRunes
	}
	// 快速字节长度短路：UTF-8 汉字最多 3 字节，4 字节上界可避免对超长正文行解码。
	if len(raw) == 0 || len(raw) > maxRunes*4+64 {
		return candidateLine{}, false
	}
	cleaned := strings.TrimSpace(StripInvisible(raw))
	if cleaned == "" {
		return candidateLine{}, false
	}
	runeLen := utf8.RuneCountInString(cleaned)
	if runeLen == 0 || runeLen > maxRunes {
		return candidateLine{}, false
	}
	if isNoiseLine(cleaned) {
		return candidateLine{}, false
	}

	lastRune, _ := utf8.DecodeLastRuneInString(cleaned)
	hasSentEnd := isSentenceEndPunct(lastRune)
	commas := strings.Count(cleaned, "，") + strings.Count(cleaned, ",")

	return candidateLine{
		Index:          index,
		Raw:            raw,
		Cleaned:        cleaned,
		RuneLen:        runeLen,
		HasSentenceEnd: hasSentEnd,
		CommaCount:     commas,
	}, true
}

func isSentenceEndPunct(r rune) bool {
	switch r {
	case '。', '！', '？', '…', '.', '!', '?', '；', ';':
		return true
	default:
		return false
	}
}

// 内置噪声排除表。
var (
	narrativeRefPrefixes = []string{
		"我", "你", "他", "她", "它", "我们", "你们", "他们", "大家",
		"这", "那", "不是", "翻到", "看到", "回到", "关于", "前面", "后面", "上面", "下面",
	}
	webNoiseTokens = []string{
		"http://", "https://", "www.",
		"求月票", "求推荐", "求订阅", "求收藏", "求打赏",
		"感谢打赏", "打赏榜", "打赏名单",
		"本章完", "正文完", "未完待续", "更新时间",
		"最新章节", "手机阅读", "请记住本站", "加入书签",
	}
	quantifierAmbiguities = []string{
		"部分", "部门", "部署", "部队", "部落",
		"节课", "节目", "节日", "节拍", "节奏", "节气", "节点",
		"集合", "集和", "集团", "集中", "集市",
	}
	combinedChapterNarrativeTokens = [...]string{
		"的内容", "讲了", "说的", "提到", "开始", "结束", "之后", "之前", "里面",
	}
	// 纯中文数字后仅以空格分隔时易误判正文的高频量词/副词首字。
	cnNumberSpaceNoiseHeads = "个下声次瞬眼步群片阵场点切直样起边会些定般路共向同概"
)

func isNoiseLine(cleaned string) bool {
	lower := strings.ToLower(cleaned)
	// 1. 网文噪声与 URL。
	for _, tok := range webNoiseTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	// 2. 日期行（如 2024-01-01 / 2024年1月1日）。
	if looksLikeDateLine(cleaned) {
		return true
	}
	// 3. 以人称代词或叙述引用词开头（排除以强标题前缀开头的行）。
	if !startsWithLeadingChapterMarker(cleaned) {
		for _, pref := range narrativeRefPrefixes {
			if strings.HasPrefix(cleaned, pref) && !strings.HasPrefix(cleaned, "这一") {
				if strings.Contains(cleaned, "第") || strings.Contains(cleaned, "章") || strings.Contains(cleaned, "回") {
					return true
				}
			}
		}
	}
	// 4. 一行内出现两个同级章节号（如 "第一章到第五章的内容"），排除合法复合标题与副标题含"第"（如 "第02章 第一次相遇"）。
	if hasDuplicateChapterRef(cleaned) {
		return true
	}
	// 5. 量词歧义（如 "第三部分"、"第一节课"、"第三集合"），但不误伤已有单位或分隔符的副标题（如 "第一部：部落之战"）。
	if strings.HasPrefix(cleaned, "第") {
		for _, amb := range quantifierAmbiguities {
			if idx := strings.Index(cleaned, amb); idx > 0 && idx <= 24 {
				prefix := cleaned[:idx]
				if !strings.ContainsAny(prefix, "章回卷部篇集节话 :：、.．·-—_（(【[「『《“") && !strings.ContainsRune(prefix, '\u3000') {
					return true
				}
			}
		}
	}
	return false
}

func startsWithLeadingChapterMarker(cleaned string) bool {
	s := stripMarkdownHeadingPrefix(cleaned)
	if !strings.HasPrefix(s, "第") {
		return false
	}
	runes := []rune(s)
	p := skipInlineSpaces(runes, 1)
	v, end, ok := scanSingleNumeralToken(runes, p)
	if !ok {
		return false
	}
	after := skipOptionalDecimal(runes, end)
	if after == end {
		if _, end2, hasRange := parseTrailingRangeNumeral(runes, end, v); hasRange {
			after = end2
		}
	}
	u := skipInlineSpaces(runes, after)
	return u < len(runes) && strings.ContainsRune("章回节话卷部篇集", runes[u])
}

func looksLikeDateLine(s string) bool {
	if len(s) < 8 || len(s) > 25 {
		return false
	}
	if s[0] >= '1' && s[0] <= '2' && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9' && s[3] >= '0' && s[3] <= '9' {
		rest := s[4:]
		if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "年") {
			return true
		}
	}
	return false
}

type cnChapterMarkerSpan struct {
	start int
	end   int
	unit  rune
}

// findSameLevelChapterMarkers 扫描行内显式中文同级章节标记（第<num>[章回节话]），忽略"第一次""天下第一"等非章节词。
func findSameLevelChapterMarkers(runes []rune) []cnChapterMarkerSpan {
	var spans []cnChapterMarkerSpan
	for i := 0; i < len(runes); i++ {
		if runes[i] != '第' {
			continue
		}
		p := skipInlineSpaces(runes, i+1)
		v, end, ok := scanSingleNumeralToken(runes, p)
		if !ok {
			continue
		}
		after := skipOptionalDecimal(runes, end)
		if after == end {
			if _, end2, hasRange := parseTrailingRangeNumeral(runes, end, v); hasRange {
				after = end2
			}
		}
		u := skipInlineSpaces(runes, after)
		if u < len(runes) && strings.ContainsRune("章回节话", runes[u]) {
			spans = append(spans, cnChapterMarkerSpan{start: i, end: u + 1, unit: runes[u]})
			i = u
		}
	}
	return spans
}

func hasDuplicateChapterRef(s string) bool {
	plain := stripMarkdownHeadingPrefix(s)
	runes := []rune(plain)
	markers := findSameLevelChapterMarkers(runes)
	if len(markers) >= 2 {
		// 仅放行紧凑合章标题（如 "第10章-第11章 决战"、"第十章、第十一章"），其余双章节号一律判噪声。
		between := string(runes[markers[0].start+1 : markers[1].start])
		afterSecond := string(runes[markers[1].start+1:])
		return !isCompactCombinedChapterLine(plain, between, afterSecond)
	}
	if len(markers) == 1 && markers[0].start > 0 {
		// 拦截 "第一到第五章的内容"、"第一与第三章" 这类省略首单位的范围引用，但不误杀合法标题 "第01章 到家了"。
		before := runes[:markers[0].start]
		for i := range before {
			if before[i] != '第' {
				continue
			}
			p := skipInlineSpaces(before, i+1)
			_, end, ok := scanSingleNumeralToken(before, p)
			if !ok {
				continue
			}
			tail := strings.TrimSpace(string(before[end:]))
			if tail != "" && utf8.RuneCountInString(tail) <= 2 && strings.ContainsAny(tail, "到与和") {
				return true
			}
		}
	}
	return false
}

// isCompactCombinedChapterLine 判断形如 "第10章-第11章 标题" / "第十章、第十一章" 是否为紧凑合章标题。
func isCompactCombinedChapterLine(full, between, afterSecond string) bool {
	if !strings.HasPrefix(full, "第") {
		return false
	}
	lastRune, _ := utf8.DecodeLastRuneInString(full)
	if isSentenceEndPunct(lastRune) {
		return false
	}
	for _, narr := range combinedChapterNarrativeTokens {
		if strings.Contains(full, narr) {
			return false
		}
	}
	unitIdx := strings.IndexAny(between, "章回节话")
	if unitIdx < 0 {
		return false
	}
	_, unitSize := utf8.DecodeRuneInString(between[unitIdx:])
	conn := strings.TrimSpace(between[unitIdx+unitSize:])
	if conn == "" || utf8.RuneCountInString(conn) > 2 {
		return false
	}
	for _, r := range conn {
		if !strings.ContainsRune("-—~～、,/&", r) {
			return false
		}
	}
	if !strings.ContainsAny(afterSecond, "章回节话") {
		return false
	}
	start, end, ok := ExtractOrdinalRange(full)
	return ok && end != nil && *end > start && *end-start <= maxCombinedChapterSpan
}

// isPureNumberNoise 针对纯数字标题规则的额外噪声过滤。
func isPureNumberNoise(cleaned string) bool {
	plain := stripMarkdownHeadingPrefix(cleaned)
	runes := []rune(plain)
	i := 0
	for i < len(runes) && isArabicOrFullwidthDigit(runes[i]) {
		i++
	}
	if i == 0 || i > 4 {
		return true
	}
	if i < len(runes) && strings.ContainsRune("-—~～", runes[i]) {
		j := i + 1
		for j < len(runes) && isArabicOrFullwidthDigit(runes[j]) {
			j++
		}
		if j > i+1 && j-(i+1) <= 4 {
			v1, ok1 := parseArabicOrFullwidth(string(runes[:i]))
			v2, ok2 := parseArabicOrFullwidth(string(runes[i+1 : j]))
			if !ok1 || !ok2 || v2 <= v1 || v2-v1 > maxCombinedChapterSpan {
				return true
			}
			i = j
		}
	}
	if i < len(runes) && (runes[i] == ':' || runes[i] == '：') {
		return true
	}
	if i+1 < len(runes) && runes[i] == '.' && isArabicOrFullwidthDigit(runes[i+1]) {
		return true
	}
	return hasInvalidShortTitleTail(string(runes[i:]), 28)
}

// isPureCNNumberNoise 针对纯中文数字标题（如 "一、初遇"）的额外噪声过滤。
func isPureCNNumberNoise(cleaned string) bool {
	plain := stripMarkdownHeadingPrefix(cleaned)
	runes := []rune(plain)
	i := 0
	for i < len(runes) && isChineseNumeralRune(runes[i]) {
		i++
	}
	if i == 0 || i > 8 {
		return true
	}
	v, ok := parseChineseNumeral(string(runes[:i]))
	if !ok || v <= 0 || v > 9999 {
		return true
	}
	if i == len(runes) {
		return false
	}
	sep := runes[i]
	if sep == ':' || sep == '：' {
		return true
	}
	isSpaceSep := unicode.IsSpace(sep)
	if !isSpaceSep && !strings.ContainsRune("、.．-—_", sep) {
		return true
	}
	tail := strings.TrimSpace(strings.TrimLeft(string(runes[i:]), ".、．-_— \u3000"))
	if isSpaceSep && tail != "" {
		firstTail, _ := utf8.DecodeRuneInString(tail)
		if strings.ContainsRune(cnNumberSpaceNoiseHeads, firstTail) {
			return true
		}
	}
	return hasInvalidShortTitleTail(tail, 28)
}

func hasInvalidShortTitleTail(rawTail string, maxRunes int) bool {
	tail := strings.TrimSpace(strings.TrimLeft(rawTail, ".、．-_— \u3000"))
	tailRunes := []rune(tail)
	if len(tailRunes) > maxRunes {
		return true
	}
	for _, r := range tailRunes {
		if unicode.Is(unicode.Han, r) ||
			(r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			isArabicOrFullwidthDigit(r) ||
			strings.ContainsRune("（）()【】[]《》「」『』·.-—、 　", r) {
			continue
		}
		return true
	}
	return false
}
