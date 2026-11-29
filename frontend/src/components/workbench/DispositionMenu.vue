<script setup lang="ts">
import { Check, CornerLeftDown, CornerLeftUp, EyeOff, MoreHorizontal, Undo2 } from '@lucide/vue'
import AppDropdownMenu from '@/components/base/AppDropdownMenu.vue'
import AppDropdownMenuContent from '@/components/base/AppDropdownMenuContent.vue'
import AppDropdownMenuItem from '@/components/base/AppDropdownMenuItem.vue'
import AppDropdownMenuSeparator from '@/components/base/AppDropdownMenuSeparator.vue'
import AppDropdownMenuTrigger from '@/components/base/AppDropdownMenuTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'
import type { Disposition } from '@/types/workbench'

withDefaults(
  defineProps<{
    disposition: Disposition
    level?: HeadingLevel
    allowLevelEdit?: boolean
    isManualSplit?: boolean
  }>(),
  { level: 3, allowLevelEdit: false, isManualSplit: false },
)

const emit = defineEmits<{
  'set-disposition': [value: Disposition]
  'set-level': [value: HeadingLevel]
  'remove-manual-split': []
}>()

const LEVELS: readonly { value: HeadingLevel; key: string }[] = [
  { value: 1, key: 'workbench.outline.levelPart' },
  { value: 2, key: 'workbench.outline.levelVolume' },
  { value: 3, key: 'workbench.outline.levelChapter' },
  { value: 4, key: 'workbench.outline.levelSection' },
]
</script>

<template>
  <AppDropdownMenu>
    <AppDropdownMenuTrigger as-child>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('workbench.disposition.menuAria')"
        class="size-6 text-muted-foreground opacity-70 hover:text-foreground hover:opacity-100 focus-visible:opacity-100"
        @click.stop
      >
        <MoreHorizontal class="size-3.5" aria-hidden="true" />
      </AppButton>
    </AppDropdownMenuTrigger>

    <AppDropdownMenuContent align="end" class="w-44">
      <AppDropdownMenuItem @select="emit('set-disposition', 'include')">
        <Check class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.disposition.include') }}</span>
        <Check v-if="disposition === 'include'" class="size-3 text-tone-brand-fg" />
      </AppDropdownMenuItem>
      <AppDropdownMenuItem @select="emit('set-disposition', 'exclude')">
        <EyeOff class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.disposition.exclude') }}</span>
        <Check v-if="disposition === 'exclude'" class="size-3 text-tone-brand-fg" />
      </AppDropdownMenuItem>
      <AppDropdownMenuItem @select="emit('set-disposition', 'attach_previous')">
        <CornerLeftUp class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.disposition.attachPrevious') }}</span>
        <Check v-if="disposition === 'attach_previous'" class="size-3 text-tone-brand-fg" />
      </AppDropdownMenuItem>
      <AppDropdownMenuItem @select="emit('set-disposition', 'attach_next')">
        <CornerLeftDown class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.disposition.attachNext') }}</span>
        <Check v-if="disposition === 'attach_next'" class="size-3 text-tone-brand-fg" />
      </AppDropdownMenuItem>

      <template v-if="isManualSplit">
        <AppDropdownMenuSeparator />
        <AppDropdownMenuItem
          data-testid="disposition-undo-manual-split"
          @select="emit('remove-manual-split')"
        >
          <Undo2 class="size-3.5 text-tone-warning-fg" aria-hidden="true" />
          <span class="flex-1 text-tone-warning-fg">{{
            t('workbench.outline.removeManualSplit')
          }}</span>
        </AppDropdownMenuItem>
      </template>

      <template v-if="allowLevelEdit">
        <AppDropdownMenuSeparator />
        <div class="px-2 py-1 text-micro font-medium text-muted-foreground">
          {{ t('workbench.outline.changeLevel') }}
        </div>
        <AppDropdownMenuItem
          v-for="item in LEVELS"
          :key="item.value"
          @select="emit('set-level', item.value)"
        >
          <span class="flex-1">{{ t(item.key) }}</span>
          <Check v-if="level === item.value" class="size-3 text-tone-brand-fg" />
        </AppDropdownMenuItem>
      </template>
    </AppDropdownMenuContent>
  </AppDropdownMenu>
</template>
