package diagnose

import (
	"fmt"
	"strconv"

	"librikit/libricore"
	"librikit/libricore/outline"
)

const (
	maxGapSpan        = 5000
	maxExpandedGapMsg = 20
	maxOpeningGap     = 50
)

type gapProbeTarget struct {
	entryIdx int
	minOrd   int
	maxOrd   int
}

// checkSequencesAndLevels 审计层级跳变、卷级缺号与基于分段 LIS 的章节序号异常。
// 返回：诊断列表、供正文探针使用的缺口前驱章目标映射、以及因夹在连续主干间被判定为疑似误切的节点下标集合。
func checkSequencesAndLevels(
	entries []Entry,
	model sequenceModel,
	profile bookProfile,
) ([]libricore.Diagnostic, map[int]gapProbeTarget, map[int]bool) {
	var diags []libricore.Diagnostic
	gapTargets := make(map[int]gapProbeTarget)
	suspiciousFromSeq := make(map[int]bool)

	diags = append(diags, checkLevelJumps(entries)...)
	diags = append(diags, checkContainerOrdinalGaps(entries)...)

	for segIdx, seg := range model.segments {
		if len(seg.nodes) == 0 {
			continue
		}
		// 1. 非卷/部容器切换下的归 1 重编号提示。
		if seg.resetFrom > 1 && !seg.crossedContain {
			first := entries[seg.nodes[0].entryIdx]
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOrdinalReset,
				Severity: libricore.SeverityInfo,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   first.ID,
				Line:     -1,
				Params: map[string]string{
					"from":  strconv.Itoa(seg.resetFrom),
					"title": first.Title,
				},
			})
		}

		// 2. 首段开篇缺号检测：主干首号 > 1 且前面存在较大前言（极可能是开篇几章漏识别）。
		if segIdx == 0 && len(seg.lisPos) > 0 && profile.frontMatterIdx >= 0 && profile.frontMatterRunes >= 1500 {
			firstMain := seg.nodes[seg.lisPos[0]]
			if firstMain.ordinal > 1 && firstMain.ordinal <= maxOpeningGap {
				e := entries[firstMain.entryIdx]
				emitOrdinalGapRange(&diags, 1, firstMain.ordinal-1, e.ID, entries[profile.frontMatterIdx].Title, e.Title)
				gapTargets[profile.frontMatterIdx] = gapProbeTarget{
					entryIdx: profile.frontMatterIdx,
					minOrd:   1,
					maxOrd:   firstMain.ordinal - 1,
				}
			}
		}

		// 3. 主干 LIS 相邻节点缺号审计（彻底免疫离群单点错号）。
		for k := 1; k < len(seg.lisPos); k++ {
			prevNode := seg.nodes[seg.lisPos[k-1]]
			curNode := seg.nodes[seg.lisPos[k]]
			gap := curNode.ordinal - prevNode.endOrdinal - 1
			if gap > 0 && gap <= maxGapSpan {
				prevEntry := entries[prevNode.entryIdx]
				curEntry := entries[curNode.entryIdx]
				emitOrdinalGapRange(&diags, prevNode.endOrdinal+1, curNode.ordinal-1, curEntry.ID, prevEntry.Title, curEntry.Title)
				gapTargets[prevNode.entryIdx] = gapProbeTarget{
					entryIdx: prevNode.entryIdx,
					minOrd:   prevNode.endOrdinal + 1,
					maxOrd:   curNode.ordinal - 1,
				}
			}
		}

		// 4. 非主干节点分类：同主号校验（合法续章 vs 重复序号）、夹心误切（suspicious）与孤立乱序（ordinal_reorder）。
		for i, node := range seg.nodes {
			if seg.inLIS[i] {
				continue
			}
			curEntry := entries[node.entryIdx]
			if i > 0 {
				prevNode := seg.nodes[i-1]
				if node.ordinal == prevNode.ordinal {
					prevEntry := entries[prevNode.entryIdx]
					if isLegalSameOrdinalContinuation(prevEntry, curEntry) {
						continue
					}
					diags = append(diags, libricore.Diagnostic{
						Code:     libricore.DiagOutlineDuplicateOrdinal,
						Severity: libricore.SeverityWarning,
						Scope:    libricore.ScopeChapter,
						Source:   libricore.SourceDiagnose,
						NodeID:   curEntry.ID,
						Line:     -1,
						Params: map[string]string{
							"ordinal":   strconv.Itoa(node.ordinal),
							"prevTitle": prevEntry.Title,
							"title":     curEntry.Title,
						},
						Actions: []libricore.DiagnosticAction{{Kind: libricore.DiagActionAttachPrevious}},
					})
					continue
				}
			}

			// 若夹在两个相邻连续主干号（N 与 N+1）之间，归类为疑似误判标题，不重复报乱序。
			if isSandwichedBetweenConsecutiveMainline(seg, i) {
				suspiciousFromSeq[node.entryIdx] = true
				continue
			}

			fromOrd := 0
			if i > 0 {
				fromOrd = seg.nodes[i-1].endOrdinal
			}
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOrdinalReorder,
				Severity: libricore.SeverityWarning,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   curEntry.ID,
				Line:     -1,
				Params: map[string]string{
					"from": strconv.Itoa(fromOrd),
					"to":   strconv.Itoa(node.ordinal),
				},
			})
		}
	}

	return diags, gapTargets, suspiciousFromSeq
}

func isLegalSameOrdinalContinuation(prev, cur Entry) bool {
	if outline.HasDecimalOrdinal(cur.Title) || outline.HasDecimalOrdinal(cur.RawTitle) {
		return true
	}
	if outline.HasPartMarker(cur.Title) || outline.HasPartMarker(prev.Title) {
		return true
	}
	return false
}

func isSandwichedBetweenConsecutiveMainline(seg ordinalSegment, idx int) bool {
	prevMain := -1
	for i := idx - 1; i >= 0; i-- {
		if seg.inLIS[i] {
			prevMain = i
			break
		}
	}
	nextMain := -1
	for i := idx + 1; i < len(seg.nodes); i++ {
		if seg.inLIS[i] {
			nextMain = i
			break
		}
	}
	if prevMain < 0 || nextMain < 0 {
		return false
	}
	return seg.nodes[nextMain].ordinal == seg.nodes[prevMain].endOrdinal+1
}

func checkLevelJumps(entries []Entry) []libricore.Diagnostic {
	hasVolume := false
	for _, e := range entries {
		if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelVolume {
			hasVolume = true
			break
		}
	}
	var diags []libricore.Diagnostic
	var prevLevel libricore.Level
	for _, e := range entries {
		if e.Kind != libricore.NodeHeading {
			continue
		}
		if prevLevel != 0 && e.Level > prevLevel+1 {
			if !(prevLevel == libricore.LevelPart && e.Level == libricore.LevelChapter && !hasVolume) {
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineLevelJump,
					Severity: libricore.SeverityInfo,
					Scope:    libricore.ScopeChapter,
					Source:   libricore.SourceDiagnose,
					NodeID:   e.ID,
					Line:     -1,
					Params: map[string]string{
						"from": prevLevel.String(),
						"to":   e.Level.String(),
					},
				})
			}
		}
		prevLevel = e.Level
	}
	return diags
}

// checkContainerOrdinalGaps 对卷（LevelVolume）与部（LevelPart）层级执行 LIS 缺号检测（如第一卷 -> 第三卷）。
func checkContainerOrdinalGaps(entries []Entry) []libricore.Diagnostic {
	var diags []libricore.Diagnostic
	for _, lvl := range []libricore.Level{libricore.LevelPart, libricore.LevelVolume} {
		var nodes []ordinalNode
		for i, e := range entries {
			if e.Kind == libricore.NodeHeading && e.Level == lvl && e.Ordinal != nil {
				nodes = append(nodes, ordinalNode{
					entryIdx:   i,
					ordinal:    *e.Ordinal,
					endOrdinal: entryEndOrdinal(e.Ordinal, e.OrdinalEnd),
				})
			}
		}
		if len(nodes) < 2 {
			continue
		}
		ords := make([]int, len(nodes))
		for i, n := range nodes {
			ords[i] = n.ordinal
		}
		lis := outline.ComputeLISIndices(ords)
		for k := 1; k < len(lis); k++ {
			prev := nodes[lis[k-1]]
			cur := nodes[lis[k]]
			gap := cur.ordinal - prev.endOrdinal - 1
			if gap > 0 && gap <= maxGapSpan {
				emitOrdinalGapRange(&diags, prev.endOrdinal+1, cur.ordinal-1, entries[cur.entryIdx].ID, entries[prev.entryIdx].Title, entries[cur.entryIdx].Title)
			}
		}
	}
	return diags
}

func emitOrdinalGapRange(
	diags *[]libricore.Diagnostic,
	firstMissing, lastMissing int,
	nodeID string,
	afterTitle, beforeTitle string,
) {
	span := lastMissing - firstMissing + 1
	if span <= 0 {
		return
	}
	if span <= maxExpandedGapMsg {
		for m := firstMissing; m <= lastMissing; m++ {
			*diags = append(*diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOrdinalGap,
				Severity: libricore.SeverityWarning,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   nodeID,
				Line:     -1,
				Params: map[string]string{
					"missing": strconv.Itoa(m),
					"after":   afterTitle,
					"before":  beforeTitle,
				},
			})
		}
		return
	}
	*diags = append(*diags, libricore.Diagnostic{
		Code:     libricore.DiagOutlineOrdinalGap,
		Severity: libricore.SeverityWarning,
		Scope:    libricore.ScopeChapter,
		Source:   libricore.SourceDiagnose,
		NodeID:   nodeID,
		Line:     -1,
		Params: map[string]string{
			"missing": fmt.Sprintf("%d..%d", firstMissing, lastMissing),
			"after":   afterTitle,
			"before":  beforeTitle,
		},
	})
}
