<script setup lang="ts">
import { computed } from 'vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { t } from '@/lib/i18n'
import { formatPercent } from '@/presentation/format'
import { getRuleDisplayName, type RuleDisplayRef } from '@/presentation/task'
import type { RuleSummary } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    ruleSummary: RuleSummary
    availableRules?: readonly RuleDisplayRef[]
  }>(),
  { availableRules: () => [] },
)

const scoreDimensions = computed(() => {
  const winner = props.ruleSummary.winner
  if (!winner.ruleId) return []
  return [
    { key: 'continuity', label: t('steps.recognition.scoreContinuity'), value: winner.continuity },
    { key: 'uniformity', label: t('steps.recognition.scoreUniformity'), value: winner.uniformity },
    { key: 'count', label: t('steps.recognition.scoreCount'), value: winner.count },
    { key: 'coherence', label: t('steps.recognition.scoreCoherence'), value: winner.coherence },
    { key: 'coverage', label: t('steps.recognition.scoreCoverage'), value: winner.coverage },
  ]
})
</script>

<template>
  <PanelSection :title="t('steps.recognition.winnerLabel')">
    <template #actions>
      <StatusBadge tone="brand" variant="soft" mono>
        {{ formatPercent(ruleSummary.winner.total) }}
      </StatusBadge>
    </template>

    <OptionGroup data-testid="recognition-score-card">
      <div class="space-y-2.5 p-3">
        <div class="truncate text-control font-semibold text-foreground">
          {{ getRuleDisplayName(ruleSummary.winner.ruleId, availableRules) }}
        </div>

        <div class="space-y-1.5">
          <div
            v-for="dim in scoreDimensions"
            :key="dim.key"
            class="grid grid-cols-[4.5rem_1fr_2.5rem] items-center gap-2 text-micro"
          >
            <span class="truncate text-muted-foreground">{{ dim.label }}</span>
            <div class="h-1 overflow-hidden rounded-full bg-muted">
              <div
                class="h-full rounded-full bg-tone-brand-solid transition-[width] duration-200"
                :style="{ width: `${Math.round(Math.min(1, Math.max(0, dim.value)) * 100)}%` }"
              />
            </div>
            <span class="text-right font-mono text-muted-foreground tabular-nums">
              {{ formatPercent(dim.value) }}
            </span>
          </div>
        </div>
      </div>

      <div
        v-if="ruleSummary.runnerUp?.ruleId"
        class="flex items-center justify-between gap-2 bg-surface-2/45 px-3 py-2 text-micro text-muted-foreground"
      >
        <span class="truncate">
          {{ t('steps.recognition.runnerUpLabel') }} ·
          {{ getRuleDisplayName(ruleSummary.runnerUp.ruleId, availableRules) }}
        </span>
        <span class="shrink-0 font-mono tabular-nums">
          {{ formatPercent(ruleSummary.runnerUp.total) }}
        </span>
      </div>
    </OptionGroup>
  </PanelSection>
</template>
