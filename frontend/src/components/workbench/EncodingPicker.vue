<script setup lang="ts">
import { computed } from 'vue'
import { Check, ChevronDown } from '@lucide/vue'
import AppDropdownMenu from '@/components/base/AppDropdownMenu.vue'
import AppDropdownMenuContent from '@/components/base/AppDropdownMenuContent.vue'
import AppDropdownMenuItem from '@/components/base/AppDropdownMenuItem.vue'
import AppDropdownMenuSeparator from '@/components/base/AppDropdownMenuSeparator.vue'
import AppDropdownMenuTrigger from '@/components/base/AppDropdownMenuTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'
import { formatPercent } from '@/presentation/format'
import type { Encoding } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    encoding: Encoding
    supportedCharsets: readonly string[]
    disabled?: boolean
    align?: 'start' | 'end'
  }>(),
  { disabled: false, align: 'start' },
)

const emit = defineEmits<{ select: [charset: string] }>()

const isLowConfidence = computed(
  () => props.encoding.method === 'detect' && props.encoding.confidence < 0.85,
)

const handleSelect = (charset: string) => {
  if (charset !== props.encoding.charset) {
    emit('select', charset)
  }
}
</script>

<template>
  <AppDropdownMenu>
    <AppDropdownMenuTrigger as-child>
      <AppButton
        type="button"
        variant="outline"
        size="xs"
        :disabled="disabled"
        data-testid="encoding-picker-trigger"
        :class="[
          'font-mono tabular-nums',
          isLowConfidence &&
            'border-tone-warning-border bg-tone-warning-soft text-tone-warning-fg hover:bg-tone-warning-soft/80',
        ]"
      >
        <span>{{ encoding.charset }}</span>
        <span v-if="encoding.method === 'detect'" class="opacity-75">
          · {{ formatPercent(encoding.confidence) }}
        </span>
        <ChevronDown
          class="size-3 opacity-65 transition-transform duration-150 group-data-[state=open]/button:rotate-180"
          aria-hidden="true"
        />
      </AppButton>
    </AppDropdownMenuTrigger>

    <AppDropdownMenuContent class="w-56" :align="align">
      <div class="px-2 py-1 text-micro font-semibold text-muted-foreground">
        {{ t('workbench.encodingPopoverTitle') }}
      </div>
      <p
        v-if="isLowConfidence"
        class="mx-1 mb-1.5 rounded-lg bg-tone-warning-soft px-2 py-1.5 text-micro text-tone-warning-fg"
      >
        {{ t('workbench.encodingLowConfidence') }}
      </p>
      <AppDropdownMenuSeparator class="my-1" />
      <div class="max-h-56 overflow-y-auto">
        <AppDropdownMenuItem
          v-for="charset in supportedCharsets"
          :key="charset"
          :data-testid="`encoding-option-${charset}`"
          class="justify-between font-mono text-caption"
          @select="handleSelect(charset)"
        >
          <span>{{ charset }}</span>
          <Check
            v-if="charset.toUpperCase() === encoding.charset.toUpperCase()"
            class="size-3.5 text-tone-brand-fg"
            aria-hidden="true"
          />
        </AppDropdownMenuItem>
      </div>
    </AppDropdownMenuContent>
  </AppDropdownMenu>
</template>
