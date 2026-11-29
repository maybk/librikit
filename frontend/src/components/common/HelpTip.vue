<script setup lang="ts">
import { CircleHelp } from '@lucide/vue'
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from '@/components/ui/tooltip'

withDefaults(
  defineProps<{
    text: string
    side?: 'top' | 'right' | 'bottom' | 'left'
  }>(),
  {
    side: 'top',
  },
)
</script>

<template>
  <TooltipProvider :delay-duration="120">
    <Tooltip>
      <TooltipTrigger as-child>
        <button
          type="button"
          data-slot="help-tip"
          :aria-label="text"
          class="relative inline-flex shrink-0 cursor-pointer items-center justify-center rounded-full text-muted-foreground/65 transition-colors after:absolute after:-inset-1.5 hover:text-tone-brand-fg focus-visible:text-tone-brand-fg focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
          @click.stop
        >
          <CircleHelp class="size-3.5" aria-hidden="true" />
        </button>
      </TooltipTrigger>
      <TooltipContent
        :side="side"
        :side-offset="4"
        :collision-padding="12"
        class="max-w-64 font-normal"
      >
        {{ text }}
      </TooltipContent>
    </Tooltip>
  </TooltipProvider>
</template>
