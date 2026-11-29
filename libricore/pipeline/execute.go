package pipeline

import (
	"context"
	"io"
	"slices"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/codec/md"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/publish"
)

// Execute 使用与 PreviewPlan 同一份计划，继续执行第 8–9 步渲染与 os.Root 原子发布。
func (s *Session) Execute(
	ctx context.Context,
	recipe libricore.Recipe,
	edits libricore.Dispositions,
	extraRules []builtin.RuleDef,
	progress ProgressFn,
) (publish.Result, error) {
	emit := func(stage ProgressStage, pct int) {
		if progress != nil {
			progress(ProgressEvent{Stage: stage, Progress: pct})
		}
	}
	emit(StageLoad, 5)

	prep, err := s.prepareExecution(ctx, recipe, edits, extraRules, emit)
	if err != nil {
		return publish.Result{}, err
	}
	defer prep.close()

	artifacts := make([]publish.ArtifactSpec, 0, len(prep.segInputs)+1)
	for i, seg := range prep.segInputs {
		segCopy := seg
		rp := prep.segPaths[i]
		artifacts = append(artifacts, publish.ArtifactSpec{
			Subdir:       rp.Subdir,
			FileName:     rp.FileName,
			SegmentIndex: segCopy.Index,
			Write: func(wCtx context.Context, w io.Writer) error {
				return prep.writer.Write(wCtx, w, prep.doc, segCopy, prep.bookMeta, codec.WriteOptions{
					Output: prep.recipe.Output,
				})
			},
		})
	}
	if prep.tocFileName != "" {
		artifacts = append(artifacts, publish.ArtifactSpec{
			FileName:     prep.tocFileName,
			SegmentIndex: 0,
			WriteAfter: func(_ context.Context, w io.Writer, published []publish.PublishedFile) error {
				finalSegments := slices.Clone(prep.segInputs)
				for i, file := range published {
					finalSegments[i].FileName = file.FileName
				}
				_, err := io.WriteString(w, md.RenderSeparateTOC(prep.bookMeta, finalSegments, prep.recipe.Output))
				return err
			},
		})
	}

	emit(StageWrite, 65)
	res, err := publish.Execute(ctx, publish.Request{
		OutputRoot:   prep.outputRoot,
		Subdir:       prep.subdir,
		InputPaths:   prep.inputPaths,
		BeforeCommit: prep.checkInputs,
		Conflict:     prep.conflict,
		Artifacts:    artifacts,
		OnProgress: func(done, total int) {
			if total > 0 {
				pct := min(65+(done*35)/total, 100)
				emit(StageWrite, pct)
			}
		},
	})
	if err != nil {
		return res, err
	}
	emit(StageWrite, 100)
	return res, nil
}
