package preset

import (
	"strings"

	"librikit/internal/apperr"
	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/naming"
	"librikit/libricore/outline"
)

func kindDirName(kind string) string {
	switch kind {
	case KindRule:
		return "rules"
	case KindCleanSet:
		return "cleansets"
	case KindNaming:
		return "naming"
	default:
		return "recipes"
	}
}

func isValidKind(kind string) bool {
	return kind == KindRule || kind == KindCleanSet || kind == KindNaming || kind == KindRecipe
}

func builtinContentModified(base, incoming Item) bool {
	if incoming.Pattern != "" && incoming.Pattern != base.Pattern {
		return true
	}
	if incoming.Template != "" && incoming.Template != base.Template {
		return true
	}
	if incoming.Syntax != "" && incoming.Syntax != base.Syntax {
		return true
	}
	if incoming.Level != "" && incoming.Level != base.Level {
		return true
	}
	if len(incoming.Rules) > 0 && base.Kind == KindCleanSet {
		return true
	}
	return false
}

// validateItem 在保存或导入预设前执行严格结构与自检（规则示例自检、命名示例渲染、正则编译）。
func validateItem(item Item) error {
	switch item.Kind {
	case KindRule:
		if item.Syntax != libricore.RuleSyntaxTemplate && item.Syntax != libricore.RuleSyntaxRegex {
			return apperr.New(apperr.CodePresetInvalid, "rule syntax must be template or regex")
		}
		if strings.TrimSpace(item.Pattern) == "" {
			return apperr.New(apperr.CodePresetInvalid, "rule pattern is empty")
		}
		cr, err := outline.CompileRuleDef(item.ToRuleDef())
		if err != nil {
			return err
		}
		if strings.TrimSpace(item.Example) != "" {
			matched, mErr := cr.Regex.MatchString(strings.TrimSpace(item.Example))
			if mErr != nil {
				return apperr.Wrap(apperr.CodeRuleTimeout, "rule example check timed out", mErr)
			}
			if !matched {
				return apperr.New(apperr.CodePresetInvalid, "rule pattern does not match its example")
			}
		}
		return nil

	case KindCleanSet:
		if len(item.Rules) > MaxRulesPerCleanSet {
			return apperr.New(apperr.CodePresetInvalid, "cleanset exceeds 200 rules limit")
		}
		for _, r := range item.Rules {
			if r.Ref == "" && r.Regex {
				for _, pat := range []string{r.Pattern, r.Start, r.End} {
					if pat != "" {
						if _, err := clean.CompileRegex(pat, r.CaseSensitive); err != nil {
							return err
						}
					}
				}
			}
		}
		return nil

	case KindNaming:
		if _, err := naming.ValidateTemplate(item.Template); err != nil {
			return err
		}
		return nil

	case KindRecipe:
		return item.ToRecipe().Validate()

	default:
		return apperr.New(apperr.CodePresetInvalid, "unsupported preset kind")
	}
}
