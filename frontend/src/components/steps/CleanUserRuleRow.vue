<script setup lang="ts">
import { computed } from 'vue'
import { CaseSensitive, Regex, Trash2 } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'
import { t } from '@/lib/i18n'
import type { CleanRuleKind, CleanRuleSpec } from '@/types/recipe'

const props = withDefaults(
  defineProps<{
    rule: CleanRuleSpec
    disabled?: boolean
  }>(),
  { disabled: false },
)

const emit = defineEmits<{
  update: [patch: Partial<CleanRuleSpec>]
  remove: []
}>()

const kindOptions = computed<SelectOption[]>(() => [
  { value: 'replace', label: t('steps.clean.userRuleKindReplace') },
  { value: 'delete-line', label: t('steps.clean.userRuleKindDeleteLine') },
  { value: 'delete-block', label: t('steps.clean.userRuleKindDeleteBlock') },
])
</script>

<template>
  <OptionGroup :divided="false" class="space-y-2 p-2.5">
    <div class="flex items-center gap-2">
      <SelectField
        size="sm"
        class="w-28"
        :disabled="disabled"
        :options="kindOptions"
        :model-value="props.rule.kind ?? 'replace'"
        @update:model-value="emit('update', { kind: $event as CleanRuleKind })"
      />
      <span class="flex-1" />
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :model-value="props.rule.enabled"
        :aria-label="t('common.enable')"
        @update:model-value="emit('update', { enabled: $event })"
      />
      <AppButton
        size="icon-xs"
        variant="ghost"
        :disabled="disabled"
        :aria-label="t('common.delete')"
        @click="emit('remove')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <template v-if="(props.rule.kind ?? 'replace') === 'delete-block'">
      <div class="relative flex items-center">
        <AppInput
          size="sm"
          mono
          class="pr-15"
          :disabled="disabled"
          :placeholder="t('steps.clean.startPlaceholder')"
          :model-value="props.rule.start ?? ''"
          @update:model-value="emit('update', { start: String($event) })"
        />
        <div class="absolute right-1 flex items-center gap-0.5">
          <ToggleChip
            :model-value="Boolean(props.rule.regex)"
            :label="t('steps.clean.regexToggle')"
            :disabled="disabled"
            @update:model-value="emit('update', { regex: $event })"
          >
            <Regex class="size-3.5" aria-hidden="true" />
          </ToggleChip>
          <ToggleChip
            :model-value="Boolean(props.rule.caseSensitive)"
            :label="t('steps.clean.caseSensitiveToggle')"
            :disabled="disabled"
            @update:model-value="emit('update', { caseSensitive: $event })"
          >
            <CaseSensitive class="size-3.5" aria-hidden="true" />
          </ToggleChip>
        </div>
      </div>

      <AppInput
        size="sm"
        mono
        :disabled="disabled"
        :placeholder="t('steps.clean.endPlaceholder')"
        :model-value="props.rule.end ?? ''"
        @update:model-value="emit('update', { end: String($event) })"
      />

      <div class="flex items-center">
        <ToggleChip
          variant="chip"
          :model-value="Boolean(props.rule.untilHeading)"
          :label="t('steps.clean.untilHeadingToggle')"
          :disabled="disabled"
          @update:model-value="emit('update', { untilHeading: $event })"
        />
      </div>
    </template>

    <template v-else>
      <div class="relative flex items-center">
        <AppInput
          size="sm"
          mono
          class="pr-15"
          :disabled="disabled"
          :placeholder="t('steps.clean.patternPlaceholder')"
          :model-value="props.rule.pattern ?? ''"
          @update:model-value="emit('update', { pattern: String($event) })"
        />
        <div class="absolute right-1 flex items-center gap-0.5">
          <ToggleChip
            :model-value="Boolean(props.rule.regex)"
            :label="t('steps.clean.regexToggle')"
            :disabled="disabled"
            @update:model-value="emit('update', { regex: $event })"
          >
            <Regex class="size-3.5" aria-hidden="true" />
          </ToggleChip>
          <ToggleChip
            :model-value="Boolean(props.rule.caseSensitive)"
            :label="t('steps.clean.caseSensitiveToggle')"
            :disabled="disabled"
            @update:model-value="emit('update', { caseSensitive: $event })"
          >
            <CaseSensitive class="size-3.5" aria-hidden="true" />
          </ToggleChip>
        </div>
      </div>

      <AppInput
        v-if="(props.rule.kind ?? 'replace') === 'replace'"
        size="sm"
        mono
        :disabled="disabled"
        :placeholder="t('steps.clean.replacementPlaceholder')"
        :model-value="props.rule.replacement ?? ''"
        @update:model-value="emit('update', { replacement: String($event) })"
      />
    </template>
  </OptionGroup>
</template>
