package outline

import (
	"slices"

	"librikit/libricore"
)

// mergeHierarchyHeadings 叠加主规则与辅助层级规则（part / volume / special / section）并判定结构风格。
func mergeHierarchyHeadings(
	primary []matchedHeading,
	aux []matchedHeading,
) ([]matchedHeading, libricore.Style) {
	byLine := make(map[int]matchedHeading, len(primary)+len(aux))
	hasChapter := false
	for _, h := range primary {
		byLine[h.Line] = h
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelChapter || h.Level == libricore.LevelSection) {
			hasChapter = true
		}
	}

	// 辅助规则叠加：主规则已命中的行保持主规则，"节" 仅在全书已存在 "章" 级标题时才作为下级挂载。
	for _, h := range aux {
		if _, exists := byLine[h.Line]; exists {
			continue
		}
		if h.Level == libricore.LevelSection && !hasChapter {
			continue
		}
		byLine[h.Line] = h
	}

	merged := make([]matchedHeading, 0, len(byLine))
	for _, h := range byLine {
		merged = append(merged, h)
	}
	slices.SortFunc(merged, func(a, b matchedHeading) int {
		return a.Line - b.Line
	})

	style := detectStyle(merged)
	assignSpecialLevels(merged, style)
	return merged, style
}

func detectStyle(headings []matchedHeading) libricore.Style {
	hasPart := false
	hasVolume := false
	for _, h := range headings {
		if h.Kind != libricore.NodeHeading {
			continue
		}
		switch h.Level {
		case libricore.LevelPart:
			hasPart = true
		case libricore.LevelVolume:
			hasVolume = true
		}
	}
	if hasPart {
		return libricore.StylePartVolumeChapter
	}
	if hasVolume {
		return libricore.StyleVolumeChapter
	}
	return libricore.StyleFlat
}

// assignSpecialLevels 为特殊章节分配自适应层级：
// 出现在首个部/卷之前或全书末尾的特殊章与最高层级同级；卷内则与「章」同级。
func assignSpecialLevels(headings []matchedHeading, style libricore.Style) {
	topLevel := libricore.LevelChapter
	switch style {
	case libricore.StylePartVolumeChapter:
		topLevel = libricore.LevelPart
	case libricore.StyleVolumeChapter:
		topLevel = libricore.LevelVolume
	}

	firstStructIdx := -1
	lastRegularIdx := -1
	for i, h := range headings {
		if h.Kind == libricore.NodeHeading {
			lastRegularIdx = i
			if firstStructIdx < 0 && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
				firstStructIdx = i
			}
		}
	}

	for i := range headings {
		if headings[i].Kind != libricore.NodeSpecial {
			continue
		}
		switch {
		case firstStructIdx >= 0 && i < firstStructIdx:
			headings[i].Level = topLevel
		case lastRegularIdx >= 0 && i > lastRegularIdx:
			headings[i].Level = topLevel
		default:
			headings[i].Level = libricore.LevelChapter
		}
	}
}
