package outline

import "strings"

var cnDigitValue = map[rune]int{
	'零': 0, '〇': 0,
	'一': 1, '壹': 1,
	'二': 2, '两': 2, '贰': 2,
	'三': 3, '叁': 3,
	'四': 4, '肆': 4,
	'五': 5, '伍': 5,
	'六': 6, '陆': 6,
	'七': 7, '柒': 7,
	'八': 8, '捌': 8,
	'九': 9, '玖': 9,
}

var cnUnitValue = map[rune]int{
	'十': 10, '拾': 10,
	'百': 100, '佰': 100,
	'千': 1000, '仟': 1000,
	'万': 10000, '萬': 10000,
}

var englishNumberWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
	"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
	"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50,
	"sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90,
}

// ParseOrdinal 将单个数字词（阿拉伯/全角/中文大小写/罗马数字/英文 1..99）解析为非负整数。
func ParseOrdinal(token string) (int, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, false
	}
	if v, ok := parseArabicOrFullwidth(token); ok {
		return v, true
	}
	if v, ok := parseChineseNumeral(token); ok {
		return v, true
	}
	if v, ok := parseRomanNumeral(token); ok {
		return v, true
	}
	if v, ok := parseEnglishWordNumber(token); ok {
		return v, true
	}
	return 0, false
}

func parseEnglishWordNumber(token string) (int, bool) {
	lower := strings.ToLower(strings.TrimSpace(token))
	if v, ok := englishNumberWords[lower]; ok {
		return v, true
	}
	if left, right, ok := strings.Cut(lower, "-"); ok {
		tens, ok1 := englishNumberWords[left]
		ones, ok2 := englishNumberWords[right]
		if ok1 && ok2 && tens >= 20 && tens%10 == 0 && ones >= 1 && ones <= 9 {
			return tens + ones, true
		}
	}
	return 0, false
}

func parseArabicOrFullwidth(s string) (int, bool) {
	var val int
	hasDigit := false
	for _, r := range s {
		var d int
		switch {
		case r >= '0' && r <= '9':
			d = int(r - '0')
		case r >= '０' && r <= '９':
			d = int(r - '０')
		default:
			return 0, false
		}
		if val > 100_000_000 {
			return 0, false
		}
		val = val*10 + d
		hasDigit = true
	}
	return val, hasDigit
}

func parseChineseNumeral(s string) (int, bool) {
	runes := []rune(s)
	if len(runes) == 0 {
		return 0, false
	}
	allDigits := true
	for _, r := range runes {
		if _, ok := cnDigitValue[r]; !ok {
			allDigits = false
			break
		}
	}
	if allDigits {
		var val int
		for _, r := range runes {
			if val > 100_000_000 {
				return 0, false
			}
			val = val*10 + cnDigitValue[r]
		}
		return val, true
	}

	var total, section, current int
	lastUnit := 0
	for i, r := range runes {
		if d, ok := cnDigitValue[r]; ok {
			current = d
			if i == len(runes)-1 && lastUnit >= 100 && i > 0 {
				if _, prevWasUnit := cnUnitValue[runes[i-1]]; prevWasUnit {
					section += current * (lastUnit / 10)
					current = 0
				}
			}
			continue
		}
		if u, ok := cnUnitValue[r]; ok {
			if u == 10000 {
				if section == 0 && current == 0 {
					section = 1
				}
				section = (section + current) * u
				total += section
				section = 0
			} else {
				if current == 0 && (u == 10 || section == 0) {
					current = 1
				}
				section += current * u
			}
			current = 0
			lastUnit = u
			continue
		}
		return 0, false
	}
	return total + section + current, true
}

func parseRomanNumeral(s string) (int, bool) {
	if len(s) == 0 || len(s) > 15 {
		return 0, false
	}
	upper := strings.ToUpper(s)
	valOf := func(b byte) int {
		switch b {
		case 'I':
			return 1
		case 'V':
			return 5
		case 'X':
			return 10
		case 'L':
			return 50
		case 'C':
			return 100
		case 'D':
			return 500
		case 'M':
			return 1000
		default:
			return 0
		}
	}
	total := 0
	for i := 0; i < len(upper); i++ {
		cur := valOf(upper[i])
		if cur == 0 {
			return 0, false
		}
		if i+1 < len(upper) {
			next := valOf(upper[i+1])
			if next == 0 {
				return 0, false
			}
			if cur < next {
				total -= cur
				continue
			}
		}
		total += cur
	}
	if total <= 0 || total > 3999 {
		return 0, false
	}
	return total, toCanonicalRoman(total) == upper
}

func toCanonicalRoman(n int) string {
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

func isArabicOrFullwidthDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= '０' && r <= '９')
}

func isChineseNumeralRune(r rune) bool {
	_, okD := cnDigitValue[r]
	if okD {
		return true
	}
	_, okU := cnUnitValue[r]
	return okU
}
