package outline

import (
	"strings"

	"librikit/libricore"
)

const noSkeletonKey = "__none__\x00"

// denoiseNodeConfidences 对夹在相邻连续序号之间且骨架不一致的章级标题降低识别置信度。
// 结构诊断本身统一由 libricore/diagnose 产出，识别阶段不重复发射。
func denoiseNodeConfidences(nodes []libricore.Node, skeletons map[string]string) {
	chapterIndices := make([]int, 0, len(nodes))
	for i, n := range nodes {
		if n.Kind == libricore.NodeHeading && n.Level == libricore.LevelChapter {
			chapterIndices = append(chapterIndices, i)
		}
	}
	for k := 1; k+1 < len(chapterIndices); k++ {
		prev := nodes[chapterIndices[k-1]]
		curIdx := chapterIndices[k]
		cur := nodes[curIdx]
		next := nodes[chapterIndices[k+1]]
		if cur.RuleID == RuleIDManualSplit {
			continue
		}
		if prev.Title.Ordinal == nil || next.Title.Ordinal == nil {
			continue
		}
		prevEnd := headingEndOrdinal(prev.Title.Ordinal, prev.Title.OrdinalEnd)
		if *next.Title.Ordinal != prevEnd+1 {
			continue
		}
		prevSkel := nodeSkeleton(prev, skeletons)
		nextSkel := nodeSkeleton(next, skeletons)
		curSkel := nodeSkeleton(cur, skeletons)
		if prevSkel != "" && prevSkel != noSkeletonKey && prevSkel == nextSkel && curSkel != prevSkel {
			if nodes[curIdx].Confidence > 0.4 {
				nodes[curIdx].Confidence = 0.4
			}
		}
	}
}

func nodeSkeleton(n libricore.Node, skeletons map[string]string) string {
	if s := skeletons[n.ID]; s != "" {
		return s
	}
	src := n.Title.Display
	if strings.TrimSpace(n.Title.Raw) != "" {
		src = n.Title.Raw
	}
	pref, suf := ExtractSkeleton(src)
	return pref + "\x00" + suf
}
