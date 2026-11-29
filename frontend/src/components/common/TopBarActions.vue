<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { DESKTOP_CHROME_ACTIONS_ID } from '@/constants/desktop'

const targetReady = ref(false)

onMounted(() => {
  targetReady.value = Boolean(
    typeof document !== 'undefined' && document.getElementById(DESKTOP_CHROME_ACTIONS_ID),
  )
})
</script>

<template>
  <Teleport v-if="targetReady" :to="`#${DESKTOP_CHROME_ACTIONS_ID}`">
    <slot />
  </Teleport>
</template>
