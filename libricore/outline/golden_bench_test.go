package outline_test

import (
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"librikit/libricore"
	"librikit/libricore/libritest"
	"librikit/libricore/outline"
	"librikit/libricore/textio"
)

type goldenExpectation struct {
	ExpectedStyle libricore.Style             `json:"expectedStyle"`
	ExpectedRule  string                      `json:"expectedRule"`
	Headings      []libritest.ExpectedHeading `json:"headings"`
}

func TestGoldenCorporaMeetF1Threshold(t *testing.T) {
	var totalTP, totalFP, totalFN int

	// 1. 磁盘公版书与历史回归黄金样本。
	goldenDir := filepath.Join("..", "testdata", "golden")
	diskSamples := []string{"classic_sanguo", "classic_pride", "regression_legacy"}
	for _, name := range diskSamples {
		t.Run("disk/"+name, func(t *testing.T) {
			txtPath := filepath.Join(goldenDir, name+".txt")
			jsonPath := filepath.Join(goldenDir, name+".golden.json")

			rawGolden, err := os.ReadFile(jsonPath)
			if err != nil {
				t.Fatalf("read golden %s: %v", jsonPath, err)
			}
			var want goldenExpectation
			if err := json.Unmarshal(rawGolden, &want, json.RejectUnknownMembers(true)); err != nil {
				t.Fatalf("unmarshal golden %s: %v", jsonPath, err)
			}

			doc, err := textio.Open(context.Background(), txtPath, textio.OpenOptions{CacheDir: t.TempDir()})
			if err != nil {
				t.Fatalf("open %s: %v", txtPath, err)
			}
			defer func() { _ = doc.Close() }()

			out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
			if err != nil {
				t.Fatalf("Recognize %s: %v", name, err)
			}
			libritest.AssertOutlineInvariants(t, doc, out)

			if out.Style != want.ExpectedStyle {
				saveActualArtifact(t, name, out)
				t.Errorf("%s style = %s, want %s", name, out.Style, want.ExpectedStyle)
			}
			if want.ExpectedRule != "" && out.Rule.Winner.RuleID != want.ExpectedRule {
				saveActualArtifact(t, name, out)
				t.Errorf("%s rule = %s, want %s", name, out.Rule.Winner.RuleID, want.ExpectedRule)
			}

			res := libritest.ComputeHeadingF1(out.Nodes, want.Headings)
			totalTP += res.TP
			totalFP += res.FP
			totalFN += res.FN
			if res.F1 < 0.98 {
				saveActualArtifact(t, name, out)
				t.Errorf("%s F1 = %.4f (P=%.4f R=%.4f TP=%d FP=%d FN=%d) < 0.98", name, res.F1, res.Precision, res.Recall, res.TP, res.FP, res.FN)
			}
		})
	}

	// 2. 确定性合成黄金语料（覆盖主流标题风格、多层结构、噪声注入）。
	synthCases := []struct {
		name string
		opt  libritest.BookOptions
	}{
		{name: "cn_chapter_with_noise", opt: libritest.BookOptions{Style: libritest.StyleCNChapter, Chapters: 24, Volumes: 3, IncludePreface: true, IncludeSpecial: true, InjectNoise: true}},
		{name: "cn_hui", opt: libritest.BookOptions{Style: libritest.StyleCNHui, Chapters: 20, IncludeSpecial: true, InjectNoise: true}},
		{name: "cn_episode", opt: libritest.BookOptions{Style: libritest.StyleCNEpisode, Chapters: 18, InjectNoise: true}},
		{name: "number_title", opt: libritest.BookOptions{Style: libritest.StyleNumberTitle, Chapters: 16, InjectNoise: true}},
		{name: "en_chapter_parts", opt: libritest.BookOptions{Style: libritest.StyleENChapter, Chapters: 16, Parts: 2, IncludeSpecial: true}},
		{name: "decorated", opt: libritest.BookOptions{Style: libritest.StyleDecorated, Chapters: 15, InjectNoise: true}},
		{name: "composite_vol_ch", opt: libritest.BookOptions{Style: libritest.StyleComposite, Chapters: 18, Volumes: 2, InjectNoise: true}},
	}
	for _, sc := range synthCases {
		t.Run("synth/"+sc.name, func(t *testing.T) {
			text, want := libritest.GenerateBook(sc.opt)
			doc := openDocFromString(t, text)
			out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
			if err != nil {
				t.Fatalf("Recognize %s: %v", sc.name, err)
			}
			libritest.AssertOutlineInvariants(t, doc, out)
			res := libritest.ComputeHeadingF1(out.Nodes, want)
			totalTP += res.TP
			totalFP += res.FP
			totalFN += res.FN
			if res.F1 < 0.98 {
				saveActualArtifact(t, sc.name, out)
				t.Errorf("%s F1 = %.4f (P=%.4f R=%.4f TP=%d FP=%d FN=%d, winner=%s) < 0.98",
					sc.name, res.F1, res.Precision, res.Recall, res.TP, res.FP, res.FN, out.Rule.Winner.RuleID)
			}
		})
	}

	overallPrec := float64(totalTP) / float64(totalTP+totalFP)
	overallRec := float64(totalTP) / float64(totalTP+totalFN)
	overallF1 := 2 * overallPrec * overallRec / (overallPrec + overallRec)
	t.Logf("Golden Corpus Aggregate: TP=%d FP=%d FN=%d Precision=%.4f Recall=%.4f F1=%.4f",
		totalTP, totalFP, totalFN, overallPrec, overallRec, overallF1)
	if overallF1 < 0.98 {
		t.Fatalf("aggregate F1 = %.4f < 0.98", overallF1)
	}
}

func saveActualArtifact(t *testing.T, name string, out libricore.Outline) {
	t.Helper()
	raw, err := json.Marshal(out)
	if err != nil {
		return
	}
	_ = os.WriteFile(filepath.Join(t.ArtifactDir(), name+".actual.json"), raw, 0o600)
}

func BenchmarkInspect10MB(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "10mb.txt")
	if err := os.WriteFile(path, []byte(libritest.GenerateLargeBook(10*1024*1024)), 0o600); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		doc, err := textio.Open(context.Background(), path, textio.OpenOptions{CacheDir: dir})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{}); err != nil {
			_ = doc.Close()
			b.Fatal(err)
		}
		_ = doc.Close()
	}
}

func BenchmarkRecognize10MB(b *testing.B) {
	dir := b.TempDir()
	path := filepath.Join(dir, "10mb.txt")
	if err := os.WriteFile(path, []byte(libritest.GenerateLargeBook(10*1024*1024)), 0o600); err != nil {
		b.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), path, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	b.ResetTimer()
	for b.Loop() {
		if _, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
