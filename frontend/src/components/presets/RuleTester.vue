<script setup lang="ts">
import { ref, watch } from 'vue'
import AppTextarea from '@/components/base/AppTextarea.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { t } from '@/lib/i18n'
import { errorMessage } from '@/presentation/error'
import type { PresetItem, RuleMatchHit } from '@/types/preset'

const props = defineProps<{
  item: PresetItem
  runTest: (item: PresetItem, sampleText: string) => Promise<RuleMatchHit[]>
}>()

const sampleText = ref(props.item.example ? `${props.item.example}\nSample body paragraph.` : '')
const hits = ref<RuleMatchHit[]>([])
const testError = ref('')

const executeTest = async () => {
  if (!props.item.pattern?.trim() || !sampleText.value.trim()) {
    hits.value = []
    testError.value = ''
    return
  }
  try {
    hits.value = await props.runTest(props.item, sampleText.value)
    testError.value = ''
  } catch (err) {
    hits.value = []
    testError.value = errorMessage(err)
  }
}

const { trigger } = useDebouncedRecompute(executeTest, 220)

watch(
  () => [
    props.item.id,
    props.item.syntax,
    props.item.pattern,
    props.item.ignoreCase,
    sampleText.value,
  ],
  () => trigger(),
  { immediate: true },
)
</script>

<template>
  <PanelSection :title="t('presets.ruleEditor.testerTitle')" data-testid="rule-tester">
    <template #actions>
      <StatusBadge
        :tone="hits.length > 0 ? 'success' : 'neutral'"
        variant="soft"
        class="tabular-nums"
      >
        {{ t('presets.ruleEditor.testerHits', { count: String(hits.length) }) }}
      </StatusBadge>
    </template>

    <OptionGroup :divided="false" class="space-y-2.5 p-3">
      <AppTextarea
        v-model="sampleText"
        rows="4"
        mono
        data-testid="rule-tester-input"
        :placeholder="t('presets.ruleEditor.testerPlaceholder')"
      />

      <InlineAlert v-if="testError" tone="danger" :message="testError" />

      <div
        v-else-if="hits.length === 0 && sampleText.trim()"
        class="text-micro text-muted-foreground"
      >
        {{ t('presets.ruleEditor.testerNoHits') }}
      </div>

      <OptionGroup v-else-if="hits.length > 0" inset class="max-h-40 overflow-y-auto">
        <div
          v-for="hit in hits"
          :key="`${hit.line}-${hit.raw}`"
          class="flex items-center justify-between gap-2 px-2.5 py-1.5 text-caption"
        >
          <div class="flex min-w-0 items-center gap-2">
            <span class="shrink-0 font-mono text-micro text-muted-foreground tabular-nums">
              {{ t('presets.ruleEditor.testerLine', { line: String(hit.line + 1) }) }}
            </span>
            <span class="truncate font-mono text-foreground">{{ hit.display }}</span>
          </div>
          <StatusBadge
            v-if="hit.ordinal !== null && hit.ordinal !== undefined"
            tone="brand"
            variant="soft"
            class="tabular-nums"
          >
            {{ t('presets.ruleEditor.testerOrdinal', { ordinal: String(hit.ordinal) }) }}
          </StatusBadge>
        </div>
      </OptionGroup>
    </OptionGroup>
  </PanelSection>
</template>
