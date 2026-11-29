package md

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"

	"librikit/libricore"
	"librikit/libricore/codec"
)

// RenderSeparateTOC 生成独立目录文件（<书名>_目录.md），支持单文件、多文件与按卷子目录的跨文件锚点链接。
func RenderSeparateTOC(book codec.BookMeta, segments []codec.SegmentInput, opt libricore.OutputSpec) string {
	mdOpt := normalizeMDOptions(opt.Markdown)
	eol := codec.ResolveLineEnding(opt.LineEnding)
	depthMap := ComputeHeadingDepthMap(book.PresentLevels, mdOpt.bookTitle)

	var sb strings.Builder
	title := strings.TrimSpace(book.Title)
	if title == "" {
		title = "TOC"
	}
	sb.WriteString("# " + title + eol + eol)
	lastVol := ""
	for _, seg := range segments {
		targetFile := escapeRelPath(seg.FileName)
		if len(seg.Headings) == 0 {
			if targetFile != "" {
				label := strings.TrimSpace(seg.Label)
				if label == "" {
					label = seg.FileName
				}
				_, _ = fmt.Fprintf(&sb, "- [%s](%s)%s", label, targetFile, eol)
			}
			continue
		}
		// 按卷拆分且纯卷标题折叠为子目录/上下文时，在独立目录中补齐卷分组标题。
		if seg.VolumeTitle != "" && seg.VolumeTitle != lastVol && !segmentContainsVolumeHeading(seg.Headings) {
			_, _ = fmt.Fprintf(&sb, "- %s%s", seg.VolumeTitle, eol)
			lastVol = seg.VolumeTitle
		}
		extraIndent := 0
		if seg.VolumeTitle != "" && !segmentContainsVolumeHeading(seg.Headings) {
			extraIndent = 1
		}
		_ = writeTOCList(&sb, seg.Headings, depthMap, mdOpt.explicitAnchors, targetFile, eol, extraIndent)
	}
	return sb.String()
}

func escapeRelPath(rel string) string {
	if rel == "" {
		return ""
	}
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func segmentContainsVolumeHeading(headings []codec.HeadingRef) bool {
	for _, h := range headings {
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
			return true
		}
	}
	return false
}

func writeTOCList(w io.Writer, headings []codec.HeadingRef, depthMap map[libricore.Level]int, explicit bool, targetFile, eol string, extraIndent int) error {
	minDepth := 6
	for _, h := range headings {
		if d := depthMap[h.Level]; d > 0 && d < minDepth {
			minDepth = d
		}
	}
	slugCounts := make(map[string]int, len(headings))
	for i, h := range headings {
		depth := depthMap[h.Level]
		indent := max(0, depth-minDepth) + extraIndent
		var anchor string
		if explicit {
			anchor = fmt.Sprintf("c%04d", i+1)
		} else {
			base := slugifyHeading(h.Title.Display)
			anchor = base
			if count := slugCounts[base]; count > 0 {
				anchor = fmt.Sprintf("%s-%d", base, count)
			}
			slugCounts[base]++
		}
		link := "#" + anchor
		if targetFile != "" {
			link = targetFile + link
		}
		if _, err := fmt.Fprintf(w, "%s- [%s](%s)%s", strings.Repeat("  ", indent), h.Title.Display, link, eol); err != nil {
			return err
		}
	}
	return nil
}

func slugifyHeading(title string) string {
	var sb strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(title)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Han, r):
			sb.WriteRune(r)
			lastDash = false
		case unicode.IsSpace(r) || r == '-' || r == '_':
			if !lastDash && sb.Len() > 0 {
				sb.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(sb.String(), "-")
}
