<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppInput from '@/components/base/AppInput.vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { t } from '@/lib/i18n'
import type { CleanRuleSpec } from '@/types/recipe'
import type { BuiltinCleanDef } from '@/types/workbench'

const PARAM_RULE_IDS = new Set([
  'builtin:blank-lines',
  'builtin:indent',
  'builtin:unwrap',
  'builtin:punct-width',
  'builtin:ad-lines',
  'builtin:mojibake-scan',
])

const props = withDefaults(
  defineProps<{
    def: BuiltinCleanDef
    rule?: CleanRuleSpec
    hits?: number
    disabled?: boolean
  }>(),
  {
    rule: undefined,
    hits: 0,
    disabled: false,
  },
)

const emit = defineEmits<{
  toggle: [enabled: boolean]
  'update-param': [key: string, value: unknown]
  'jump-hit': []
}>()

const enabled = computed(() => props.rule?.enabled ?? props.def.defaultEnabled)
const hasSubParams = computed(() => enabled.value && PARAM_RULE_IDS.has(props.def.id))

const indentOptions = computed<SelectOption[]>(() => [
  { value: 'keep', label: t('steps.clean.indentKeep') },
  { value: 'strip', label: t('steps.clean.indentStrip') },
  { value: 'fullwidth2', label: t('steps.clean.indentTwoSpaces') },
  { value: 'spaces4', label: t('steps.clean.indentFourSpaces') },
])

const punctOptions = computed<SelectOption[]>(() => [
  { value: 'cjk-only', label: t('steps.clean.punctCjkOnly') },
  { value: 'all', label: t('steps.clean.punctAll') },
])

const formatKeywords = (raw: unknown): string =>
  Array.isArray(raw) ? raw.map(String).join(', ') : ''

const parseKeywords = (raw: string): string[] =>
  raw
    .split(/[,，\n]/)
    .map((item) => item.trim())
    .filter(Boolean)

const adKeywordsDraft = ref(formatKeywords(props.rule?.params?.keywords))

watch(
  () => props.rule?.params?.keywords,
  (next) => {
    const incoming = Array.isArray(next) ? next.map(String) : []
    const current = parseKeywords(adKeywordsDraft.value)
    if (
      incoming.length === current.length &&
      incoming.every((item, idx) => item === current[idx])
    ) {
      return
    }
    adKeywordsDraft.value = incoming.join(', ')
  },
)

const handleAdKeywords = (raw: string | number) => {
  const text = String(raw)
  adKeywordsDraft.value = text
  const list = parseKeywords(text)
  emit('update-param', 'keywords', list.length > 0 ? list : undefined)
}

const emitBoundedNumber = (key: string, val: number | undefined, min: number, max: number) => {
  if (typeof val !== 'number' || !Number.isFinite(val)) return
  emit('update-param', key, Math.min(max, Math.max(min, val)))
}
</script>

<template>
  <OptionRow :label="t(def.nameKey)" :disabled="disabled" compact>
    <template v-if="def.detectOnly" #badge>
      <StatusBadge tone="info" variant="outline">
        {{ t('steps.clean.detectOnlyBadge') }}
      </StatusBadge>
    </template>

    <template v-if="hits > 0" #meta>
      <StatusBadge
        as="button"
        tone="brand"
        variant="soft"
        :aria-label="t('steps.clean.jumpHitAria')"
        class="tabular-nums"
        @click="emit('jump-hit')"
      >
        {{ t('steps.clean.hitsCount', { count: String(hits) }) }}
      </StatusBadge>
    </template>

    <AppSwitch
      size="sm"
      :disabled="disabled"
      :model-value="enabled"
      :aria-label="t(def.nameKey)"
      @update:model-value="emit('toggle', $event)"
    />

    <template v-if="hasSubParams" #sub>
      <div
        v-if="def.id === 'builtin:blank-lines'"
        class="flex items-center justify-between gap-2 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramBlankMax') }}</span>
        <AppNumberField
          size="xs"
          class="w-24"
          :min="0"
          :max="2"
          :step="1"
          :disabled="disabled"
          :aria-label="t('steps.clean.paramBlankMax')"
          :decrement-label="t('common.decrease')"
          :increment-label="t('common.increase')"
          :model-value="Number(rule?.params?.max ?? 1)"
          @update:model-value="emitBoundedNumber('max', $event, 0, 2)"
        />
      </div>

      <div
        v-else-if="def.id === 'builtin:indent'"
        class="flex items-center justify-between gap-2 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramIndentMode') }}</span>
        <SelectField
          size="sm"
          class="w-36"
          :disabled="disabled"
          :options="indentOptions"
          :model-value="String(rule?.params?.mode ?? 'keep')"
          @update:model-value="emit('update-param', 'mode', $event)"
        />
      </div>

      <div
        v-else-if="def.id === 'builtin:unwrap'"
        class="flex items-center justify-between gap-2 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramUnwrapFactor') }}</span>
        <AppNumberField
          size="xs"
          class="w-26"
          :min="0.2"
          :max="0.8"
          :step="0.05"
          :format-options="{ minimumFractionDigits: 2, maximumFractionDigits: 2 }"
          :disabled="disabled"
          :aria-label="t('steps.clean.paramUnwrapFactor')"
          :decrement-label="t('common.decrease')"
          :increment-label="t('common.increase')"
          :model-value="Number(rule?.params?.factor ?? 0.4)"
          @update:model-value="emitBoundedNumber('factor', $event, 0.2, 0.8)"
        />
      </div>

      <div
        v-else-if="def.id === 'builtin:punct-width'"
        class="flex items-center justify-between gap-2 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramPunctScope') }}</span>
        <SelectField
          size="sm"
          class="w-36"
          :disabled="disabled"
          :options="punctOptions"
          :model-value="String(rule?.params?.scope ?? 'cjk-only')"
          @update:model-value="emit('update-param', 'scope', $event)"
        />
      </div>

      <div
        v-else-if="def.id === 'builtin:ad-lines'"
        class="space-y-1.5 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramAdKeywords') }}</span>
        <AppInput
          size="sm"
          :disabled="disabled"
          :placeholder="t('steps.clean.adKeywordsPlaceholder')"
          :model-value="adKeywordsDraft"
          @update:model-value="handleAdKeywords"
        />
      </div>

      <div
        v-else-if="def.id === 'builtin:mojibake-scan'"
        class="flex items-center justify-between gap-2 text-caption text-muted-foreground"
      >
        <span>{{ t('steps.clean.paramMojibakeThreshold') }}</span>
        <AppNumberField
          size="xs"
          class="w-24"
          :min="1"
          :max="20"
          :step="1"
          :disabled="disabled"
          :aria-label="t('steps.clean.paramMojibakeThreshold')"
          :decrement-label="t('common.decrease')"
          :increment-label="t('common.increase')"
          :model-value="Number(rule?.params?.threshold ?? 4)"
          @update:model-value="emitBoundedNumber('threshold', $event, 1, 20)"
        />
      </div>
    </template>
  </OptionRow>
</template>
