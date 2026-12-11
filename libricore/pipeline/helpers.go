package pipeline

import (
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"librikit/libricore"
	"librikit/libricore/naming"
	"librikit/libricore/split"
)

func resolveOutputLocation(recipe libricore.Recipe, bookName string, inputPaths []string, outputBaseDir string, segmentCount int, usesVolumeSubdirs bool) (rootDir, subdir string, err error) {
	loc := recipe.Output.Location
	mode := loc.Mode
	if mode == "" {
		mode = libricore.OutputLocationBeside
	}
	if mode == libricore.OutputLocationCustom {
		rootDir = filepath.Clean(loc.Path)
	} else if strings.TrimSpace(outputBaseDir) != "" {
		rootDir = filepath.Clean(outputBaseDir)
	} else {
		if len(inputPaths) == 0 || inputPaths[0] == "" {
			return "", "", libricore.NewError(libricore.CodeRecipeInvalid, "beside output mode requires source file path")
		}
		rootDir = filepath.Dir(inputPaths[0])
	}

	// 单文件不切分且不生成独立目录时，不建子目录。
	hasSeparateTOC := recipe.Output.Format == libricore.FormatMarkdown && recipe.Output.Markdown != nil && recipe.Output.Markdown.SeparateTOC
	createSubdir := true
	if loc.CreateSubdir != nil {
		createSubdir = *loc.CreateSubdir
	}
	if segmentCount > 1 || hasSeparateTOC || usesVolumeSubdirs {
		if mode == libricore.OutputLocationBeside || createSubdir {
			maxDirBytes := 100
			if usesVolumeSubdirs {
				// 为按卷二级子目录与 Windows MAX_PATH 留足余量。
				maxDirBytes = 72
			}
			subdir = naming.SafeStem(bookName, maxDirBytes)
		}
	}
	return rootDir, subdir, nil
}

func buildNamingBatch(
	recipe libricore.Recipe,
	bookName string,
	ext string,
	dateStr string,
	sp split.Plan,
) ([]naming.ResolvedPath, bool, error) {
	hasVolumes := sp.TotalVolumes > 0
	canGroupByVol := hasVolumes && recipe.Split.GroupByVolume && (recipe.Split.Mode == libricore.SplitModeEveryN ||
		(recipe.Split.Mode == libricore.SplitModePerChapter && (recipe.Split.Level == 0 || recipe.Split.Level == libricore.LevelChapter)))
	customTmpl := strings.TrimSpace(recipe.Output.Naming.Template)
	frontMatterLabel := defaultFrontMatterLabel(bookName, sp.Segments)

	indexMinWidth := 3
	if recipe.Split.Mode == libricore.SplitModePerChapter &&
		(recipe.Split.Level == libricore.LevelVolume || recipe.Split.Level == libricore.LevelPart) {
		indexMinWidth = 2
	}

	items := make([]naming.BatchItem, len(sp.Segments))
	usesVolumeSubdirs := false
	for i, seg := range sp.Segments {
		title := strings.TrimSpace(seg.FirstTitle)
		if seg.IsFrontMatter && title == "" {
			title = frontMatterLabel
		}
		displayTitle := title
		if seg.SubPartTotal > 1 && displayTitle != "" {
			displayTitle = fmt.Sprintf("%s (%d-%d)", displayTitle, seg.SubPartIndex, seg.SubPartTotal)
		}

		titleRange := ""
		if seg.FirstShort != "" && seg.LastShort != "" && seg.Chapters > 1 && seg.FirstShort != seg.LastShort {
			titleRange = seg.FirstShort + "~" + seg.LastShort
		} else if displayTitle != "" {
			titleRange = displayTitle
		}

		subdir := ""
		if canGroupByVol && seg.VolumeIndex > 0 {
			subdir = naming.RenderVolumeDir(seg.VolumeIndex, sp.TotalVolumes, seg.VolumeTitle)
			usesVolumeSubdirs = true
		}

		tmpl := customTmpl
		if tmpl == "" {
			if seg.IsFrontMatter {
				tmpl = "{index}_{title}"
			} else {
				tmpl = naming.DefaultTemplateFor(recipe.Split.Mode, recipe.Split.N)
				if displayTitle == "" && titleRange == "" &&
					(strings.Contains(tmpl, "{title}") || strings.Contains(tmpl, "{title_range}")) {
					tmpl = "{name}_{index}"
				}
			}
		}

		maxFileBytes := 0
		if subdir != "" {
			maxFileBytes = naming.SubdirLeafMaxBytes()
		}

		items[i] = naming.BatchItem{
			Template: tmpl,
			Subdir:   subdir,
			Vars: naming.Variables{
				Name:          bookName,
				Index:         seg.Index,
				Total:         sp.ContentSegments,
				IndexMinWidth: indexMinWidth,
				Title:         displayTitle,
				Last:          strings.TrimSpace(seg.LastTitle),
				TitleRange:    titleRange,
				Range:         seg.OrdinalRange,
				Part:          seg.PartTitle,
				Volume:        seg.VolumeTitle,
				VolumeIndex:   seg.VolumeIndex,
				VolumeTotal:   sp.TotalVolumes,
				VolumeChapter: seg.IndexInVolume,
				VolumeCount:   seg.VolumeTotal,
				Date:          dateStr,
				Ext:           ext,
				MaxBytes:      maxFileBytes,
			},
		}
	}

	resolved, err := naming.RenderBatchPaths(items)
	if err != nil {
		return nil, false, err
	}
	return resolved, usesVolumeSubdirs, nil
}

func preferChineseLabel(bookName string, segments []split.Segment) bool {
	if containsCJK(bookName) {
		return true
	}
	for _, seg := range segments {
		if containsCJK(seg.FirstTitle) || containsCJK(seg.VolumeTitle) {
			return true
		}
	}
	return false
}

func defaultFrontMatterLabel(bookName string, segments []split.Segment) string {
	if preferChineseLabel(bookName, segments) {
		return "前言"
	}
	return "Front Matter"
}

func defaultTOCSuffix(bookName string, segments []split.Segment) string {
	if preferChineseLabel(bookName, segments) {
		return "_目录"
	}
	return "_TOC"
}

func containsCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func collectPresentLevels(units []libricore.CompiledUnit) []libricore.Level {
	seen := make(map[libricore.Level]bool, 4)
	var out []libricore.Level
	for _, u := range units {
		if (u.Kind == libricore.NodeHeading || u.Kind == libricore.NodeSpecial) && u.Level.Valid() && !seen[u.Level] {
			seen[u.Level] = true
			out = append(out, u.Level)
		}
	}
	slices.Sort(out)
	return out
}

func collectMatchedNodeIDs(units []libricore.CompiledUnit) []string {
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

// MarshalCleanSpecKey 供后续会话缓存清洗状态复用。
func MarshalCleanSpecKey(spec libricore.CleanSpec) string {
	b, err := json.Marshal(spec)
	if err != nil {
		return ""
	}
	return string(b)
}
