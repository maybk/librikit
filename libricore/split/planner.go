package split

import (
	"context"
	"slices"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// Build 按切分规格把编译后的章节单元规划为输出段列表，不执行任何磁盘写入。
func Build(
	ctx context.Context,
	doc *textio.Document,
	units []libricore.CompiledUnit,
	spec libricore.SplitSpec,
	opts Options,
) (Plan, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(units) == 0 {
		return Plan{}, libricore.NewError(libricore.CodePlanNoChapters, "no chapter units to split")
	}
	if err := spec.Validate(); err != nil {
		return Plan{}, err
	}
	if doc == nil && spec.Mode == libricore.SplitModeSize {
		return Plan{}, ErrDocumentRequired
	}

	sizer, err := newByteSizer(doc, opts)
	if err != nil {
		return Plan{}, err
	}
	defer sizer.close()

	var segments []Segment
	switch spec.Mode {
	case "", libricore.SplitModeNone:
		seg, err := buildSingleSegment(ctx, sizer, doc, units, false)
		if err != nil {
			return Plan{}, err
		}
		segments = []Segment{seg}

	case libricore.SplitModeSize:
		segments, err = planBySize(ctx, sizer, doc, units, spec.MaxBytes)

	case libricore.SplitModeSmart:
		segments, err = planSmart(ctx, sizer, doc, units, spec.MaxBytes)

	case libricore.SplitModePerChapter:
		level := spec.Level
		if !level.Valid() {
			level = libricore.LevelChapter
		}
		segments, err = planPerLevel(ctx, sizer, doc, units, level)

	case libricore.SplitModeEveryN:
		if spec.N == 1 {
			segments, err = planPerLevel(ctx, sizer, doc, units, libricore.LevelChapter)
		} else {
			segments, err = planEveryN(ctx, sizer, doc, units, spec.N, spec.GroupByVolume)
		}
	}
	if err != nil {
		return Plan{}, err
	}

	return finalizePlan(segments), nil
}

func buildSingleSegment(
	ctx context.Context,
	sizer *byteSizer,
	doc *textio.Document,
	units []libricore.CompiledUnit,
	preferChapterTitles bool,
) (Segment, error) {
	var ranges []libricore.Range
	headings := make([]Heading, 0, len(units))
	for _, u := range units {
		ranges = appendMergedRanges(ranges, u.Ranges...)
		if h, ok := unitHeading(doc, u); ok {
			headings = append(headings, h)
		}
	}
	bodyLen, err := sizer.rangesBytes(ctx, ranges)
	if err != nil {
		return Segment{}, err
	}

	titleUnits := units
	if preferChapterTitles {
		if chUnits := selectChapterLevelUnits(units); len(chUnits) > 0 {
			titleUnits = chUnits
		}
	}
	firstTitle := firstUnitTitle(titleUnits)
	lastTitle := lastUnitTitle(titleUnits)
	isFM := len(units) == 1 && units[0].Kind == libricore.NodeFrontMatter

	return Segment{
		IsFrontMatter: isFM,
		FirstTitle:    firstTitle,
		LastTitle:     lastTitle,
		FirstShort:    ShortTitle(firstTitle),
		LastShort:     ShortTitle(lastTitle),
		OrdinalRange:  formatOrdinalRange(titleUnits),
		Chapters:      countChapterUnits(titleUnits),
		NodeIDs:       collectUnitNodeIDs(units),
		Ranges:        ranges,
		Headings:      headings,
		EstimatedLen:  bodyLen + sizer.bomLen,
	}, nil
}

// selectChapterLevelUnits 在包含卷/部头与下属章节的分片中，优先筛选章/节/特殊章用于标题与序号范围计算，
// 避免卷序号（如 "第二卷" 的 2）干扰卷内章节范围（如 "第一章~第2-3章" 的 1-3）。
func selectChapterLevelUnits(units []libricore.CompiledUnit) []libricore.CompiledUnit {
	out := make([]libricore.CompiledUnit, 0, len(units))
	for _, u := range units {
		if u.Kind == libricore.NodeHeading && (u.Level == libricore.LevelPart || u.Level == libricore.LevelVolume) {
			continue
		}
		if u.Kind == libricore.NodeFrontMatter {
			continue
		}
		out = append(out, u)
	}
	return out
}

func planBySize(ctx context.Context, sizer *byteSizer, doc *textio.Document, units []libricore.CompiledUnit, maxBytes int64) ([]Segment, error) {
	// 按大小模式忽略章节边界，先把全部保留单元的相邻区间合并，再跨区间连续按字节上限切分。
	var allRanges []libricore.Range
	for _, u := range units {
		allRanges = appendMergedRanges(allRanges, u.Ranges...)
	}
	chunks, err := partitionRanges(ctx, sizer, allRanges, maxBytes)
	if err != nil {
		return nil, err
	}
	unitBounds := buildUnitByteBounds(units)
	unitCursor := 0
	segments := make([]Segment, 0, len(chunks))
	for _, ch := range chunks {
		hs := headingsInRanges(doc, units, ch.ranges)
		firstTitle, lastTitle := headingBounds(hs)
		var nodeIDs []string
		nodeIDs, unitCursor = collectOverlappingUnitNodeIDs(units, unitBounds, unitCursor, ch.ranges)
		segments = append(segments, Segment{
			FirstTitle:   firstTitle,
			LastTitle:    lastTitle,
			FirstShort:   ShortTitle(firstTitle),
			LastShort:    ShortTitle(lastTitle),
			OrdinalRange: formatHeadingOrdinalRange(hs),
			Chapters:     len(hs),
			NodeIDs:      nodeIDs,
			Ranges:       ch.ranges,
			Headings:     hs,
			EstimatedLen: ch.bytes,
		})
	}
	return segments, nil
}

func planSmart(ctx context.Context, sizer *byteSizer, doc *textio.Document, units []libricore.CompiledUnit, maxBytes int64) ([]Segment, error) {
	budget := maxBytes - sizer.bomLen
	if budget <= 0 {
		budget = maxBytes
	}

	// 先将纯卷/部容器与紧随其后的首章捆绑，避免卷标题孤悬在上一个输出文件末尾。
	type smartBundle struct {
		units []libricore.CompiledUnit
	}
	var bundles []smartBundle
	var pending []libricore.CompiledUnit
	for _, u := range units {
		if isPureContainerUnit(sizer, u) {
			pending = append(pending, u)
			continue
		}
		if len(pending) > 0 {
			group := make([]libricore.CompiledUnit, 0, len(pending)+1)
			group = append(group, pending...)
			group = append(group, u)
			bundles = append(bundles, smartBundle{units: group})
			pending = nil
		} else {
			bundles = append(bundles, smartBundle{units: []libricore.CompiledUnit{u}})
		}
	}
	if len(pending) > 0 {
		bundles = append(bundles, smartBundle{units: pending})
	}

	var (
		segments []Segment
		curUnits []libricore.CompiledUnit
		curSize  int64
	)
	flush := func() error {
		if len(curUnits) == 0 {
			return nil
		}
		seg, err := buildSingleSegment(ctx, sizer, doc, curUnits, true)
		if err != nil {
			return err
		}
		segments = append(segments, seg)
		curUnits = nil
		curSize = 0
		return nil
	}

	for _, b := range bundles {
		if err := ctx.Err(); err != nil {
			return nil, libricore.WrapError(libricore.CodeCanceled, "smart split canceled", err)
		}
		var bRanges []libricore.Range
		for _, u := range b.units {
			bRanges = appendMergedRanges(bRanges, u.Ranges...)
		}
		bSize, err := sizer.rangesBytes(ctx, bRanges)
		if err != nil {
			return nil, err
		}
		if bSize <= budget {
			if curSize > 0 && curSize+bSize > budget {
				if err := flush(); err != nil {
					return nil, err
				}
			}
			curUnits = append(curUnits, b.units...)
			curSize += bSize
			continue
		}

		// 单章（含绑定卷标）自身超限：先冲刷已有聚合段，再按行切分并标注拆片序号。
		if err := flush(); err != nil {
			return nil, err
		}
		chunks, err := partitionRanges(ctx, sizer, bRanges, maxBytes)
		if err != nil {
			return nil, err
		}
		titleUnits := selectChapterLevelUnits(b.units)
		if len(titleUnits) == 0 {
			titleUnits = b.units
		}
		anchorTitle := firstUnitTitle(titleUnits)
		anchorShort := ShortTitle(anchorTitle)
		ordRange := formatOrdinalRange(titleUnits)
		for i, ch := range chunks {
			hs := headingsInRanges(doc, b.units, ch.ranges)
			subIdx, subTotal := 0, 0
			if len(chunks) > 1 {
				subIdx = i + 1
				subTotal = len(chunks)
			}
			segments = append(segments, Segment{
				FirstTitle:   anchorTitle,
				LastTitle:    anchorTitle,
				FirstShort:   anchorShort,
				LastShort:    anchorShort,
				OrdinalRange: ordRange,
				SubPartIndex: subIdx,
				SubPartTotal: subTotal,
				Chapters:     1,
				NodeIDs:      collectUnitNodeIDs(b.units),
				Ranges:       ch.ranges,
				Headings:     hs,
				EstimatedLen: ch.bytes,
			})
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return segments, nil
}

func appendMergedRanges(dst []libricore.Range, items ...libricore.Range) []libricore.Range {
	for _, r := range items {
		if r.Empty() {
			continue
		}
		if n := len(dst); n > 0 && dst[n-1].End == r.Start && dst[n-1].EndLine+1 == r.StartLine {
			dst[n-1].End = r.End
			dst[n-1].EndLine = r.EndLine
			continue
		}
		dst = append(dst, r)
	}
	return dst
}

func unitHeading(doc *textio.Document, u libricore.CompiledUnit) (Heading, bool) {
	if u.Kind == libricore.NodeFullText || u.Kind == libricore.NodeFrontMatter {
		return Heading{}, false
	}
	var tr libricore.Range
	if doc != nil && u.Title.Line >= 0 {
		if ln, ok := doc.Line(u.Title.Line); ok {
			tr = libricore.Range{
				StartLine: ln.Index,
				EndLine:   ln.Index,
				Start:     ln.Start,
				End:       ln.End,
			}
		}
	}
	return Heading{
		NodeID:     u.NodeID,
		Kind:       u.Kind,
		Title:      u.Title,
		Level:      u.Level,
		TitleRange: tr,
	}, true
}

func headingsInRanges(doc *textio.Document, units []libricore.CompiledUnit, ranges []libricore.Range) []Heading {
	var out []Heading
	for _, u := range units {
		h, ok := unitHeading(doc, u)
		if !ok || h.TitleRange.Empty() {
			continue
		}
		for _, rng := range ranges {
			if h.TitleRange.Start >= rng.Start && h.TitleRange.End <= rng.End {
				out = append(out, h)
				break
			}
		}
	}
	return out
}

func headingBounds(hs []Heading) (string, string) {
	if len(hs) == 0 {
		return "", ""
	}
	return hs[0].Title.Display, hs[len(hs)-1].Title.Display
}

func firstUnitTitle(units []libricore.CompiledUnit) string {
	for _, u := range units {
		if u.Title.Display != "" {
			return u.Title.Display
		}
	}
	return ""
}

func lastUnitTitle(units []libricore.CompiledUnit) string {
	for _, u := range slices.Backward(units) {
		if u.Title.Display != "" {
			return u.Title.Display
		}
	}
	return ""
}

func countChapterUnits(units []libricore.CompiledUnit) int {
	n := 0
	for _, u := range units {
		if u.Kind == libricore.NodeHeading || u.Kind == libricore.NodeSpecial || u.Kind == libricore.NodeFullText {
			n++
		}
	}
	return n
}

func collectUnitNodeIDs(units []libricore.CompiledUnit) []string {
	seen := make(map[string]struct{}, len(units))
	out := make([]string, 0, len(units))
	add := func(id string) {
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	for _, u := range units {
		if len(u.SourceIDs) > 0 {
			for _, sid := range u.SourceIDs {
				add(sid)
			}
			continue
		}
		add(u.NodeID)
	}
	return out
}

type byteSpan struct {
	start int64
	end   int64
}

func buildUnitByteBounds(units []libricore.CompiledUnit) []byteSpan {
	bounds := make([]byteSpan, len(units))
	for i, u := range units {
		var start, end int64
		first := true
		for _, r := range u.Ranges {
			if r.Empty() {
				continue
			}
			if first || r.Start < start {
				start = r.Start
			}
			if first || r.End > end {
				end = r.End
			}
			first = false
		}
		bounds[i] = byteSpan{start: start, end: end}
	}
	return bounds
}

func collectOverlappingUnitNodeIDs(
	units []libricore.CompiledUnit,
	bounds []byteSpan,
	cursor int,
	ranges []libricore.Range,
) ([]string, int) {
	if len(ranges) == 0 || len(units) == 0 {
		return nil, cursor
	}
	chunkStart := ranges[0].Start
	chunkEnd := ranges[len(ranges)-1].End
	for cursor < len(bounds) && bounds[cursor].end <= chunkStart {
		cursor++
	}
	var matched []libricore.CompiledUnit
	for i := cursor; i < len(bounds); i++ {
		if bounds[i].start >= chunkEnd {
			break
		}
		if rangesOverlap(units[i].Ranges, ranges) {
			matched = append(matched, units[i])
		}
	}
	return collectUnitNodeIDs(matched), cursor
}

func rangesOverlap(a, b []libricore.Range) bool {
	for _, ra := range a {
		if ra.Empty() {
			continue
		}
		for _, rb := range b {
			if rb.Empty() {
				continue
			}
			if ra.Start < rb.End && rb.Start < ra.End {
				return true
			}
		}
	}
	return false
}
