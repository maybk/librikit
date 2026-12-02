<script setup lang="ts">
import { computed } from 'vue'
import { splitHighlightSegments, type CompiledSearchMatcher } from '@/domain/workbench'

const props = withDefaults(
  defineProps<{
    text: string
    matcher?: CompiledSearchMatcher | null
    activeMatchCol?: number | null
  }>(),
  {
    matcher: null,
    activeMatchCol: null,
  },
)

const segments = computed(() => {
  if (!props.matcher || !props.matcher.query || !props.text) return null
  const parts = splitHighlightSegments(props.text, props.matcher, props.activeMatchCol)
  return parts.some((seg) => seg.matched) ? parts : null
})
</script>

<template>
  <template v-if="segments">
    <template v-for="(seg, idx) in segments" :key="idx">
      <mark
        v-if="seg.matched"
        :data-active-match="seg.active ? 'true' : undefined"
        :class="['search-mark', seg.active && 'search-mark-active']"
        >{{ seg.text }}</mark
      >
      <template v-else>{{ seg.text }}</template>
    </template>
  </template>
  <template v-else>{{ text }}</template>
</template>
