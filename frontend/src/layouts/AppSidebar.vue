<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { DesktopPlatform } from '@/types/desktop'
import KitMark from '@/components/common/KitMark.vue'
import NavItem from '@/components/common/NavItem.vue'
import { t } from '@/lib/i18n'
import { NAV_ITEMS, type NavBadgeKey, type NavItemConfig } from '@/router'

const props = defineProps<{
  collapsed?: boolean
  hideBrand?: boolean
  platform?: DesktopPlatform
  runningTaskCount?: number
  activeBookId?: string | null
  hasUpdate?: boolean
}>()

const route = useRoute()
const router = useRouter()

const primaryItems = computed(() => NAV_ITEMS.filter((item) => item.group === 'primary'))
const sectionGroups = computed(() => [
  {
    key: 'tools' as const,
    labelKey: 'nav.toolsGroup',
    items: NAV_ITEMS.filter((item) => item.group === 'tools'),
  },
  {
    key: 'manage' as const,
    labelKey: 'nav.manageGroup',
    items: NAV_ITEMS.filter((item) => item.group === 'manage'),
  },
])

const footerItems = computed(() => NAV_ITEMS.filter((item) => item.group === 'footer'))

const badgeCounts = computed<Record<NavBadgeKey, number | undefined>>(() => ({
  runningTasks: props.runningTaskCount || undefined,
}))

const shortcutModifier = computed(() => (props.platform === 'macos' ? '⌘' : 'Ctrl+'))
const collapsedTooltip = (item: NavItemConfig) => {
  const label = t(item.labelKey)
  return item.shortcutHint ? `${label} (${shortcutModifier.value}${item.shortcutHint})` : label
}

const isActive = (item: NavItemConfig) => {
  if (item.key === 'settings') return Boolean(route.meta.settings)
  return route.meta.navKey ? route.meta.navKey === item.key : route.name === item.key
}

const open = (item: NavItemConfig) => {
  if (item.key === 'workbench') {
    if (route.meta.navKey === 'workbench') return
    if (props.activeBookId) {
      void router.push({ name: 'workbench-book', params: { bookId: props.activeBookId } })
    } else {
      void router.push({ name: 'workbench' })
    }
    return
  }
  void router.push({ name: item.key })
}
</script>

<template>
  <aside
    data-testid="app-sidebar"
    :class="[
      'flex h-full shrink-0 flex-col overflow-hidden border-r border-sidebar-border/80 bg-sidebar text-sidebar-foreground transition-[width] duration-200 ease-(--ease-out-kit) select-none',
      collapsed ? 'w-16' : 'w-48',
    ]"
  >
    <div
      v-if="!hideBrand"
      :class="[
        'flex items-center gap-2.5 pt-1.5 pb-2',
        collapsed ? 'justify-center px-2' : 'px-3.5',
      ]"
    >
      <KitMark size="sm" class="size-6" />
      <span v-if="!collapsed" class="truncate text-body font-bold tracking-tight text-foreground">
        LibriKit
      </span>
    </div>

    <nav
      class="flex flex-1 flex-col overflow-y-auto px-2.5 pt-1.5 pb-2.5"
      :aria-label="t('nav.primaryNav')"
    >
      <div class="space-y-4">
        <div :class="['space-y-0.5', collapsed && 'border-b border-sidebar-border/60 pb-2.5']">
          <NavItem
            v-for="item in primaryItems"
            :key="item.key"
            :icon="item.icon"
            :label="t(item.labelKey)"
            :tooltip="collapsedTooltip(item)"
            :active="isActive(item)"
            :collapsed="collapsed"
            :dot="item.key === 'workbench' && Boolean(activeBookId) && !isActive(item)"
            :dot-test-id="item.key === 'workbench' ? 'nav-workbench-active-dot' : undefined"
            :test-id="`nav-${item.key}`"
            @click="open(item)"
          />
        </div>

        <div v-for="group in sectionGroups" :key="group.key" class="space-y-0.5">
          <div v-if="!collapsed" class="px-3 pb-1 text-micro font-medium text-muted-foreground">
            {{ t(group.labelKey) }}
          </div>
          <NavItem
            v-for="item in group.items"
            :key="item.key"
            :icon="item.icon"
            :label="t(item.labelKey)"
            :tooltip="collapsedTooltip(item)"
            :active="isActive(item)"
            :collapsed="collapsed"
            :badge="item.badge ? badgeCounts[item.badge] : undefined"
            :badge-tone="item.key === 'tasks' ? 'brand' : undefined"
            :test-id="`nav-${item.key}`"
            @click="open(item)"
          />
        </div>
      </div>

      <div class="mt-auto space-y-0.5 border-t border-sidebar-border/60 pt-2.5">
        <NavItem
          v-for="item in footerItems"
          :key="item.key"
          :icon="item.icon"
          :label="t(item.labelKey)"
          :tooltip="collapsedTooltip(item)"
          :active="isActive(item)"
          :collapsed="collapsed"
          :dot="item.key === 'settings' && Boolean(hasUpdate)"
          :dot-test-id="item.key === 'settings' ? 'nav-settings-update-dot' : undefined"
          :test-id="`nav-${item.key}`"
          @click="open(item)"
        />
      </div>
    </nav>
  </aside>
</template>
