package pipeline

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/codec/md"
	"librikit/libricore/filter"
	"librikit/libricore/naming"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/publish"
	"librikit/libricore/split"
	"librikit/libricore/textio"
)

// PlannedFile 描述单个即将生成文件的预览元信息。
type PlannedFile struct {
	Index        int      `json:"index"`
	FileName     string   `json:"fileName"`
	EstimatedLen int64    `json:"estimatedLen"`
	Chapters     int      `json:"chapters"`
	FirstTitle   string   `json:"firstTitle,omitempty"`
	LastTitle    string   `json:"lastTitle,omitempty"`
	NodeIDs      []string `json:"nodeIds,omitempty"`
	SubPartIndex int      `json:"subPartIndex,omitempty"`
	SubPartTotal int      `json:"subPartTotal,omitempty"`
	IsTOC        bool     `json:"isToc,omitempty"`
}

// PlanPreview 是 PreviewPlan 的输出：展示计划中的目标目录与文件清单，最终文件名由发布时的冲突策略决定。
type PlanPreview struct {
	OutputRoot     string        `json:"outputRoot"`
	Subdir         string        `json:"subdir,omitempty"`
	OutputDir      string        `json:"outputDir"`
	Files          []PlannedFile `json:"files"`
	TotalBytes     int64         `json:"totalBytes"`
	MatchedNodeIDs []string      `json:"matchedNodeIds,omitempty"`
}

type preparedPlan struct {
	doc         *textio.Document
	checkInputs func() error
	inputPaths  []string
	release     func()
	bookMeta    codec.BookMeta
	writer      codec.Writer
	segInputs   []codec.SegmentInput
	segPaths    []naming.ResolvedPath
	preview     PlanPreview
	separateTOC string
	tocFileName string
	outputRoot  string
	subdir      string
	conflict    string
	recipe      libricore.Recipe
}

func (p *preparedPlan) close() {
	if p != nil && p.release != nil {
		p.release()
	}
}

// PreviewPlan 运行流水线第 1–7 步并用 naming 计算输出文件预览，不发布输出文件。
func (s *Session) PreviewPlan(
	ctx context.Context,
	recipe libricore.Recipe,
	edits libricore.Dispositions,
	extraRules []builtin.RuleDef,
) (PlanPreview, error) {
	prep, err := s.prepareExecution(ctx, recipe, edits, extraRules, nil)
	if err != nil {
		return PlanPreview{}, err
	}
	defer prep.close()
	return prep.preview, nil
}

// prepareExecution 统一构建第 3–7 步执行计划，保证 PreviewPlan 与 Execute 所见即所得。
func (s *Session) prepareExecution(
	ctx context.Context,
	recipe libricore.Recipe,
	edits libricore.Dispositions,
	extraRules []builtin.RuleDef,
	emit func(ProgressStage, int),
) (*preparedPlan, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := recipe.Validate(); err != nil {
		return nil, err
	}
	writer, ok := codec.LookupWriter(recipe.Output.Format)
	if !ok {
		return nil, libricore.NewError(libricore.CodeRecipeInvalid, "no codec writer registered", "format", string(recipe.Output.Format))
	}

	s.cleanMu.Lock()
	release := s.cleanMu.Unlock
	fail := func(err error) (*preparedPlan, error) {
		release()
		return nil, err
	}

	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return fail(libricore.NewError(libricore.CodeInputEmpty, "session is closed"))
	}
	rawDoc := s.rawDoc
	curOutline := s.outline
	recognition := s.recognition
	manualSplits := slices.Clone(s.manualSplits)
	inputPaths := slices.Clone(s.inputPaths)
	inputVersions := slices.Clone(s.inputVersions)
	outputBaseDir := s.outputBaseDir
	predefinedOutline := s.predefinedOutline
	hints := s.hints
	s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return fail(libricore.WrapError(libricore.CodeCanceled, "planning canceled", err))
	}
	checkInputs := func() error {
		return checkSessionInputs(rawDoc, inputVersions)
	}
	if err := checkInputs(); err != nil {
		return fail(err)
	}
	if emit != nil {
		emit(StageClean, 20)
	}

	var (
		workDoc     = rawDoc
		workOutline = curOutline
		err         error
	)
	if !predefinedOutline {
		// 预览与后台执行均使用配方请求的识别规则。缓存的目录只在规则未变时可用。
		if !recognition.matches(recipe.Recognition, extraRules) || len(curOutline.Nodes) == 0 {
			recognized, recErr := recognizePlanOutline(ctx, rawDoc, recipe.Recognition, extraRules, hints, manualSplits)
			if recErr != nil {
				return fail(recErr)
			}
			if len(edits) > 0 && EditedOutlineKey(curOutline, edits) != EditedOutlineKey(recognized, edits) {
				return fail(libricore.NewError(libricore.CodePlanEditsUnmapped, "updated recognition rules changed reviewed chapter anchors"))
			}
			curOutline = recognized
		}
		workDoc, workOutline, err = s.planSource(ctx, rawDoc, curOutline, manualSplits, recipe, edits, extraRules, emit)
		if err != nil {
			return fail(err)
		}
	}

	if emit != nil {
		emit(StagePlan, 55)
	}

	// 第 5 步：校对处置编译。
	units, err := outline.Compile(workOutline, edits)
	if err != nil {
		return fail(err)
	}

	// 第 6 步：过滤。
	units, err = filter.Evaluate(ctx, workDoc, units, recipe.Filter)
	if err != nil {
		return fail(err)
	}
	var matchedNodeIDs []string
	if recipe.Filter != nil {
		matchedNodeIDs = collectMatchedNodeIDs(units)
	}

	// 第 7 步：切分规划。
	sp, err := split.Build(ctx, workDoc, units, recipe.Split, split.Options{
		Encoding:   recipe.Output.Encoding,
		LineEnding: recipe.Output.LineEnding,
	})
	if err != nil {
		return fail(err)
	}

	// 计算输出文件名、按卷子目录与输出根目录。
	bookName := workDoc.Source().Name
	dateStr := time.Now().Format("20060102")
	ext := writer.Extension()
	resolvedPaths, usesVolumeSubdirs, err := buildNamingBatch(recipe, bookName, ext, dateStr, sp)
	if err != nil {
		return fail(err)
	}
	relPaths := make([]string, len(resolvedPaths))
	for i, rp := range resolvedPaths {
		relPaths[i] = rp.RelPath
	}

	outputRoot, subdir, err := resolveOutputLocation(recipe, bookName, inputPaths, outputBaseDir, len(sp.Segments), usesVolumeSubdirs)
	if err != nil {
		return fail(err)
	}
	outputDir := outputRoot
	if subdir != "" {
		outputDir = filepath.Join(outputRoot, subdir)
	}

	conflict := recipe.Output.Conflict
	if conflict == "" {
		conflict = libricore.ConflictRename
	}

	// 汇总全书实际层级（用于 Markdown 动态层级映射）。
	presentLevels := collectPresentLevels(units)
	bookMeta := codec.BookMeta{
		Title:         bookName,
		SourceFormat:  workDoc.Source().Format,
		Style:         workOutline.Style,
		PresentLevels: presentLevels,
	}

	frontMatterLabel := defaultFrontMatterLabel(bookName, sp.Segments)
	segInputs := make([]codec.SegmentInput, len(sp.Segments))
	plannedFiles := make([]PlannedFile, 0, len(sp.Segments)+1)
	var totalBytes int64
	for i, seg := range sp.Segments {
		hRefs := make([]codec.HeadingRef, len(seg.Headings))
		for j, h := range seg.Headings {
			hRefs[j] = codec.HeadingRef{
				NodeID:     h.NodeID,
				Kind:       h.Kind,
				Title:      h.Title,
				Level:      h.Level,
				TitleRange: h.TitleRange,
			}
		}
		label := seg.FirstTitle
		if seg.IsFrontMatter && label == "" {
			label = frontMatterLabel
		}
		segInputs[i] = codec.SegmentInput{
			Index:       seg.Index,
			FileName:    resolvedPaths[i].RelPath,
			Label:       label,
			VolumeTitle: seg.VolumeTitle,
			Ranges:      seg.Ranges,
			Headings:    hRefs,
		}
		plannedFiles = append(plannedFiles, PlannedFile{
			Index:        seg.Index,
			FileName:     resolvedPaths[i].RelPath,
			EstimatedLen: seg.EstimatedLen,
			Chapters:     seg.Chapters,
			FirstTitle:   label,
			LastTitle:    seg.LastTitle,
			NodeIDs:      seg.NodeIDs,
			SubPartIndex: seg.SubPartIndex,
			SubPartTotal: seg.SubPartTotal,
		})
		totalBytes += seg.EstimatedLen
	}

	// Markdown 独立目录文件（<书名>_目录.md）。
	var separateTOC, tocFileName string
	if recipe.Output.Format == libricore.FormatMarkdown && recipe.Output.Markdown != nil && recipe.Output.Markdown.SeparateTOC {
		separateTOC = md.RenderSeparateTOC(bookMeta, segInputs, recipe.Output)
		tocFileName = naming.SafeStem(bookName+"_目录", 190) + ".md"
		used := make(map[string]int, len(resolvedPaths))
		for _, rp := range resolvedPaths {
			if rp.Subdir == "" {
				used[strings.ToLower(rp.FileName)] = 1
			}
		}
		tocFileName = naming.DeduplicateFileName(tocFileName, used)
		relPaths = append(relPaths, tocFileName)
		tocLen := int64(len(separateTOC))
		plannedFiles = append(plannedFiles, PlannedFile{
			Index:        0,
			FileName:     tocFileName,
			EstimatedLen: tocLen,
			IsTOC:        true,
		})
		totalBytes += tocLen
	}

	if err := publish.CheckSameAsInput(outputDir, relPaths, inputPaths, conflict); err != nil {
		return fail(err)
	}

	return &preparedPlan{
		doc:         workDoc,
		checkInputs: checkInputs,
		inputPaths:  inputPaths,
		release:     release,
		bookMeta:    bookMeta,
		writer:      writer,
		segInputs:   segInputs,
		segPaths:    resolvedPaths,
		separateTOC: separateTOC,
		tocFileName: tocFileName,
		outputRoot:  outputRoot,
		subdir:      subdir,
		conflict:    conflict,
		recipe:      recipe,
		preview: PlanPreview{
			OutputRoot:     outputRoot,
			Subdir:         subdir,
			OutputDir:      outputDir,
			Files:          plannedFiles,
			TotalBytes:     totalBytes,
			MatchedNodeIDs: matchedNodeIDs,
		},
	}, nil
}
