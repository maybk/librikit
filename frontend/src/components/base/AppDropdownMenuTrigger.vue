<script setup lang="ts">
import type { DropdownMenuTriggerProps } from 'reka-ui'
import { useForwardProps } from 'reka-ui'
import { DropdownMenuTrigger } from '@/components/ui/dropdown-menu'

const props = defineProps<DropdownMenuTriggerProps>()
const forwarded = useForwardProps(props)
</script>

<template>
  <DropdownMenuTrigger v-bind="forwarded">
    <slot />
  </DropdownMenuTrigger>
</template>
