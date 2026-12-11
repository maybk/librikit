package diagnose

import (
	"strings"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/outline"
)

func scoreCandidateLine(
	lineNo int,
	cleaned string,
	prevBlank bool,
	rules []*outline.CompiledRule,
	gap *gapProbeTarget,
) (hit scoredCandidate, deferred bool, ok bool) {
	ord, _, hasOrd := outline.ExtractOrdinalRange(cleaned)
	var ordPtr *int
	if hasOrd {
		v := ord
		ordPtr = &v
	}
	inGap := gap != nil && hasOrd && ord >= gap.minOrd && ord <= gap.maxOrd
	displayTitle := outline.CleanDisplayTitle(cleaned)

	for _, r := range rules {
		if r.MatchLine(cleaned) {
			score := 0.88
			needSeqCheck := false
			if r.Strong {
				score = 0.94
			} else if r.RequiresOrderedSeq {
				if !prevBlank && !inGap {
					needSeqCheck = true
					score = 0.84
				} else {
					score = 0.78
				}
			}
			if inGap {
				score = 0.99
				needSeqCheck = false
			}
			lvl := r.Level
			if !lvl.Valid() {
				lvl = libricore.LevelChapter
			}
			return scoredCandidate{
				cand: libricore.DiagnosticCandidate{
					Line:    lineNo,
					Text:    truncateRunes(cleaned, maxCandidatePreviewRunes),
					RuleID:  r.ID,
					Ordinal: ordPtr,
				},
				splitTitle: displayTitle,
				level:      lvl,
				score:      score,
			}, needSeqCheck, true
		}
	}

	// 放宽强规则兜底：缺口内全放开；无缺口时对无句末标点、无引号前缀的短标题同样启用，避免无跳号超大章漏查。
	// 严格排除 IsSpecial（如序/前言/尾声），避免 ^.{0,4} 放宽前缀把普通中文短语误报为漏切章节。
	allowRelaxed := inGap
	if !allowRelaxed && utf8.RuneCountInString(cleaned) <= 40 && !strings.HasPrefix(cleaned, "“") && !strings.HasPrefix(cleaned, "\"") && !strings.HasPrefix(cleaned, "「") {
		lastRune, _ := utf8.DecodeLastRuneInString(cleaned)
		commas := strings.Count(cleaned, "，") + strings.Count(cleaned, ",")
		allowRelaxed = !outline.IsSentenceEndPunct(lastRune) && commas <= 1
	}
	if allowRelaxed {
		for _, r := range rules {
			if !r.Strong || r.IsSpecial || (r.Level != libricore.LevelChapter && r.Level != libricore.LevelSection) {
				continue
			}
			if r.MatchRelaxedLine(cleaned) {
				score := 0.83
				if inGap {
					score = 0.95
				}
				return scoredCandidate{
					cand: libricore.DiagnosticCandidate{
						Line:    lineNo,
						Text:    truncateRunes(cleaned, maxCandidatePreviewRunes),
						RuleID:  r.ID + "#relaxed",
						Ordinal: ordPtr,
					},
					splitTitle: displayTitle,
					level:      r.Level,
					score:      score,
				}, false, true
			}
		}
	}

	return scoredCandidate{}, false, false
}

// extractLocalOrderedSequence 从章内同一序号规则的候选中提取单调递增且有行距保护的有效子序列（有界保护）。
func extractLocalOrderedSequence(hits []scoredCandidate) []scoredCandidate {
	if len(hits) < 2 {
		return nil
	}
	if len(hits) > maxLocalSeqCandidates {
		hits = hits[:maxLocalSeqCandidates]
	}
	var best []scoredCandidate
	for i := range hits {
		if hits[i].cand.Ordinal == nil {
			continue
		}
		seq := []scoredCandidate{hits[i]}
		lastOrd := *hits[i].cand.Ordinal
		lastLine := hits[i].cand.Line
		for j := i + 1; j < len(hits); j++ {
			if hits[j].cand.Ordinal == nil {
				continue
			}
			ord := *hits[j].cand.Ordinal
			if ord <= lastOrd || ord-lastOrd > 5 || hits[j].cand.Line-lastLine < 5 {
				continue
			}
			seq = append(seq, hits[j])
			lastOrd = ord
			lastLine = hits[j].cand.Line
		}
		if len(seq) > len(best) {
			best = seq
		}
	}
	if len(best) < 2 {
		return nil
	}
	return best
}

func looksLikeIsolatedHeading(cleaned string) bool {
	n := utf8.RuneCountInString(cleaned)
	if n < 2 || n > 24 {
		return false
	}
	if strings.ContainsAny(cleaned, "，,。！？!?；;“”\"「」『』") {
		return false
	}
	hasWord := false
	for _, r := range cleaned {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || r >= 0x4E00 {
			hasWord = true
			break
		}
	}
	return hasWord
}

func filterSpacedLayoutCandidates(hits []scoredCandidate) []scoredCandidate {
	var spaced []scoredCandidate
	lastLine := -100
	for _, h := range hits {
		if h.cand.Line-lastLine < 15 {
			continue
		}
		spaced = append(spaced, h)
		lastLine = h.cand.Line
	}
	if len(spaced) < 2 {
		return nil
	}
	return spaced
}

func truncateRunes(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}
