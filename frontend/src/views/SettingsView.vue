<script setup lang="ts">
import { onMounted } from 'vue'
import SettingsSidebar from '@/components/settings/SettingsSidebar.vue'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useUpdateStore } from '@/stores/useUpdateStore'

const desktopWin = useDesktopWindowStore()
const systemStore = useSystemStore()
const updateStore = useUpdateStore()

onMounted(() => {
  if (!systemStore.systemInfoLoaded) {
    void systemStore.loadSystemInfo()
  }
})
</script>

<template>
  <div class="flex h-full w-full overflow-hidden bg-background">
    <SettingsSidebar
      :collapsed="desktopWin.sidebarCollapsed"
      :has-update="updateStore.hasUpdateBadge"
    />
    <div
      data-testid="settings-content"
      class="h-full min-w-0 flex-1 overflow-y-auto px-(--layout-page-px) pt-(--layout-page-pt) pb-(--layout-page-pb)"
    >
      <div class="max-w-3xl">
        <RouterView />
      </div>
    </div>
  </div>
</template>
