// Package textio 负责文本编码检测、流式解码规范化与低内存分块行索引。
package textio

import (
	"strings"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/encoding/unicode/utf32"

	"librikit/libricore"
)

// 常用规范字符集名称。
const (
	CharsetUTF8        = "UTF-8"
	CharsetUTF8BOM     = "UTF-8 BOM"
	CharsetGB18030     = "GB18030"
	CharsetBig5        = "Big5"
	CharsetShiftJIS    = "Shift_JIS"
	CharsetEUCJP       = "EUC-JP"
	CharsetEUCKR       = "EUC-KR"
	CharsetUTF16LE     = "UTF-16LE"
	CharsetUTF16BE     = "UTF-16BE"
	CharsetUTF32LE     = "UTF-32LE"
	CharsetUTF32BE     = "UTF-32BE"
	CharsetWindows1252 = "Windows-1252"
	CharsetWindows1251 = "Windows-1251"
	CharsetISO88592    = "ISO-8859-2"
)

// SupportedInputCharsets 返回前端编码切换下拉列表展示的常用输入编码（有序）。
func SupportedInputCharsets() []string {
	return []string{
		CharsetUTF8,
		CharsetGB18030,
		CharsetBig5,
		CharsetUTF16LE,
		CharsetUTF16BE,
		CharsetShiftJIS,
		CharsetEUCJP,
		CharsetEUCKR,
		CharsetWindows1252,
		CharsetUTF32LE,
		CharsetUTF32BE,
	}
}

// SupportedOutputCharsets 返回前端输出目标编码下拉列表展示的规范编码（有序）。
func SupportedOutputCharsets() []string {
	return []string{
		CharsetUTF8,
		CharsetUTF8BOM,
		CharsetGB18030,
		CharsetUTF16LE,
	}
}

// CanonicalCharset 将各类别名归约为 LibriKit 规范字符集名。
// 中文场景下 GBK / GB2312 / CP936 一律升级为超集 GB18030，避免生僻字乱码。
func CanonicalCharset(raw string) string {
	norm := strings.ToUpper(strings.TrimSpace(raw))
	norm = strings.ReplaceAll(norm, "_", "-")
	switch norm {
	case "", "UTF-8", "UTF8", "ASCII", "US-ASCII":
		return CharsetUTF8
	case "UTF-8-SIG", "UTF-8 BOM", "UTF-8-BOM", "UTF8-BOM", "UTF8BOM":
		return CharsetUTF8BOM
	case "GB18030", "GBK", "GB2312", "GB-2312", "GB2312-80", "CP936", "MS936", "WINDOWS-936", "EUC-CN":
		return CharsetGB18030
	case "BIG5", "BIG-5", "BIG5-HKSCS", "CP950", "MS950":
		return CharsetBig5
	case "SHIFT-JIS", "SHIFTJIS", "SJIS", "MS-KANJI", "CP932", "WINDOWS-31J":
		return CharsetShiftJIS
	case "EUC-JP", "EUCJP":
		return CharsetEUCJP
	case "EUC-KR", "EUCKR", "CP949", "UHC", "KS-C-5601-1987", "KSC5601":
		return CharsetEUCKR
	case "UTF-16LE", "UTF16LE", "UTF-16-LE":
		return CharsetUTF16LE
	case "UTF-16BE", "UTF16BE", "UTF-16-BE":
		return CharsetUTF16BE
	case "UTF-32LE", "UTF32LE", "UTF-32-LE":
		return CharsetUTF32LE
	case "UTF-32BE", "UTF32BE", "UTF-32-BE":
		return CharsetUTF32BE
	case "WINDOWS-1252", "CP1252", "ISO-8859-1", "ISO8859-1", "LATIN1", "LATIN-1":
		return CharsetWindows1252
	case "WINDOWS-1251", "CP1251":
		return CharsetWindows1251
	case "ISO-8859-2", "ISO8859-2", "LATIN2", "LATIN-2":
		return CharsetISO88592
	default:
		return ""
	}
}

// DecoderFor 返回指定字符集对应的解码器（UTF-8 返回 nil 表示无需转码）。
func DecoderFor(charset string) (encoding.Encoding, string, error) {
	canon := CanonicalCharset(charset)
	if canon == CharsetUTF8BOM {
		canon = CharsetUTF8
	}
	switch canon {
	case CharsetUTF8:
		return nil, CharsetUTF8, nil
	case CharsetGB18030:
		return simplifiedchinese.GB18030, CharsetGB18030, nil
	case CharsetBig5:
		return traditionalchinese.Big5, CharsetBig5, nil
	case CharsetShiftJIS:
		return japanese.ShiftJIS, CharsetShiftJIS, nil
	case CharsetEUCJP:
		return japanese.EUCJP, CharsetEUCJP, nil
	case CharsetEUCKR:
		return korean.EUCKR, CharsetEUCKR, nil
	case CharsetUTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), CharsetUTF16LE, nil
	case CharsetUTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), CharsetUTF16BE, nil
	case CharsetUTF32LE:
		return utf32.UTF32(utf32.LittleEndian, utf32.IgnoreBOM), CharsetUTF32LE, nil
	case CharsetUTF32BE:
		return utf32.UTF32(utf32.BigEndian, utf32.IgnoreBOM), CharsetUTF32BE, nil
	case CharsetWindows1252:
		return charmap.Windows1252, CharsetWindows1252, nil
	case CharsetWindows1251:
		return charmap.Windows1251, CharsetWindows1251, nil
	case CharsetISO88592:
		return charmap.ISO8859_2, CharsetISO88592, nil
	default:
		return nil, "", libricore.NewError(
			libricore.CodeTextIOUnsupported,
			"unsupported text charset",
			"charset", charset,
		)
	}
}

// OutputEncoderFor 返回输出写盘编码器与是否写入 BOM（UTF-8 返回 nil 编码器表示直出）。
func OutputEncoderFor(charset string) (enc encoding.Encoding, bom []byte, canon string, err error) {
	canon = CanonicalCharset(charset)
	if strings.TrimSpace(charset) == "" {
		canon = CharsetUTF8
	}
	switch canon {
	case CharsetUTF8:
		return nil, nil, CharsetUTF8, nil
	case CharsetUTF8BOM:
		return nil, []byte{0xEF, 0xBB, 0xBF}, CharsetUTF8BOM, nil
	case CharsetGB18030:
		return simplifiedchinese.GB18030, nil, CharsetGB18030, nil
	case CharsetUTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), []byte{0xFF, 0xFE}, CharsetUTF16LE, nil
	case CharsetUTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM), []byte{0xFE, 0xFF}, CharsetUTF16BE, nil
	default:
		return nil, nil, "", libricore.NewError(
			libricore.CodeTextIOUnsupported,
			"unsupported output charset",
			"charset", charset,
		)
	}
}
