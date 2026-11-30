<script setup lang="ts">
import { computed } from 'vue'
import { CornerLeftUp, EyeOff, X } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { collectSuspiciousChapterIds, groupDiagnostics } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import {
  diagnosticSeverityTone,
  formatDiagnosticCodeTitle,
  formatDiagnosticDetail,
} from '@/presentation/diagnostics'
import type { Diagnostic } from '@/types/workbench'

const props = defineProps<{
  diagnostics: readonly Diagnostic[]
  ignoredCodes: readonly string[]
}>()

const emit = defineEmits<{
  'jump-chapter': [chapterId: string | undefined, line: number]
  'ignore-code': [code: string]
  'attach-all-suspicious': [chapterIds: string[]]
  close: []
}>()

const groups = computed(() => groupDiagnostics(props.diagnostics, new Set(props.ignoredCodes)))
const suspiciousIds = computed(() => collectSuspiciousChapterIds(props.diagnostics))
</script>

<template>
  <section
    data-testid="workbench-diagnostics-panel"
    class="max-h-56 shrink-0 overflow-y-auto border-b border-border bg-surface-0 px-4 py-3"
  >
    <div class="mb-2.5 flex items-center justify-between gap-2">
      <h3 class="text-caption font-semibold text-foreground">{{ t('diagnostics.panelTitle') }}</h3>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('common.close')"
        @click="emit('close')"
      >
        <X class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <div v-if="groups.length === 0" class="py-3 text-center text-caption text-muted-foreground">
      {{ t('diagnostics.empty') }}
    </div>

    <div v-else class="space-y-2.5">
      <div
        v-for="group in groups"
        :key="group.code"
        class="rounded-lg border border-border bg-card p-2.5"
      >
        <div class="mb-1.5 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <StatusBadge :tone="diagnosticSeverityTone(group.severity)" dot>
              {{ formatDiagnosticCodeTitle(group.code) }}
            </StatusBadge>
            <span class="font-mono text-micro text-muted-foreground tabular-nums">
              {{ t('diagnostics.itemCount', { count: String(group.items.length) }) }}
            </span>
          </div>

          <div class="flex items-center gap-1.5">
            <AppButton
              v-if="group.code === 'outline.suspicious_title' && suspiciousIds.length > 0"
              size="xs"
              variant="outline"
              data-testid="diagnostics-attach-all-suspicious"
              @click="emit('attach-all-suspicious', suspiciousIds)"
            >
              <CornerLeftUp class="size-3" aria-hidden="true" />
              <span>{{ t('diagnostics.attachAllSuspicious') }}</span>
            </AppButton>
            <AppButton size="xs" variant="ghost" @click="emit('ignore-code', group.code)">
              <EyeOff class="size-3" aria-hidden="true" />
              <span>{{ t('diagnostics.ignoreCategory') }}</span>
            </AppButton>
          </div>
        </div>

        <div class="space-y-1">
          <button
            v-for="(item, idx) in group.items.slice(0, 8)"
            :key="`${item.code}-${item.nodeId}-${item.line}-${idx}`"
            type="button"
            class="flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-caption text-foreground transition-colors hover:bg-muted/70"
            @click="(item.nodeId || item.line >= 0) && emit('jump-chapter', item.nodeId, item.line)"
          >
            <span class="min-w-0 flex-1 truncate">{{ formatDiagnosticDetail(item) }}</span>
            <span
              v-if="item.line >= 0"
              class="shrink-0 font-mono text-micro text-muted-foreground tabular-nums"
            >
              {{ t('diagnostics.lineTag', { line: String(item.line + 1) }) }}
            </span>
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
