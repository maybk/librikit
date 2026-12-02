<script setup lang="ts">
import { computed } from 'vue'
import {
  splitHighlightSegments,
  splitHighlightSegmentsBySpans,
  type LiteralSearchMatcher,
} from '@/domain/workbench'
import type { HighlightSpan } from '@/types/search'

const props = withDefaults(
  defineProps<{
    text: string
    matcher?: LiteralSearchMatcher | null
    spans?: readonly HighlightSpan[] | null
    offsetShift?: number
    activeMatchCol?: number | null
  }>(),
  {
    matcher: null,
    spans: null,
    offsetShift: 0,
    activeMatchCol: null,
  },
)

const segments = computed(() => {
  if (!props.text) return null
  if (props.spans && props.spans.length > 0) {
    const parts = splitHighlightSegmentsBySpans(
      props.text,
      props.spans,
      props.activeMatchCol,
      props.offsetShift,
    )
    return parts.some((seg) => seg.matched) ? parts : null
  }
  if (!props.matcher || !props.matcher.query) return null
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
