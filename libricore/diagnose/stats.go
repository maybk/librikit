package diagnose

import (
	"strings"
	"unicode"

	"librikit/libricore"
	"librikit/libricore/outline"
)

const (
	tinyChapterRuneThreshold = 50
	noSkeletonMarker         = "__none__\x00"
)

type bookProfile struct {
	totalRunes       int
	leafLevel        libricore.Level
	sizes            outline.RobustSizeProfile
	frontMatterIdx   int // -1 表示无前言
	frontMatterRunes int
}

type ordinalNode struct {
	entryIdx   int
	ordinal    int
	endOrdinal int
}

type ordinalSegment struct {
	nodes          []ordinalNode
	lisPos         []int
	inLIS          map[int]bool // segment 内下标 -> 是否在主干 LIS 上
	resetFrom      int          // > 0 表示无容器切换但合法归 1（前段末号）
	crossedContain bool
}

type sequenceModel struct {
	leafLevel   libricore.Level
	segments    []ordinalSegment
	offMainline map[int]bool // entryIdx -> 脱离主干 LIS
}

// DetectStyle 根据活跃章节最高结构层级判定目录风格。
func DetectStyle(entries []Entry) libricore.Style {
	hasPart := false
	hasVolume := false
	for _, e := range entries {
		if e.Kind != libricore.NodeHeading {
			continue
		}
		switch e.Level {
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

func computeBookProfile(entries []Entry) bookProfile {
	p := bookProfile{
		leafLevel:      libricore.LevelChapter,
		frontMatterIdx: -1,
	}

	chapterSizes := make([]int, 0, len(entries))
	sectionSizes := make([]int, 0, len(entries))
	for i, e := range entries {
		p.totalRunes += max(0, e.Runes)
		if e.Kind == libricore.NodeFrontMatter {
			p.frontMatterIdx = i
			p.frontMatterRunes = max(0, e.Runes)
			continue
		}
		if e.Kind != libricore.NodeHeading {
			continue
		}
		switch e.Level {
		case libricore.LevelChapter:
			chapterSizes = append(chapterSizes, max(0, e.Runes))
		case libricore.LevelSection:
			sectionSizes = append(sectionSizes, max(0, e.Runes))
		}
	}

	leafSizes := chapterSizes
	if len(leafSizes) == 0 && len(sectionSizes) > 0 {
		p.leafLevel = libricore.LevelSection
		leafSizes = sectionSizes
	}
	p.sizes = outline.ComputeRobustSizeProfile(leafSizes)
	return p
}

func isOversizedRunes(runes int, p bookProfile) bool {
	return p.sizes.IsOversized(runes, false)
}

func buildSequenceModel(entries []Entry, excludedIdx map[int]bool) sequenceModel {
	leafLevel := libricore.LevelChapter
	hasChapter := false
	for i, e := range entries {
		if excludedIdx[i] {
			continue
		}
		if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelChapter {
			hasChapter = true
			break
		}
	}
	if !hasChapter {
		for i, e := range entries {
			if excludedIdx[i] {
				continue
			}
			if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelSection {
				leafLevel = libricore.LevelSection
				break
			}
		}
	}

	model := sequenceModel{
		leafLevel:   leafLevel,
		offMainline: make(map[int]bool),
	}

	var cur []ordinalNode
	curCrossed := false
	curResetFrom := 0

	flush := func() {
		if len(cur) == 0 {
			return
		}
		seg := finalizeSegment(cur, curCrossed, curResetFrom)
		for i, n := range seg.nodes {
			if !seg.inLIS[i] {
				model.offMainline[n.entryIdx] = true
			}
		}
		model.segments = append(model.segments, seg)
		cur = nil
		curCrossed = false
		curResetFrom = 0
	}

	crossedPending := false
	for i, e := range entries {
		if excludedIdx[i] {
			continue
		}
		if e.Kind == libricore.NodeHeading && isContainerFor(e.Level, leafLevel) {
			// 跨卷延续顺编号（如 第一卷 第1..50章 -> 第二卷 第52..100章）保持连续段以捕获跨卷缺号。
			if len(cur) > 0 {
				nextOrd := nextLeafOrdinal(entries, i, leafLevel, excludedIdx, true)
				if nextOrd > segmentTailMainOrdinal(cur) {
					continue
				}
			}
			flush()
			crossedPending = true
			continue
		}
		if e.Kind != libricore.NodeHeading || e.Level != leafLevel || e.Ordinal == nil {
			continue
		}
		ord := *e.Ordinal
		endOrd := entryEndOrdinal(e.Ordinal, e.OrdinalEnd)

		if len(cur) == 0 {
			curCrossed = crossedPending
			crossedPending = false
			cur = append(cur, ordinalNode{entryIdx: i, ordinal: ord, endOrdinal: endOrd})
			continue
		}

		// 无容器切换时遇到归 1：仅当后续紧跟递增号（2）时才视作合法重编号开启新段，否则保留在原段由 LIS 识别为孤立误切。
		prevEnd := cur[len(cur)-1].endOrdinal
		if ord == 1 && prevEnd > 1 && nextLeafOrdinal(entries, i, leafLevel, excludedIdx, false) == 2 {
			flush()
			curResetFrom = prevEnd
			cur = append(cur, ordinalNode{entryIdx: i, ordinal: ord, endOrdinal: endOrd})
			continue
		}
		cur = append(cur, ordinalNode{entryIdx: i, ordinal: ord, endOrdinal: endOrd})
	}
	flush()
	return model
}

func segmentTailMainOrdinal(nodes []ordinalNode) int {
	ords := make([]int, len(nodes))
	for i, n := range nodes {
		ords[i] = n.ordinal
	}
	lis := outline.ComputeLISIndices(ords)
	if len(lis) == 0 {
		return nodes[len(nodes)-1].endOrdinal
	}
	return nodes[lis[len(lis)-1]].endOrdinal
}

func finalizeSegment(nodes []ordinalNode, crossed bool, resetFrom int) ordinalSegment {
	// ComputeLISIndices 在遇到同号重复值时保留首次出现的正主在主干上，
	// 后续同号续章或重号留在非主干集合，交由 checkSequencesAndLevels 统一分类校验。
	ords := make([]int, len(nodes))
	for i, n := range nodes {
		ords[i] = n.ordinal
	}
	lisPos := outline.ComputeLISIndices(ords)
	inLIS := make(map[int]bool, len(lisPos))
	for _, pos := range lisPos {
		inLIS[pos] = true
	}
	return ordinalSegment{
		nodes:          nodes,
		lisPos:         lisPos,
		inLIS:          inLIS,
		resetFrom:      resetFrom,
		crossedContain: crossed,
	}
}

func isContainerFor(lvl, leafLevel libricore.Level) bool {
	if leafLevel == libricore.LevelSection {
		return lvl == libricore.LevelPart || lvl == libricore.LevelVolume || lvl == libricore.LevelChapter
	}
	return lvl == libricore.LevelPart || lvl == libricore.LevelVolume
}

func nextLeafOrdinal(entries []Entry, from int, leafLevel libricore.Level, excludedIdx map[int]bool, skipContainers bool) int {
	for i := from + 1; i < len(entries); i++ {
		if excludedIdx[i] {
			continue
		}
		e := entries[i]
		if e.Kind == libricore.NodeHeading && isContainerFor(e.Level, leafLevel) {
			if skipContainers {
				continue
			}
			return -1
		}
		if e.Kind == libricore.NodeHeading && e.Level == leafLevel && e.Ordinal != nil {
			return *e.Ordinal
		}
	}
	return -1
}

func entryEndOrdinal(ord, ordEnd *int) int {
	if ord == nil {
		return 0
	}
	if ordEnd != nil && *ordEnd > *ord {
		return *ordEnd
	}
	return *ord
}

func entryBodyRunes(e Entry) int {
	if e.HasBodyRunes {
		return max(0, e.BodyRunes)
	}
	titleRunes := len([]rune(strings.ReplaceAll(e.Title, " ", "")))
	if e.Runes <= titleRunes {
		return 0
	}
	return e.Runes - titleRunes
}

func entrySkeleton(e Entry) string {
	if e.Skeleton != "" {
		return e.Skeleton
	}
	src := e.Title
	if !e.Edited && strings.TrimSpace(e.RawTitle) != "" {
		src = e.RawTitle
	}
	pref, suf := outline.ExtractSkeleton(src)
	return pref + "\x00" + suf
}

func isStructuralContainer(e Entry) bool {
	if e.Kind == libricore.NodeFrontMatter || e.Kind == libricore.NodeFullText {
		return true
	}
	return e.Kind == libricore.NodeHeading && (e.Level == libricore.LevelPart || e.Level == libricore.LevelVolume)
}

func normalizeTitleKey(title string) string {
	clean := outline.CleanDisplayTitle(title)
	if clean == "" {
		return ""
	}
	var sb strings.Builder
	sb.Grow(len(clean))
	for _, r := range strings.ToLower(clean) {
		if unicode.IsSpace(r) {
			continue
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
