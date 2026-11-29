<script setup lang="ts">
import { Copy } from '@lucide/vue'
import AppTextarea from '@/components/base/AppTextarea.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import { useCopyFeedback } from '@/composables/useCopyFeedback'
import { t } from '@/lib/i18n'

const open = defineModel<boolean>('open', { required: true })

defineProps<{
  json: string
}>()

const { copy } = useCopyFeedback()
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('presets.exportDialog.title')"
    :description="t('presets.exportDialog.description')"
    size="lg"
  >
    <AppTextarea :model-value="json" rows="12" mono readonly />
    <template #footer>
      <AppButton variant="outline" size="sm" @click="open = false">
        {{ t('common.close') }}
      </AppButton>
      <AppButton size="sm" @click="copy(json)">
        <Copy class="size-3.5" aria-hidden="true" />
        <span>{{ t('presets.exportDialog.copyBtn') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
