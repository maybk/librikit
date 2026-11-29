<script setup lang="ts">
import { ArrowLeft } from '@lucide/vue'
import { useRoute, useRouter } from 'vue-router'
import NavItem from '@/components/common/NavItem.vue'
import { t } from '@/lib/i18n'
import { backFromSettings, SETTINGS_NAV_ITEMS, settingsRouteName } from '@/router'

defineProps<{
  collapsed?: boolean
  hasUpdate?: boolean
}>()

const route = useRoute()
const router = useRouter()
</script>

<template>
  <aside
    data-testid="settings-sidebar"
    :class="[
      'flex h-full shrink-0 flex-col overflow-hidden border-r border-sidebar-border/80 bg-sidebar text-sidebar-foreground transition-[width] duration-200 ease-(--ease-out-kit) select-none',
      collapsed ? 'w-16' : 'w-48',
    ]"
  >
    <div class="px-2.5 pt-1.5 pb-2">
      <NavItem
        :icon="ArrowLeft"
        :label="t('nav.backToMain')"
        :collapsed="collapsed"
        test-id="settings-back-btn"
        class="text-muted-foreground hover:text-foreground"
        @click="backFromSettings()"
      />
    </div>

    <div class="mx-3 border-b border-sidebar-border/60" />

    <nav
      class="flex-1 space-y-0.5 overflow-y-auto px-2.5 py-2.5"
      :aria-label="t('nav.settingsNavLabel')"
    >
      <div v-if="!collapsed" class="px-3 pb-1 text-micro font-medium text-muted-foreground">
        {{ t('nav.settings') }}
      </div>

      <NavItem
        v-for="item in SETTINGS_NAV_ITEMS"
        :key="item.key"
        :icon="item.icon"
        :label="t(item.labelKey)"
        :active="route.name === settingsRouteName(item.key)"
        :collapsed="collapsed"
        :dot="item.key === 'about' && Boolean(hasUpdate)"
        dot-test-id="settings-nav-about-dot"
        :test-id="`settings-nav-${item.key}`"
        @click="router.push({ name: settingsRouteName(item.key) })"
      />
    </nav>
  </aside>
</template>
