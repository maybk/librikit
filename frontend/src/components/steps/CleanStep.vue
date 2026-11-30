<script setup lang="ts">
import { computed, ref } from 'vue'
import { Loader2, Plus, Sparkles } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import CleanBuiltinRuleRow from '@/components/steps/CleanBuiltinRuleRow.vue'
import CleanUserRuleRow from '@/components/steps/CleanUserRuleRow.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { buildCleanRulesFromDefs } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { CleanRuleSpec, CleanSpec } from '@/types/recipe'
import type { BookCleanReport, BookCleanRuleHit, BuiltinCleanDef } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    modelValue: CleanSpec
    builtinDefs: readonly BuiltinCleanDef[]
    cleansets?: readonly PresetItem[]
    report?: BookCleanReport | null
    cleanAppliedCount?: number
    showApplyAction?: boolean
    applying?: boolean
    showPresetPicker?: boolean
    disabled?: boolean
  }>(),
  {
    cleansets: () => [],
    report: null,
    cleanAppliedCount: 0,
    showApplyAction: false,
    applying: false,
    showPresetPicker: true,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: CleanSpec]
  change: [value: CleanSpec]
  'jump-hit': [payload: { chapterId: string; line: number }]
  'apply-clean': []
}>()

const hitCursors = ref<Record<string, number>>({})
const applyConfirmOpen = ref(false)

const effectiveRules = computed<CleanRuleSpec[]>(() => {
  if (props.modelValue.rules && props.modelValue.rules.length > 0) return props.modelValue.rules
  if (props.modelValue.set) {
    const preset = props.cleansets.find((c) => c.id === props.modelValue.set)
    if (preset?.rules) return preset.rules
  }
  return buildCleanRulesFromDefs(props.builtinDefs)
})

const builtinRuleMap = computed(() => {
  const map = new Map<string, CleanRuleSpec>()
  for (const r of effectiveRules.value) {
    if (r.ref) map.set(r.ref, r)
  }
  return map
})

const userRules = computed(() => effectiveRules.value.filter((r) => !r.ref))

const reportByRule = computed(() => {
  const map = new Map<string, { hits: number; firstHits?: BookCleanRuleHit[] }>()
  for (const r of props.report?.rules ?? []) {
    map.set(r.ruleId, { hits: r.hits, firstHits: r.firstHits })
  }
  return map
})

const cleansetOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('steps.clean.customInline') },
  ...props.cleansets.map((item) => ({ value: item.id, label: getPresetDisplayName(item) })),
])

let pendingClean: CleanSpec | null = null
const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
  if (pendingClean) {
    emit('change', pendingClean)
    pendingClean = null
  }
}, 200)

const updateRules = (nextRules: CleanRuleSpec[], debounced = false) => {
  const next: CleanSpec = { set: undefined, rules: nextRules }
  emit('update:modelValue', next)
  if (debounced) {
    pendingClean = next
    triggerDebounced()
  } else {
    cancelDebounced()
    pendingClean = null
    emit('change', next)
  }
}

const handlePresetChange = (setId: string) => {
  const preset = props.cleansets.find((c) => c.id === setId)
  const next: CleanSpec = preset?.rules
    ? { set: setId, rules: preset.rules.map((r) => ({ ...r })) }
    : { set: undefined, rules: effectiveRules.value.map((r) => ({ ...r })) }
  cancelDebounced()
  pendingClean = null
  emit('update:modelValue', next)
  emit('change', next)
}

const toggleBuiltin = (def: BuiltinCleanDef, enabled: boolean) => {
  const current = effectiveRules.value.map((r) => ({ ...r }))
  const idx = current.findIndex((r) => r.ref === def.id)
  if (idx >= 0) {
    current[idx] = { ...current[idx]!, enabled }
  } else {
    current.push({
      ref: def.id,
      enabled,
      params: def.defaultParams ? { ...def.defaultParams } : undefined,
    })
  }
  updateRules(current)
}

const DEBOUNCED_PARAM_KEYS = new Set(['keywords', 'max', 'factor', 'threshold'])

const updateBuiltinParam = (defId: string, key: string, value: unknown) => {
  const current = effectiveRules.value.map((r) => ({ ...r }))
  const idx = current.findIndex((r) => r.ref === defId)
  if (idx >= 0) {
    const nextParams = { ...current[idx]!.params }
    if (value === undefined) {
      delete nextParams[key]
    } else {
      nextParams[key] = value
    }
    current[idx] = { ...current[idx]!, params: nextParams }
  }
  updateRules(current, DEBOUNCED_PARAM_KEYS.has(key))
}

const addUserRule = () => {
  updateRules([
    ...effectiveRules.value,
    {
      id: `user-clean-${Date.now()}`,
      kind: 'replace',
      enabled: true,
      pattern: '',
      replacement: '',
    },
  ])
}

const updateUserRule = (id: string, patch: Partial<CleanRuleSpec>) => {
  const isTextEdit =
    'pattern' in patch || 'replacement' in patch || 'start' in patch || 'end' in patch
  updateRules(
    effectiveRules.value.map((r) => (r.id === id ? { ...r, ...patch } : r)),
    isTextEdit,
  )
}

const removeUserRule = (id: string) => {
  updateRules(effectiveRules.value.filter((r) => r.id !== id))
}

const handleJumpHit = (ruleId: string) => {
  const hits = reportByRule.value.get(ruleId)?.firstHits
  if (!hits || hits.length === 0) return
  const cursor = hitCursors.value[ruleId] ?? 0
  const hit = hits[cursor % hits.length]!
  hitCursors.value = { ...hitCursors.value, [ruleId]: (cursor + 1) % hits.length }
  emit('jump-hit', { chapterId: hit.chapterId, line: hit.line })
}

const handleConfirmApply = () => {
  applyConfirmOpen.value = false
  emit('apply-clean')
}
</script>

<template>
  <div class="space-y-4">
    <PanelSection
      v-if="showPresetPicker && cleansets.length > 0"
      :title="t('steps.clean.presetLabel')"
    >
      <SelectField
        :model-value="modelValue.set ?? ''"
        :options="cleansetOptions"
        :disabled="disabled"
        size="sm"
        class="w-full"
        test-id="clean-preset-select"
        @update:model-value="handlePresetChange"
      />
    </PanelSection>

    <div v-if="showApplyAction" class="space-y-2 rounded-lg border border-border bg-card p-3">
      <div
        class="flex flex-wrap items-center justify-between gap-2 text-micro text-muted-foreground tabular-nums"
      >
        <span v-if="report?.changed">
          {{ t('steps.clean.previewSummary', { count: formatCount(report.changedChapters) }) }}
        </span>
        <span v-else>{{ t('workbench.notices.cleanNoChanges') }}</span>
        <span v-if="cleanAppliedCount > 0" class="text-tone-info-fg">
          {{ t('steps.clean.appliedSummary', { count: String(cleanAppliedCount) }) }}
        </span>
      </div>
      <AppButton
        type="button"
        size="sm"
        variant="secondary"
        class="w-full"
        data-testid="clean-apply-btn"
        :disabled="disabled || applying || !report?.changed"
        @click="applyConfirmOpen = true"
      >
        <Loader2 v-if="applying" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <Sparkles v-else class="size-3.5" aria-hidden="true" />
        <span>
          {{ applying ? t('steps.clean.applyingBtn') : t('steps.clean.applyToBookBtn') }}
        </span>
      </AppButton>
    </div>

    <PanelSection :title="t('steps.clean.builtinRulesLabel')">
      <OptionGroup>
        <CleanBuiltinRuleRow
          v-for="def in builtinDefs"
          :key="def.id"
          :def="def"
          :rule="builtinRuleMap.get(def.id)"
          :hits="reportByRule.get(def.id)?.hits ?? 0"
          :disabled="disabled"
          @toggle="toggleBuiltin(def, $event)"
          @update-param="(key, value) => updateBuiltinParam(def.id, key, value)"
          @jump-hit="handleJumpHit(def.id)"
        />
      </OptionGroup>
    </PanelSection>

    <PanelSection :title="t('steps.clean.customRulesLabel')">
      <div v-if="userRules.length > 0" class="space-y-2">
        <CleanUserRuleRow
          v-for="rule in userRules"
          :key="rule.id"
          :rule="rule"
          :disabled="disabled"
          @update="updateUserRule(rule.id!, $event)"
          @remove="removeUserRule(rule.id!)"
        />
      </div>

      <AppButton
        type="button"
        variant="outline"
        size="sm"
        :disabled="disabled"
        class="w-full"
        data-testid="clean-add-user-rule"
        @click="addUserRule"
      >
        <Plus class="size-3.5" aria-hidden="true" />
        <span>{{ t('steps.clean.addUserRuleBtn') }}</span>
      </AppButton>
    </PanelSection>

    <ConfirmDialog
      v-if="showApplyAction"
      v-model:open="applyConfirmOpen"
      :title="t('steps.clean.applyConfirmTitle')"
      :description="
        t('steps.clean.applyConfirmDesc', { count: formatCount(report?.changedChapters ?? 0) })
      "
      :confirm-text="t('steps.clean.applyConfirmBtn')"
      variant="default"
      confirm-test-id="clean-apply-confirm-btn"
      @confirm="handleConfirmApply"
    />
  </div>
</template>
