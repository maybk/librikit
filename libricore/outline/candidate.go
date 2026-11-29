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

// IsCandidateLine 判断单行是否可能是章节标题候选（供 clean.unwrap 通过回调复用）。
func IsCandidateLine(raw string, maxRunes int) bool {
	_, ok := inspectCandidateLine(0, raw, maxRunes)
	return ok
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
		"打赏", "本章完", "正文完", "未完待续", "更新时间",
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
	// 3. 以人称代词或叙述引用词开头。
	for _, pref := range narrativeRefPrefixes {
		if strings.HasPrefix(cleaned, pref) && !strings.HasPrefix(cleaned, "这一") {
			// 允许纯特殊词如 "前言"，但排除 "我在第三章说过"、"这不是第三章说的吗"。
			if strings.Contains(cleaned, "第") || strings.Contains(cleaned, "章") || strings.Contains(cleaned, "回") {
				return true
			}
		}
	}
	// 4. 一行内出现两个同级章节号（如 "第一章到第五章的内容"），排除合法的复合标题 "第一卷 第一章"。
	if hasDuplicateChapterRef(cleaned) {
		return true
	}
	// 5. 量词歧义（如 "第三部分"、"第一节课"、"第三集合"）。
	if strings.HasPrefix(cleaned, "第") {
		for _, amb := range quantifierAmbiguities {
			if idx := strings.Index(cleaned, amb); idx > 0 && idx <= 24 {
				// 确保不是真实章节名里附带了 "部分"（如 "第一章 秘密部分"）。
				prefix := cleaned[:idx]
				if !strings.ContainsAny(prefix, "章回卷篇话 ") && !strings.ContainsRune(prefix, '\u3000') {
					return true
				}
			}
		}
	}
	return false
}

func looksLikeDateLine(s string) bool {
	if len(s) < 8 || len(s) > 25 {
		return false
	}
	// YYYY-MM-DD / YYYY/MM/DD / YYYY年MM月DD日
	if s[0] >= '1' && s[0] <= '2' && s[1] >= '0' && s[1] <= '9' && s[2] >= '0' && s[2] <= '9' && s[3] >= '0' && s[3] <= '9' {
		rest := s[4:]
		if strings.HasPrefix(rest, "-") || strings.HasPrefix(rest, "/") || strings.HasPrefix(rest, "年") {
			return true
		}
	}
	return false
}

func hasDuplicateChapterRef(s string) bool {
	_, rest, ok := strings.Cut(s, "第")
	if !ok {
		return false
	}
	between, afterSecond, ok := strings.Cut(rest, "第")
	if !ok {
		return false
	}
	// 如果前一个 "第...卷/部/篇/集"，后一个是 "第...章/回/节/话"，则是合法复合标题，放行！
	if strings.ContainsAny(between, "卷部篇集") && !strings.ContainsAny(between, "章回节话") {
		return false
	}
	// 若同一行两次出现 "第...章/回/节/话"，仅放行合法紧凑合章标题（如 "第10章-第11章 决战"、"第十章、第十一章"），
	// 严格拦截叙述引用（如 "第一章到第五章的内容"）。
	if strings.ContainsAny(between, "章回节话") {
		return !isCompactCombinedChapterLine(s, between, afterSecond)
	}
	// 中间含范围叙述连接词（如 "第一到第五章的内容"）。
	if strings.ContainsAny(between, "到与和") {
		return true
	}
	return false
}

// isCompactCombinedChapterLine 判断形如 "第10章-第11章 标题" / "第十章、第十一章" 是否为紧凑合章标题。
func isCompactCombinedChapterLine(full, between, afterSecond string) bool {
	// 必须以 "第" 开头（排除句中引用），且不含句末标点与常见叙述词。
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
	// between 必须是 "<num><unit><紧邻连接符>"，连接符后直接是第二个 "第"。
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
	// 确认 afterSecond 起始是 "<num><unit>" 且两章序号满足递增小跨度。
	if !strings.ContainsAny(afterSecond, "章回节话") {
		return false
	}
	start, end, ok := ExtractOrdinalRange(full)
	return ok && end != nil && *end > start && *end-start <= maxCombinedChapterSpan
}

// isPureNumberNoise 针对纯数字标题规则的额外噪声过滤。
func isPureNumberNoise(cleaned string) bool {
	// 拒绝 "1：问题..." / "1: xxx" 这类问卷题号。
	runes := []rune(cleaned)
	i := 0
	for i < len(runes) && isArabicOrFullwidthDigit(runes[i]) {
		i++
	}
	if i == 0 || i > 4 {
		return true
	}
	// 允许合法纯数字合章区间如 "10-11 标题"。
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
	// 拒绝小数（"3.14"）。
	if i+1 < len(runes) && runes[i] == '.' && isArabicOrFullwidthDigit(runes[i+1]) {
		return true
	}
	// 尾标题长度 <= 28 且不允许句末标点，只允许汉字/字母/少量常见标题标点。
	tail := strings.TrimSpace(string(runes[i:]))
	tail = strings.TrimLeft(tail, ".、．-_— \u3000")
	tail = strings.TrimSpace(tail)
	tailRunes := []rune(tail)
	if len(tailRunes) > 28 {
		return true
	}
	for _, r := range tailRunes {
		if unicode.Is(unicode.Han, r) ||
			(r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			isArabicOrFullwidthDigit(r) ||
			strings.ContainsRune("（）()【】[]《》·.-—、 　", r) {
			continue
		}
		return true
	}
	return false
}
