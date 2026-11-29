<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<{
    open: boolean
    class?: HTMLAttributes['class']
    contentClass?: HTMLAttributes['class']
  }>(),
  {
    class: undefined,
    contentClass: undefined,
  },
)
</script>

<template>
  <Transition name="collapse-section">
    <div v-if="props.open" v-bind="$attrs" :class="cn('grid grid-rows-[1fr]', props.class)">
      <!-- 负外边距配合等量内边距，避免折叠动画期 overflow-hidden 裁切内部控件的焦点轮廓环 -->
      <div :class="cn('-mx-1 min-h-0 px-1', props.contentClass)">
        <slot />
      </div>
    </div>
  </Transition>
</template>
