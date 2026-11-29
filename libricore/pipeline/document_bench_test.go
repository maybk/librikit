package pipeline_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/pipeline"
)

func BenchmarkDocumentPipeline(b *testing.B) {
	for _, size := range []int{10, 200} {
		b.Run(fmt.Sprintf("%dMiB", size), func(b *testing.B) {
			dir := b.TempDir()
			path := filepath.Join(dir, "book.txt")
			writeBenchmarkBook(b, path, size<<20)
			ctx := context.Background()
			input := pipeline.Input{Path: path, CacheDir: dir}
			recipe := libricore.DefaultRecipe()
			recipe.Output.Conflict = libricore.ConflictOverwrite
			recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}
			b.Run("Inspect", func(b *testing.B) {
				b.SetBytes(int64(size) << 20)
				for b.Loop() {
					s, err := pipeline.Inspect(ctx, input, recipe.Recognition, nil)
					if err != nil {
						b.Fatal(err)
					}
					if err := s.Close(); err != nil {
						b.Fatal(err)
					}
				}
			})
			s, err := pipeline.Inspect(ctx, input, recipe.Recognition, nil)
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() { _ = s.Close() })
			b.Run("Recognize", func(b *testing.B) {
				b.SetBytes(int64(size) << 20)
				for b.Loop() {
					if _, err := s.Recognize(ctx, recipe.Recognition, nil); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("Execute", func(b *testing.B) {
				b.SetBytes(int64(size) << 20)
				for b.Loop() {
					if _, err := s.Execute(ctx, recipe, nil, nil, nil); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

func writeBenchmarkBook(b *testing.B, path string, targetBytes int) {
	b.Helper()
	f, err := os.Create(path)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	body := strings.Repeat(strings.Repeat("这是一段用于测量长文本处理的正文。", 24)+"\n", 1600)
	for chapter, size := 1, 0; size < targetBytes; chapter++ {
		n, err := fmt.Fprintf(f, "第%d章 示例\n%s\n", chapter, body)
		if err != nil {
			b.Fatal(err)
		}
		size += n
	}
	if err := f.Close(); err != nil {
		b.Fatal(err)
	}
}
