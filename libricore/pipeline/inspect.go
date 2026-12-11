package pipeline

import (
	"context"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/codec/md"
	"librikit/libricore/merge"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

// Input 描述单文件打开参数。
type Input struct {
	Path     string
	Encoding string
	CacheDir string
	MaxBytes int64
}

// MergeInput 描述多文件合并打开参数。
type MergeInput struct {
	Name     string
	Files    []merge.InputFile
	Options  merge.Options
	CacheDir string
}

// Inspect 打开单个输入文件并完成编码探测、行索引构建与首次章节识别。
func Inspect(
	ctx context.Context,
	in Input,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	versions, err := textio.CaptureSourceVersions([]string{in.Path})
	if err != nil {
		return nil, err
	}
	format := inferFormatByPath(in.Path)
	reader, ok := codec.LookupReader(format)
	if !ok {
		return nil, libricore.NewError(libricore.CodeRecipeInvalid, "no codec reader registered", "format", string(format))
	}
	stream, err := reader.Open(ctx, in.Path, codec.ReadOptions{
		Encoding: in.Encoding,
		CacheDir: in.CacheDir,
		MaxBytes: in.MaxBytes,
	})
	if err != nil {
		return nil, err
	}
	hints := convertHeadingHints(stream.HeadingHints)
	out, err := outline.Recognize(ctx, stream.Document, spec, outline.RecognizeOptions{
		ExtraRules:   extraRules,
		HeadingHints: hints,
	})
	if err != nil {
		_ = stream.Document.Close()
		return nil, err
	}
	if err := enrichOutlineDiagnostics(ctx, stream.Document, spec.Custom, &out); err != nil {
		_ = stream.Document.Close()
		return nil, err
	}
	if err := textio.CheckSourceVersions(versions); err != nil {
		_ = stream.Document.Close()
		return nil, err
	}
	return &Session{
		inputPaths:    []string{in.Path},
		inputVersions: versions,
		cacheDir:      in.CacheDir,
		rawDoc:        stream.Document,
		hints:         hints,
		baseOutline:   out,
		recognition:   captureRecognition(spec, extraRules),
		outline:       out,
	}, nil
}

// InspectMerge 将多份输入流式合并为统一文档并完成首次识别，后续交互与单文件完全同构。
func InspectMerge(
	ctx context.Context,
	in MergeInput,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	opts := in.Options
	if opts.Name == "" {
		opts.Name = in.Name
	}
	paths := make([]string, 0, len(in.Files))
	for _, f := range in.Files {
		paths = append(paths, f.Path)
	}
	versions, err := textio.CaptureSourceVersions(paths)
	if err != nil {
		return nil, err
	}
	doc, err := merge.Build(ctx, in.Files, opts, in.CacheDir)
	if err != nil {
		return nil, err
	}
	var hints []outline.HeadingHint
	if doc.Source().Format == libricore.FormatMarkdown {
		mdHints, err := md.ExtractHeadingHints(ctx, doc)
		if err != nil {
			_ = doc.Close()
			return nil, err
		}
		hints = convertHeadingHints(mdHints)
	}
	out, err := outline.Recognize(ctx, doc, spec, outline.RecognizeOptions{
		ExtraRules:   extraRules,
		HeadingHints: hints,
	})
	if err != nil {
		_ = doc.Close()
		return nil, err
	}
	if err := enrichOutlineDiagnostics(ctx, doc, spec.Custom, &out); err != nil {
		_ = doc.Close()
		return nil, err
	}
	if err := textio.CheckSourceVersions(versions); err != nil {
		_ = doc.Close()
		return nil, err
	}
	return &Session{
		inputPaths:    paths,
		inputVersions: versions,
		cacheDir:      in.CacheDir,
		rawDoc:        doc,
		hints:         hints,
		baseOutline:   out,
		recognition:   captureRecognition(spec, extraRules),
		outline:       out,
	}, nil
}
