// Package libritest 提供确定性语料生成器、黄金对比指标与内核不变量断言（仅测试使用）。
package libritest

import (
	"fmt"
	"strings"
)

// HeadingStyle 控制合成语料的章节标题风格。
type HeadingStyle string

const (
	StyleCNChapter   HeadingStyle = "cn-chapter"
	StyleCNHui       HeadingStyle = "cn-hui"
	StyleCNEpisode   HeadingStyle = "cn-episode"
	StyleNumberTitle HeadingStyle = "number-title"
	StyleENChapter   HeadingStyle = "en-chapter"
	StyleDecorated   HeadingStyle = "decorated"
	StyleComposite   HeadingStyle = "composite" // 如 "卷一 第一章 启程"
	StyleCustomDash  HeadingStyle = "custom-dash"
)

// ExpectedHeading 描述黄金语料中预期应被识别出的标题节点。
type ExpectedHeading struct {
	Title string `json:"title"`
	Level string `json:"level"`
	Kind  string `json:"kind"` // heading | special
}

// BookOptions 配置确定性合成长文本的参数。
type BookOptions struct {
	Style             HeadingStyle
	Chapters          int
	Volumes           int // >0 时均匀插入卷标题
	Parts             int // >0 时均匀插入部标题
	IncludePreface    bool
	IncludeSpecial    bool // 插入序章与后记
	ParagraphsPerCh   int
	InjectNoise       bool // 插入量词歧义、叙述引用、网文噪声
	SkipChapterIndex  int  // >0 时故意跳过某章编号（1-based）用于跳号测试
	CorruptChapter    int  // >0 时给某章标题加行首杂字符用于回扫补抓测试
	IncludeAuthorNote bool
}

// GenerateBook 生成确定性测试书稿及其黄金标题列表。
func GenerateBook(opt BookOptions) (string, []ExpectedHeading) {
	if opt.Chapters <= 0 {
		opt.Chapters = 12
	}
	if opt.ParagraphsPerCh <= 0 {
		opt.ParagraphsPerCh = 6
	}
	if opt.Style == "" {
		opt.Style = StyleCNChapter
	}

	var sb strings.Builder
	var expected []ExpectedHeading

	if opt.IncludePreface {
		sb.WriteString("这是一段书稿前言，介绍故事的时代背景与创作缘起。山河远阔，人间烟火，长夜未央。\n\n")
	}

	if opt.IncludeSpecial {
		if opt.Style == StyleENChapter {
			sb.WriteString("Prologue: The Quiet Harbor\n")
			expected = append(expected, ExpectedHeading{Title: "Prologue: The Quiet Harbor", Level: topSpecialLevel(opt), Kind: "special"})
		} else {
			sb.WriteString("序章 夜雨初至\n")
			expected = append(expected, ExpectedHeading{Title: "序章 夜雨初至", Level: topSpecialLevel(opt), Kind: "special"})
		}
		writeBodyParagraphs(&sb, opt.Style == StyleENChapter, 3, 0, false)
	}

	partStep := 0
	if opt.Parts > 0 {
		partStep = max(1, opt.Chapters/opt.Parts)
	}
	volStep := 0
	if opt.Volumes > 0 {
		volStep = max(1, opt.Chapters/opt.Volumes)
	}
	partNo := 0
	volNo := 0

	for ch := 1; ch <= opt.Chapters; ch++ {
		if ch == opt.SkipChapterIndex {
			continue
		}
		if partStep > 0 && (ch-1)%partStep == 0 && partNo < opt.Parts {
			partNo++
			var pTitle string
			if opt.Style == StyleENChapter {
				pTitle = fmt.Sprintf("Part %d: The Crossing", partNo)
			} else {
				pTitle = fmt.Sprintf("第%s部 风云起", cnSmall(partNo))
			}
			sb.WriteString(pTitle + "\n\n")
			expected = append(expected, ExpectedHeading{Title: pTitle, Level: "part", Kind: "heading"})
		}
		if volStep > 0 && (ch-1)%volStep == 0 && volNo < opt.Volumes {
			volNo++
			vTitle := fmt.Sprintf("第%s卷 暗潮涌动", cnSmall(volNo))
			sb.WriteString(vTitle + "\n\n")
			expected = append(expected, ExpectedHeading{Title: vTitle, Level: "volume", Kind: "heading"})
		}

		title := formatHeading(opt.Style, max(1, volNo), ch)
		rawLine := title
		if ch == opt.CorruptChapter {
			rawLine = ">>> " + title + "。"
		}
		sb.WriteString(rawLine + "\n")
		expected = append(expected, ExpectedHeading{
			Title: cleanExpected(opt.Style, title),
			Level: "chapter",
			Kind:  "heading",
		})
		writeBodyParagraphs(&sb, opt.Style == StyleENChapter, opt.ParagraphsPerCh, ch, opt.InjectNoise)
	}

	if opt.IncludeAuthorNote {
		sb.WriteString("请假条与上架感言\n")
		sb.WriteString("各位读者大家好，我今天有点感冒，明天恢复更新，谢谢大家一直以来的订阅和月票支持！\n\n")
	}

	if opt.IncludeSpecial {
		if opt.Style == StyleENChapter {
			sb.WriteString("Epilogue: Dawn\n")
			expected = append(expected, ExpectedHeading{Title: "Epilogue: Dawn", Level: topSpecialLevel(opt), Kind: "special"})
		} else {
			sb.WriteString("后记 终章之外\n")
			expected = append(expected, ExpectedHeading{Title: "后记 终章之外", Level: topSpecialLevel(opt), Kind: "special"})
		}
		writeBodyParagraphs(&sb, opt.Style == StyleENChapter, 2, 999, false)
	}

	return sb.String(), expected
}

// GenerateLargeBook 生成指定近似字节规模（如 10 MB）的标准中文章节测试文本，供基准测试使用。
func GenerateLargeBook(targetBytes int) string {
	const para = "　　长风破浪会有时，直挂云帆济沧海。夜色低垂，江面泛起微光，远处的灯火如星辰般错落有致，众人静立船头，商议明日行程与补给事宜，丝毫不敢懈怠。\n"
	var sb strings.Builder
	sb.Grow(targetBytes + 4096)
	ch := 1
	for sb.Len() < targetBytes {
		fmt.Fprintf(&sb, "第%d章 风云际会\n", ch)
		for range 12 {
			sb.WriteString(para)
		}
		sb.WriteByte('\n')
		ch++
	}
	return sb.String()
}

func formatHeading(style HeadingStyle, vol, ch int) string {
	switch style {
	case StyleCNHui:
		return fmt.Sprintf("第%s回 英雄聚义定乾坤", cnSmall(ch))
	case StyleCNEpisode:
		return fmt.Sprintf("第%d话 星海航路", ch)
	case StyleNumberTitle:
		return fmt.Sprintf("%d. 黎明微光", ch)
	case StyleENChapter:
		return fmt.Sprintf("Chapter %d: Into the Valley", ch)
	case StyleDecorated:
		return fmt.Sprintf("【第%d章】云海苍茫", ch)
	case StyleComposite:
		return fmt.Sprintf("卷%s 第%d章 惊澜初起", cnSmall(vol), ch)
	case StyleCustomDash:
		return fmt.Sprintf("LOG-%03d 观测记录", ch)
	default:
		return fmt.Sprintf("第%d章 山雨欲来", ch)
	}
}

func cleanExpected(_ HeadingStyle, title string) string {
	return title
}

func topSpecialLevel(opt BookOptions) string {
	if opt.Parts > 0 {
		return "part"
	}
	if opt.Volumes > 0 {
		return "volume"
	}
	return "chapter"
}

func writeBodyParagraphs(sb *strings.Builder, english bool, count, ch int, injectNoise bool) {
	for p := range count {
		if english {
			fmt.Fprintf(sb, "    In chapter narrative %d paragraph %d, the wind crossed the open hills and carried distant bells across the quiet valley.\n", ch, p+1)
		} else {
			fmt.Fprintf(sb, "　　山谷间雾气氤氲，第%d段旅程才刚刚开始。众人沿着石阶缓步而行，脚下青苔湿滑，远处隐约传来钟鸣之声，令人心神一振。\n", p+1)
		}
	}
	if injectNoise && !english && ch%3 == 1 {
		sb.WriteString("第三部分方案尚未敲定\n")
		sb.WriteString("第一节课已经开始了\n")
		sb.WriteString("这不是第三章说的吗\n")
		sb.WriteString("第一章到第五章的内容都很精彩\n")
		sb.WriteString("2026-11-27\n")
		sb.WriteString("求月票求推荐票！\n")
	}
	sb.WriteByte('\n')
}

func cnSmall(n int) string {
	digits := []string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	if n <= 0 {
		return "零"
	}
	if n < len(digits) {
		return digits[n]
	}
	if n < 20 {
		if n == 10 {
			return "十"
		}
		return "十" + digits[n%10]
	}
	if n < 100 {
		if n%10 == 0 {
			return digits[n/10] + "十"
		}
		return digits[n/10] + "十" + digits[n%10]
	}
	return fmt.Sprintf("%d", n)
}
