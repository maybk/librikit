package pipeline

import (
	"context"
	"errors"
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

// PreviewPlanFromChapters 在受管章节元数据齐全且配方不需要读取正文内容（非正文过滤、非按大小切分、UTF-8 输出编码）时，
// 零磁盘装配地计算与 InspectChapters + PreviewPlan 字节级一致的输出文件预览。
// 返回 handled=false 时表示该配方需要正文内容（例如正文过滤、非 UTF-8 编码或智能切分遇到超长单章），调用方应回退到 InspectChapters。
func PreviewPlanFromChapters(
	ctx context.Context,
	in ChaptersInput,
	recipe libricore.Recipe,
) (PlanPreview, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(in.Chapters) == 0 {
		return PlanPreview{}, true, libricore.NewError(libricore.CodePlanNoChapters, "no chapters to assemble")
	}
	if err := recipe.Validate(); err != nil {
		return PlanPreview{}, true, err
	}
	writer, ok := codec.LookupWriter(recipe.Output.Format)
	if !ok {
		return PlanPreview{}, true, libricore.NewError(libricore.CodeRecipeInvalid, "no codec writer registered", "format", string(recipe.Output.Format))
	}
	if filter.NeedsDocument(recipe.Filter) || recipe.Split.Mode == libricore.SplitModeSize {
		return PlanPreview{}, false, nil
	}
	enc, _, _, err := textio.OutputEncoderFor(recipe.Output.Encoding)
	if err != nil {
		return PlanPreview{}, true, err
	}
	if enc != nil {
		return PlanPreview{}, false, nil
	}

	workOutline, pureContainers, metaOK, err := buildMetadataOutline(ctx, in)
	if err != nil {
		return PlanPreview{}, true, err
	}
	if !metaOK {
		return PlanPreview{}, false, nil
	}

	format := in.Format
	if !format.Valid() {
		format = libricore.FormatTXT
	}
	prep, err := buildPlanResult(ctx, planBuildParams{
		workOutline:      workOutline,
		recipe:           recipe,
		writer:           writer,
		bookName:         strings.TrimSpace(in.Name),
		sourceFormat:     format,
		inputPaths:       in.ProtectedInputPaths,
		outputBaseDir:    strings.TrimSpace(in.OutputBaseDir),
		pureContainerIDs: pureContainers,
	})
	if err != nil {
		if errors.Is(err, split.ErrDocumentRequired) {
			return PlanPreview{}, false, nil
		}
		return PlanPreview{}, true, err
	}
	return prep.preview, true, nil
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

	prep, err := buildPlanResult(ctx, planBuildParams{
		doc:           workDoc,
		workOutline:   workOutline,
		edits:         edits,
		recipe:        recipe,
		writer:        writer,
		bookName:      workDoc.Source().Name,
		sourceFormat:  workDoc.Source().Format,
		inputPaths:    inputPaths,
		outputBaseDir: outputBaseDir,
	})
	if err != nil {
		return fail(err)
	}
	prep.doc = workDoc
	prep.checkInputs = checkInputs
	prep.inputPaths = inputPaths
	prep.release = release
	return prep, nil
}

type planBuildParams struct {
	doc              *textio.Document
	workOutline      libricore.Outline
	edits            libricore.Dispositions
	recipe           libricore.Recipe
	writer           codec.Writer
	bookName         string
	sourceFormat     libricore.Format
	inputPaths       []string
	outputBaseDir    string
	pureContainerIDs map[string]bool
}

func buildPlanResult(ctx context.Context, p planBuildParams) (*preparedPlan, error) {
	// 第 5 步：校对处置编译。
	units, err := outline.Compile(p.workOutline, p.edits)
	if err != nil {
		return nil, err
	}

	// 第 6 步：过滤。
	units, err = filter.Evaluate(ctx, p.doc, units, p.recipe.Filter)
	if err != nil {
		return nil, err
	}
	var matchedNodeIDs []string
	if p.recipe.Filter != nil {
		matchedNodeIDs = collectMatchedNodeIDs(units)
	}

	// 第 7 步：切分规划。
	sp, err := split.Build(ctx, p.doc, units, p.recipe.Split, split.Options{
		Encoding:         p.recipe.Output.Encoding,
		LineEnding:       p.recipe.Output.LineEnding,
		PureContainerIDs: p.pureContainerIDs,
	})
	if err != nil {
		return nil, err
	}

	// 计算输出文件名、按卷子目录与输出根目录。
	dateStr := time.Now().Format("20060102")
	ext := p.writer.Extension()
	resolvedPaths, usesVolumeSubdirs, err := buildNamingBatch(p.recipe, p.bookName, ext, dateStr, sp)
	if err != nil {
		return nil, err
	}
	relPaths := make([]string, len(resolvedPaths))
	for i, rp := range resolvedPaths {
		relPaths[i] = rp.RelPath
	}

	outputRoot, subdir, err := resolveOutputLocation(p.recipe, p.bookName, p.inputPaths, p.outputBaseDir, len(sp.Segments), usesVolumeSubdirs)
	if err != nil {
		return nil, err
	}
	outputDir := outputRoot
	if subdir != "" {
		outputDir = filepath.Join(outputRoot, subdir)
	}

	conflict := p.recipe.Output.Conflict
	if conflict == "" {
		conflict = libricore.ConflictRename
	}

	// 汇总全书实际层级（用于 Markdown 动态层级映射）。
	presentLevels := collectPresentLevels(units)
	bookMeta := codec.BookMeta{
		Title:         p.bookName,
		SourceFormat:  p.sourceFormat,
		Style:         p.workOutline.Style,
		PresentLevels: presentLevels,
	}

	frontMatterLabel := defaultFrontMatterLabel(p.bookName, sp.Segments)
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

	// Markdown 独立目录文件（中文书 <书名>_目录.md，非中文书 <书名>_TOC.md）。
	var separateTOC, tocFileName string
	if p.recipe.Output.Format == libricore.FormatMarkdown && p.recipe.Output.Markdown != nil && p.recipe.Output.Markdown.SeparateTOC {
		separateTOC = md.RenderSeparateTOC(bookMeta, segInputs, p.recipe.Output)
		tocFileName = naming.SafeStem(p.bookName+defaultTOCSuffix(p.bookName, sp.Segments), 190) + ".md"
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

	if err := publish.CheckSameAsInput(outputDir, relPaths, p.inputPaths, conflict); err != nil {
		return nil, err
	}

	return &preparedPlan{
		bookMeta:    bookMeta,
		writer:      p.writer,
		segInputs:   segInputs,
		segPaths:    resolvedPaths,
		separateTOC: separateTOC,
		tocFileName: tocFileName,
		outputRoot:  outputRoot,
		subdir:      subdir,
		conflict:    conflict,
		recipe:      p.recipe,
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
