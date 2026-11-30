package split

import (
	"context"

	"librikit/libricore"
	"librikit/libricore/textio"
)

func planPerLevel(ctx context.Context, sizer *byteSizer, doc *textio.Document, units []libricore.CompiledUnit, level libricore.Level) ([]Segment, error) {
	if level == libricore.LevelChapter {
		return planPerChapter(ctx, sizer, doc, units)
	}

	// 按卷/部切分：卷首与顶层前置特殊章独立成段；更高层纯容器（如按卷时的纯"第一部"）提供上下文；
	// 遇到目标层级开启新组，其下属单元全部归入同一文件。
	var (
		anc      ancestorContext
		segments []Segment
		group    []libricore.CompiledUnit
		groupAnc ancestorContext
	)
	flush := func() error {
		if len(group) == 0 {
			return nil
		}
		seg, err := buildSingleSegment(ctx, sizer, doc, group, false)
		if err != nil {
			return err
		}
		if level == libricore.LevelVolume && groupAnc.partIndex > 0 {
			seg.PartIndex = groupAnc.partIndex
			seg.PartTitle = groupAnc.partTitle
		}
		segments = append(segments, seg)
		group = nil
		return nil
	}

	for i, u := range units {
		if u.Kind == libricore.NodeFrontMatter {
			if err := flush(); err != nil {
				return nil, err
			}
			seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
			if err != nil {
				return nil, err
			}
			segments = append(segments, seg)
			continue
		}

		// 高于目标切分层级的纯容器（例如按卷切分时遇到纯 "第一部"）仅更新祖先上下文，不吐 1 行空壳文件。
		if u.Kind == libricore.NodeHeading && u.Level < level && isPureContainerUnit(sizer, u) && hasDescendantContent(units, i, u.Level) {
			if err := flush(); err != nil {
				return nil, err
			}
			anc.enterPart(u.Title.Display)
			continue
		}

		if (u.Kind == libricore.NodeHeading && u.Level <= level) || (u.Kind == libricore.NodeSpecial && u.Level <= level) {
			if err := flush(); err != nil {
				return nil, err
			}
			if u.Kind == libricore.NodeHeading && u.Level == libricore.LevelPart {
				anc.enterPart(u.Title.Display)
			} else if u.Kind == libricore.NodeHeading && u.Level == libricore.LevelVolume {
				anc.enterVolume(u.Title.Display)
			}
			groupAnc = anc
		}
		group = append(group, u)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return segments, nil
}

func planPerChapter(ctx context.Context, sizer *byteSizer, doc *textio.Document, units []libricore.CompiledUnit) ([]Segment, error) {
	var (
		anc      ancestorContext
		segments []Segment
	)
	for i, u := range units {
		if u.Kind == libricore.NodeFrontMatter {
			seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
			if err != nil {
				return nil, err
			}
			segments = append(segments, seg)
			continue
		}

		if u.Kind == libricore.NodeHeading && u.Level == libricore.LevelPart {
			anc.enterPart(u.Title.Display)
			if isPureContainerUnit(sizer, u) && hasDescendantContent(units, i, libricore.LevelPart) {
				continue
			}
			seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
			if err != nil {
				return nil, err
			}
			anc.stampSegment(&seg, false)
			segments = append(segments, seg)
			continue
		}

		if u.Kind == libricore.NodeHeading && u.Level == libricore.LevelVolume {
			anc.enterVolume(u.Title.Display)
			if isPureContainerUnit(sizer, u) && hasDescendantContent(units, i, libricore.LevelVolume) {
				continue
			}
			seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
			if err != nil {
				return nil, err
			}
			seg.IsVolumeIntro = true
			anc.stampSegment(&seg, true)
			segments = append(segments, seg)
			continue
		}

		seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
		if err != nil {
			return nil, err
		}
		// 位于顶层的特殊章（如全书序章、全书后记/尾声，层级为 Part/Volume）不归入上一卷。
		attachVol := !(u.Kind == libricore.NodeSpecial && u.Level <= libricore.LevelVolume)
		anc.stampSegment(&seg, attachVol)
		segments = append(segments, seg)
	}
	return segments, nil
}

func planEveryN(ctx context.Context, sizer *byteSizer, doc *textio.Document, units []libricore.CompiledUnit, n int, groupByVolume bool) ([]Segment, error) {
	var (
		anc               ancestorContext
		chunkAnc          ancestorContext
		chunkAttachVolume bool
		segments          []Segment
		pendingContainers []libricore.CompiledUnit
		chunkUnits        []libricore.CompiledUnit
		chapterCount      int
	)
	flush := func() error {
		if len(chunkUnits) == 0 {
			return nil
		}
		seg, err := buildSingleSegment(ctx, sizer, doc, chunkUnits, true)
		if err != nil {
			return err
		}
		chunkAnc.stampSegment(&seg, chunkAttachVolume)
		segments = append(segments, seg)
		chunkUnits = nil
		chapterCount = 0
		return nil
	}

	for _, u := range units {
		if u.Kind == libricore.NodeFrontMatter {
			if err := flush(); err != nil {
				return nil, err
			}
			seg, err := buildSingleSegment(ctx, sizer, doc, []libricore.CompiledUnit{u}, false)
			if err != nil {
				return nil, err
			}
			segments = append(segments, seg)
			continue
		}

		if u.Kind == libricore.NodeHeading && (u.Level == libricore.LevelPart || u.Level == libricore.LevelVolume) {
			if groupByVolume && len(chunkUnits) > 0 {
				if err := flush(); err != nil {
					return nil, err
				}
			}
			if u.Level == libricore.LevelPart {
				anc.enterPart(u.Title.Display)
			} else {
				anc.enterVolume(u.Title.Display)
			}
			if isPureContainerUnit(sizer, u) {
				pendingContainers = append(pendingContainers, u)
				continue
			}
			// 含卷导语正文的卷节点保留在所属卷内，不丢失正文，不占用 N 章配额。
			if len(chunkUnits) == 0 {
				chunkAnc = anc
				chunkAttachVolume = u.Level == libricore.LevelVolume
			}
			chunkUnits = append(chunkUnits, u)
			continue
		}

		isTopSpecial := u.Kind == libricore.NodeSpecial && u.Level <= libricore.LevelVolume
		if groupByVolume && isTopSpecial && len(chunkUnits) > 0 {
			if err := flush(); err != nil {
				return nil, err
			}
		}

		if len(chunkUnits) == 0 {
			chunkAnc = anc
			chunkAttachVolume = !isTopSpecial
		}
		if len(pendingContainers) > 0 {
			chunkUnits = append(chunkUnits, pendingContainers...)
			pendingContainers = nil
		}
		chunkUnits = append(chunkUnits, u)
		chapterCount++
		if chapterCount >= n || (groupByVolume && isTopSpecial) {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}

	if len(pendingContainers) > 0 {
		if len(chunkUnits) == 0 {
			chunkAnc = anc
			chunkAttachVolume = anc.volumeIndex > 0
		}
		chunkUnits = append(chunkUnits, pendingContainers...)
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return segments, nil
}
