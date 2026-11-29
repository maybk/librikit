<script setup lang="ts">
import { computed } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import EncodingPicker from '@/components/workbench/EncodingPicker.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { FilePreviewResult } from '@/types/merge'

const props = withDefaults(
  defineProps<{
    preview: FilePreviewResult | null
    loading?: boolean
    supportedCharsets: readonly string[]
  }>(),
  { loading: false },
)

const emit = defineEmits<{
  close: []
  'change-encoding': [charset: string]
}>()

const open = computed({
  get: () => Boolean(props.preview || props.loading),
  set: (val) => {
    if (!val) emit('close')
  },
})

const lines = computed(() => (props.preview?.text ? props.preview.text.split('\n') : []))
const showSlowLoading = useDelayedLoading(() => props.loading)
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="preview?.name || t('merge.previewFileBtn')"
    :description="
      preview
        ? preview.totalLines > 0
          ? t('merge.previewDialogDesc', { lines: formatCount(preview.totalLines) })
          : t('merge.previewDialogDescHead')
        : undefined
    "
    size="lg"
    data-testid="merge-file-preview-dialog"
  >
    <template v-if="preview" #header-extra>
      <EncodingPicker
        :encoding="preview.encoding"
        :supported-charsets="supportedCharsets"
        @select="emit('change-encoding', $event)"
      />
    </template>

    <div
      v-if="!preview && loading"
      class="flex h-64 items-center justify-center text-muted-foreground"
    >
      <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
    </div>

    <div v-else-if="preview" class="relative space-y-3">
      <div
        v-if="showSlowLoading"
        data-testid="merge-preview-loading-overlay"
        class="pointer-events-none absolute top-2 right-2 z-10 inline-flex items-center rounded-full border border-border bg-background/90 p-1 text-muted-foreground shadow-xs backdrop-blur-xs"
      >
        <Loader2 class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
      </div>

      <div class="rounded-lg border border-border-subtle bg-surface-0/75 p-3">
        <div
          v-for="(line, idx) in lines"
          :key="idx"
          class="flex items-baseline gap-3 font-mono text-caption leading-6"
        >
          <span
            class="w-8 shrink-0 text-right text-micro text-muted-foreground/65 tabular-nums select-none"
          >
            {{ idx + 1 }}
          </span>
          <span class="min-w-0 flex-1 whitespace-pre-wrap break-words text-foreground">{{
            line || ' '
          }}</span>
        </div>
      </div>

      <p v-if="preview.truncated" class="text-micro text-muted-foreground">
        {{ t('merge.previewTruncated') }}
      </p>
    </div>

    <template #footer>
      <AppButton size="sm" variant="outline" @click="emit('close')">
        {{ t('common.close') }}
      </AppButton>
    </template>
  </AppDialog>
</template>
