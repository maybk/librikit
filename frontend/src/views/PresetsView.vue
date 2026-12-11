<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Download, Plus, RotateCcw, SlidersHorizontal, Upload } from '@lucide/vue'
import AppTabs from '@/components/base/AppTabs.vue'
import AppTabsList from '@/components/base/AppTabsList.vue'
import AppTabsTrigger from '@/components/base/AppTabsTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DataPanel from '@/components/common/DataPanel.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import CleanSetEditor from '@/components/presets/CleanSetEditor.vue'
import ExportPresetDialog from '@/components/presets/ExportPresetDialog.vue'
import ImportPreviewDialog from '@/components/presets/ImportPreviewDialog.vue'
import NamingEditor from '@/components/presets/NamingEditor.vue'
import PresetDialogs from '@/components/presets/PresetDialogs.vue'
import PresetList from '@/components/presets/PresetList.vue'
import RecipeEditor from '@/components/presets/RecipeEditor.vue'
import RuleEditor from '@/components/presets/RuleEditor.vue'
import { DEFAULT_RECIPE_ID } from '@/domain/settings'
import { createPresetDraft } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetTabKey } from '@/router'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { PresetItem, PresetKind } from '@/types/preset'

const PRESET_TABS: readonly { key: PresetTabKey; kind: PresetKind; labelKey: string }[] = [
  { key: 'rules', kind: 'rule', labelKey: 'presets.tabs.rules' },
  { key: 'cleansets', kind: 'cleanset', labelKey: 'presets.tabs.cleansets' },
  { key: 'naming', kind: 'naming', labelKey: 'presets.tabs.naming' },
  { key: 'recipes', kind: 'recipe', labelKey: 'presets.tabs.recipes' },
]

const route = useRoute()
const router = useRouter()
const presetsStore = usePresetsStore()
const workbenchStore = useWorkbenchStore()
const systemStore = useSystemStore()

const selectedId = ref<string | null>(null)
const draftNewItem = ref<PresetItem | null>(null)
const importOpen = ref(false)
const exportOpen = ref(false)
const exportJson = ref('')
const restoreConfirmOpen = ref(false)
const deleteTarget = ref<PresetItem | null>(null)
const confirmBusy = ref(false)

onMounted(async () => {
  await Promise.all([
    presetsStore.loaded ? Promise.resolve() : presetsStore.loadAll(),
    workbenchStore.metadataLoaded ? Promise.resolve() : workbenchStore.loadMetadata(),
  ])
})

const activeTab = computed<PresetTabKey>(() => {
  const param = String(route.params.tab || 'rules')
  return PRESET_TABS.some((item) => item.key === param) ? (param as PresetTabKey) : 'rules'
})

const activeKind = computed<PresetKind>(
  () => PRESET_TABS.find((tab) => tab.key === activeTab.value)?.kind ?? 'rule',
)

const activeList = computed(() => presetsStore.listByKind(activeKind.value))

const activeItem = computed<PresetItem | null>(() => {
  if (draftNewItem.value && draftNewItem.value.kind === activeKind.value) return draftNewItem.value
  if (selectedId.value) {
    const found = activeList.value.find((i) => i.id === selectedId.value)
    if (found) return found
  }
  return activeList.value[0] ?? null
})

watch(activeTab, () => {
  draftNewItem.value = null
  selectedId.value = activeList.value[0]?.id ?? null
  if (!confirmBusy.value) deleteTarget.value = null
})

const handleTabChange = (next: string | number) => {
  const tab = String(next)
  if (tab !== activeTab.value) void router.replace({ name: 'presets', params: { tab } })
}

const handleCreateNew = () => {
  draftNewItem.value = createPresetDraft(activeKind.value, {
    defaultCleanSet: presetsStore.getById('builtin:clean-default'),
    defaultRecipePreset: presetsStore.getById(DEFAULT_RECIPE_ID),
    builtinCleanDefs: workbenchStore.builtinCleanDefs,
  })
  selectedId.value = null
}

const handleSave = async (draft: PresetItem) => {
  const saved = await presetsStore.saveItem(draft)
  if (saved) {
    draftNewItem.value = null
    selectedId.value = saved.id
  }
}

const handleDuplicate = async (id: string) => {
  const source = presetsStore.getById(id)
  const newName = source ? t('presets.copyName', { name: getPresetDisplayName(source) }) : ''
  const copyItem = await presetsStore.duplicateItem(id, newName)
  if (copyItem) {
    draftNewItem.value = null
    selectedId.value = copyItem.id
  }
}

const handleExport = async () => {
  const ids = activeItem.value?.id ? [activeItem.value.id] : activeList.value.map((item) => item.id)
  const json = await presetsStore.exportItems(ids, true)
  if (json) {
    exportJson.value = json
    exportOpen.value = true
  }
}

const handleConfirmRestore = async () => {
  if (confirmBusy.value) return
  confirmBusy.value = true
  try {
    const ok = await presetsStore.restoreDefaults()
    if (ok) restoreConfirmOpen.value = false
  } finally {
    confirmBusy.value = false
  }
}

const handleConfirmDelete = async () => {
  if (!deleteTarget.value || confirmBusy.value) return
  const id = deleteTarget.value.id
  confirmBusy.value = true
  try {
    const ok = await presetsStore.deleteItem(id)
    if (ok) {
      if (selectedId.value === id) selectedId.value = null
      deleteTarget.value = null
    }
  } finally {
    confirmBusy.value = false
  }
}

const handleReorder = (oldIndex: number, newIndex: number) => {
  if (!selectedId.value && !draftNewItem.value && activeItem.value) {
    selectedId.value = activeItem.value.id
  }
  void presetsStore.moveKindItem(activeKind.value, oldIndex, newIndex)
}

const handlePickDir = async (onPicked: (path: string) => void) => {
  const dir = await systemStore.pickDirectory()
  if (dir) onPicked(dir)
}
</script>

<template>
  <div class="h-full w-full overflow-hidden">
    <DataPanel page body-class="flex-row">
      <template #toolbar>
        <AppTabs :model-value="activeTab" @update:model-value="handleTabChange">
          <AppTabsList data-testid="presets-tabs-list">
            <AppTabsTrigger
              v-for="tab in PRESET_TABS"
              :key="tab.key"
              :value="tab.key"
              :data-testid="`presets-tab-${tab.key}`"
            >
              {{ t(tab.labelKey) }}
            </AppTabsTrigger>
          </AppTabsList>
        </AppTabs>

        <div class="flex items-center gap-2">
          <AppButton size="sm" data-testid="presets-new-btn" @click="handleCreateNew">
            <Plus class="size-3.5" aria-hidden="true" />
            <span>{{ t('presets.newBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="presets-import-btn"
            @click="importOpen = true"
          >
            <Upload class="size-3.5" aria-hidden="true" />
            <span>{{ t('presets.importBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="presets-export-btn"
            @click="handleExport"
          >
            <Download class="size-3.5" aria-hidden="true" />
            <span>{{ t('presets.exportBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="ghost"
            data-testid="presets-restore-btn"
            @click="restoreConfirmOpen = true"
          >
            <RotateCcw class="size-3.5" aria-hidden="true" />
            <span>{{ t('presets.restoreDefaultsBtn') }}</span>
          </AppButton>
        </div>
      </template>

      <div
        class="flex w-(--layout-list-width) shrink-0 flex-col border-r border-border bg-surface-0"
      >
        <PresetList
          :items="activeList"
          :selected-id="draftNewItem ? null : (activeItem?.id ?? null)"
          :disabled="presetsStore.loading"
          @select="
            (id) => {
              draftNewItem = null
              selectedId = id
            }
          "
          @toggle="(item, enabled) => presetsStore.toggleEnabled(item, enabled)"
          @duplicate="handleDuplicate"
          @delete="deleteTarget = $event"
          @reorder="handleReorder"
        />
      </div>

      <div class="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
        <EmptyState
          v-if="!activeItem"
          :icon="SlidersHorizontal"
          :title="t('presets.selectPrompt')"
        />

        <RuleEditor
          v-else-if="activeItem.kind === 'rule'"
          :item="activeItem"
          :run-test="(item, sample) => presetsStore.testRule(item, sample)"
          @save="handleSave"
          @duplicate="handleDuplicate"
        />

        <CleanSetEditor
          v-else-if="activeItem.kind === 'cleanset'"
          :item="activeItem"
          :builtin-clean-defs="workbenchStore.builtinCleanDefs"
          @save="handleSave"
          @duplicate="handleDuplicate"
        />

        <NamingEditor
          v-else-if="activeItem.kind === 'naming'"
          :item="activeItem"
          @save="handleSave"
          @duplicate="handleDuplicate"
        />

        <RecipeEditor
          v-else
          :item="activeItem"
          :rules="presetsStore.rules"
          :cleansets="presetsStore.cleansets"
          :naming-presets="presetsStore.naming"
          :builtin-clean-defs="workbenchStore.builtinCleanDefs"
          @save="handleSave"
          @duplicate="handleDuplicate"
          @pick-directory="handlePickDir"
        />
      </div>
    </DataPanel>

    <ImportPreviewDialog
      v-model:open="importOpen"
      :preview-import="(raw) => presetsStore.previewImport(raw)"
      :confirm-import="
        async (raw, strategy) => Boolean(await presetsStore.confirmImport(raw, strategy))
      "
    />

    <ExportPresetDialog v-model:open="exportOpen" :json="exportJson" />

    <PresetDialogs
      v-model:restore-open="restoreConfirmOpen"
      :delete-target="deleteTarget"
      :busy="confirmBusy"
      @confirm-restore="handleConfirmRestore"
      @confirm-delete="handleConfirmDelete"
      @cancel-delete="deleteTarget = null"
    />
  </div>
</template>
