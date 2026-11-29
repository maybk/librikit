import * as v from 'valibot'
import type { Recipe, RecognitionSpec } from '@/types/recipe'

const CustomRuleSchema = v.object({
  syntax: v.picklist(['template', 'regex']),
  pattern: v.pipe(v.string(), v.trim(), v.minLength(1), v.maxLength(2048)),
})

const SplitSchema = v.object({
  mode: v.picklist(['none', 'size', 'smart', 'per_chapter', 'every_n']),
  maxBytes: v.optional(v.pipe(v.number(), v.minValue(1024))),
  n: v.optional(v.pipe(v.number(), v.integer(), v.minValue(1), v.maxValue(10000))),
})

export const MAX_FILTER_CONDITIONS = 32
const MAX_FILTER_KEYWORD_RUNES = 256

const FilterConditionSchema = v.object({
  match: v.picklist(['contains', 'not_contains']),
  scope: v.picklist(['title', 'body', 'all']),
  keyword: v.pipe(v.string(), v.trim(), v.minLength(1)),
})

export type RecognitionValidationIssue = 'manualRecognitionEmpty' | 'invalidCustomRule'

export type RecipeValidationIssue =
  | RecognitionValidationIssue
  | 'invalidSplitSize'
  | 'invalidSplitEveryN'
  | 'emptyFilterKeyword'
  | 'filterKeywordTooLong'
  | 'tooManyFilterConditions'
  | 'missingCustomOutputDir'

export function validateRecognitionSpec(spec: RecognitionSpec): RecognitionValidationIssue | null {
  if (spec.custom && !v.safeParse(CustomRuleSchema, spec.custom).success) {
    return 'invalidCustomRule'
  }
  if (spec.mode === 'manual') {
    const hasRules = Boolean(spec.rules && spec.rules.length > 0)
    if (!hasRules && !spec.custom) {
      return 'manualRecognitionEmpty'
    }
  }
  return null
}

export function validateRecipeDraft(recipe: Recipe): RecipeValidationIssue | null {
  const recognitionIssue = validateRecognitionSpec(recipe.recognition)
  if (recognitionIssue) {
    return recognitionIssue
  }
  if (recipe.split.mode === 'size' || recipe.split.mode === 'smart') {
    if (!v.safeParse(SplitSchema, recipe.split).success || (recipe.split.maxBytes ?? 0) < 1024) {
      return 'invalidSplitSize'
    }
  }
  if (recipe.split.mode === 'every_n') {
    const n = recipe.split.n ?? 0
    if (!Number.isInteger(n) || n < 1 || n > 10000) {
      return 'invalidSplitEveryN'
    }
  }
  if (recipe.filter && recipe.filter.conditions.length > 0) {
    if (recipe.filter.conditions.length > MAX_FILTER_CONDITIONS) {
      return 'tooManyFilterConditions'
    }
    for (const cond of recipe.filter.conditions) {
      if (!v.safeParse(FilterConditionSchema, cond).success) {
        return 'emptyFilterKeyword'
      }
      if (Array.from(cond.keyword.trim()).length > MAX_FILTER_KEYWORD_RUNES) {
        return 'filterKeywordTooLong'
      }
    }
  }
  if (recipe.output.location.mode === 'custom' && !recipe.output.location.path?.trim()) {
    return 'missingCustomOutputDir'
  }
  return null
}
