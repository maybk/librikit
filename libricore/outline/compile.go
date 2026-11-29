package outline

import (
	"strings"

	"librikit/libricore"
)

type pendingChunk struct {
	id    string
	rng   libricore.Range
	runes int
}

// Compile 将目录树与用户在工作台的校对处置编译为最终章节单元。
// 每个单元携带按源位置升序、无重叠的区间列表（排除节点会形成合法间隙，不会吞回已排除内容）。
func Compile(o libricore.Outline, edits libricore.Dispositions) ([]libricore.CompiledUnit, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if len(o.Nodes) == 0 {
		return nil, libricore.NewError(libricore.CodePlanNoChapters, "outline has no nodes")
	}

	units := make([]libricore.CompiledUnit, 0, len(o.Nodes))
	var pending []pendingChunk

	for _, node := range o.Nodes {
		disp := node.Disposition
		title := node.Title
		level := node.Level

		if edit, ok := edits[node.ID]; ok {
			if edit.Disposition != nil {
				if !edit.Disposition.Valid() {
					return nil, libricore.NewError(libricore.CodePlanDanglingAttach, "invalid node disposition", "nodeId", node.ID)
				}
				disp = *edit.Disposition
			}
			if edit.TitleOverride != nil {
				trimmed := strings.TrimSpace(*edit.TitleOverride)
				if trimmed != "" {
					title.Display = trimmed
				}
			}
			if edit.LevelOverride != nil && edit.LevelOverride.Valid() {
				level = *edit.LevelOverride
			}
		}

		switch disp {
		case libricore.DispositionAttachNext:
			pending = append(pending, pendingChunk{
				id:    node.ID,
				rng:   node.Range,
				runes: node.Runes,
			})

		case libricore.DispositionAttachPrevious:
			if len(pending) > 0 {
				return nil, libricore.NewError(
					libricore.CodePlanDanglingAttach,
					"attach_previous conflicts with preceding attach_next",
					"nodeId", node.ID,
				)
			}
			if len(units) == 0 {
				return nil, libricore.NewError(
					libricore.CodePlanDanglingAttach,
					"first included node cannot attach_previous",
					"nodeId", node.ID,
				)
			}
			last := &units[len(units)-1]
			last.Ranges = appendAndMergeRange(last.Ranges, node.Range)
			last.Runes += node.Runes
			last.SourceIDs = append(last.SourceIDs, node.ID)

		case libricore.DispositionExclude:
			if len(pending) > 0 {
				return nil, libricore.NewError(
					libricore.CodePlanDanglingAttach,
					"attach_next cannot be followed by exclude",
					"nodeId", pending[0].id,
				)
			}

		case libricore.DispositionInclude:
			var ranges []libricore.Range
			var sourceIDs []string
			runes := 0
			for _, p := range pending {
				ranges = appendAndMergeRange(ranges, p.rng)
				sourceIDs = append(sourceIDs, p.id)
				runes += p.runes
			}
			pending = pending[:0]

			ranges = appendAndMergeRange(ranges, node.Range)
			sourceIDs = append(sourceIDs, node.ID)
			runes += node.Runes

			units = append(units, libricore.CompiledUnit{
				NodeID:    node.ID,
				Kind:      node.Kind,
				Title:     title,
				Level:     level,
				Ranges:    ranges,
				Runes:     runes,
				SourceIDs: sourceIDs,
			})

		default:
			return nil, libricore.NewError(libricore.CodePlanDanglingAttach, "unknown node disposition", "nodeId", node.ID)
		}
	}

	if len(pending) > 0 {
		return nil, libricore.NewError(
			libricore.CodePlanDanglingAttach,
			"trailing attach_next has no following included node",
			"nodeId", pending[len(pending)-1].id,
		)
	}
	if len(units) == 0 {
		return nil, libricore.NewError(libricore.CodePlanNoChapters, "all outline nodes were excluded")
	}
	return units, nil
}

// appendAndMergeRange 将升序区间追加到切片，仅当两区间紧邻时合并，保留排除造成的合法间隙。
func appendAndMergeRange(ranges []libricore.Range, next libricore.Range) []libricore.Range {
	if len(ranges) == 0 {
		return []libricore.Range{next}
	}
	last := &ranges[len(ranges)-1]
	if last.End == next.Start && last.EndLine+1 == next.StartLine {
		last.End = next.End
		last.EndLine = next.EndLine
		return ranges
	}
	return append(ranges, next)
}
