<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import {
  FilePlus,
  FolderOpen,
  FolderPlus,
  Layers,
  Loader2,
  Play,
  SlidersHorizontal,
  Trash2,
} from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DataPanel from '@/components/common/DataPanel.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import SideRail from '@/components/common/SideRail.vue'
import SplitWorkspace from '@/components/common/SplitWorkspace.vue'
import BatchFileList from '@/components/batch/BatchFileList.vue'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import { getPresetDisplayName } from '@/presentation/task'
import { useBatchStore } from '@/stores/useBatchStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import type { ConflictPolicy } from '@/types/settings'

const router = useRouter()
const systemStore = useSystemStore()
const presetsStore = usePresetsStore()
const batchStore = useBatchStore()

onMounted(async () => {
  if (!presetsStore.loaded) await presetsStore.loadAll()
  batchStore.ensureDefaultRecipe()
})

const isEmpty = computed(() => batchStore.files.length === 0)

const recipeOptions = computed<SelectOption[]>(() =>
  presetsStore.recipes.map((item) => ({
    value: item.id,
    label: getPresetDisplayName(item),
  })),
)

const outputModeOptions = computed(() => [
  { value: 'beside' as const, label: t('settings.general.outputBeside') },
  { value: 'custom' as const, label: t('settings.general.outputCustom') },
])

const conflictOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('batch.followRecipe') },
  { value: 'rename', label: t('settings.general.conflictRename') },
  { value: 'overwrite', label: t('settings.general.conflictOverwrite') },
])

const handleAddFiles = async () => {
  const paths = await systemStore.pickFiles()
  await batchStore.addPaths(paths)
}

const handleAddFolder = async () => {
  const dir = await systemStore.pickDirectory()
  if (dir) await batchStore.addPaths([dir])
}

const handlePickDir = async () => {
  const dir = await systemStore.pickDirectory()
  if (dir) {
    batchStore.outputMode = 'custom'
    batchStore.outputPath = dir
  }
}

const handleStartBatch = async () => {
  const batchId = await batchStore.submit()
  if (batchId !== null) {
    void router.push({ name: 'tasks', query: batchId ? { batch: batchId } : undefined })
  }
}

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'batch',
  multiple: true,
  onDropPaths: (paths) => batchStore.addPaths(paths),
})
</script>

<template>
  <SplitWorkspace v-bind="dropTargetAttrs" data-testid="batch-dropzone" :class="dropTargetClass">
    <DataPanel :hide-toolbar="isEmpty" class="min-w-0 flex-1">
      <template #toolbar>
        <div class="flex items-center gap-2">
          <AppButton
            size="sm"
            variant="outline"
            data-testid="batch-add-files-btn"
            @click="handleAddFiles"
          >
            <FilePlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('batch.addFilesBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="batch-add-folder-btn"
            @click="handleAddFolder"
          >
            <FolderPlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('batch.addFolderBtn') }}</span>
          </AppButton>
        </div>

        <div class="flex items-center gap-2.5">
          <span class="text-caption text-muted-foreground tabular-nums">
            {{ t('batch.fileCount', { count: formatCount(batchStore.files.length) }) }}
          </span>
          <AppButton size="sm" variant="ghost" @click="batchStore.clear()">
            <Trash2 class="size-3.5" aria-hidden="true" />
            <span>{{ t('batch.clearBtn') }}</span>
          </AppButton>
        </div>
      </template>

      <EmptyState
        v-if="isEmpty"
        :icon="Layers"
        :title="t('batch.emptyTitle')"
        :description="t('batch.emptyDesc')"
      >
        <template #actions>
          <AppButton size="sm" data-testid="batch-add-files-btn" @click="handleAddFiles">
            <FilePlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('batch.addFilesBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="batch-add-folder-btn"
            @click="handleAddFolder"
          >
            <FolderPlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('batch.addFolderBtn') }}</span>
          </AppButton>
        </template>
      </EmptyState>

      <BatchFileList v-else :files="batchStore.files" @remove="batchStore.removeFile($event)" />
    </DataPanel>

    <template #rail>
      <SideRail :title="t('batch.configTitle')" body-class="space-y-4">
        <PanelSection :title="t('batch.recipeLabel')">
          <template #actions>
            <AppButton
              type="button"
              variant="ghost"
              size="xs"
              class="h-6 px-1.5 text-micro"
              @click="router.push({ name: 'presets', params: { tab: 'recipes' } })"
            >
              <SlidersHorizontal class="size-3" aria-hidden="true" />
              <span>{{ t('batch.editInPresetsBtn') }}</span>
            </AppButton>
          </template>

          <SelectField
            v-model="batchStore.recipeId"
            :options="recipeOptions"
            :placeholder="t('batch.recipePlaceholder')"
            :aria-label="t('batch.recipeAria')"
            test-id="batch-recipe-select"
            size="sm"
            class="w-full"
          />
        </PanelSection>

        <InlineAlert
          v-if="batchStore.hasBrokenRecipeRefs"
          tone="danger"
          :message="t('batch.brokenRecipeWarning')"
        />

        <OptionGroup inset>
          <OptionRow :label="t('batch.overrideOutputLabel')">
            <AppSwitch
              v-model="batchStore.useCustomOutput"
              size="sm"
              :aria-label="t('batch.overrideOutputLabel')"
            />
            <template v-if="batchStore.useCustomOutput" #sub>
              <SegmentedControl
                v-model="batchStore.outputMode"
                :options="outputModeOptions"
                size="xs"
                block
              />
              <div v-if="batchStore.outputMode === 'custom'" class="space-y-1.5">
                <div class="flex items-center gap-1.5">
                  <AppInput
                    v-model="batchStore.outputPath"
                    size="sm"
                    mono
                    data-testid="batch-custom-output-input"
                    :placeholder="t('settings.general.noPathSelected')"
                  />
                  <AppButton
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    :aria-label="t('settings.general.chooseDir')"
                    :title="t('settings.general.chooseDir')"
                    @click="handlePickDir"
                  >
                    <FolderOpen class="size-3.5" aria-hidden="true" />
                  </AppButton>
                </div>
                <p
                  v-if="batchStore.needsCustomOutputPath"
                  role="status"
                  data-testid="batch-custom-output-hint"
                  class="text-micro text-tone-warning-fg"
                >
                  {{ t('workbench.blocking.missingCustomOutputDir') }}
                </p>
              </div>
            </template>
          </OptionRow>

          <OptionRow :label="t('batch.overrideConflictLabel')" stacked>
            <SelectField
              size="sm"
              class="w-full"
              :options="conflictOptions"
              :model-value="batchStore.conflictOverride"
              @update:model-value="batchStore.conflictOverride = $event as ConflictPolicy | ''"
            />
          </OptionRow>
        </OptionGroup>

        <template #footer>
          <AppButton
            type="button"
            :disabled="!batchStore.canSubmit"
            data-testid="batch-start-btn"
            class="w-full"
            @click="handleStartBatch"
          >
            <Loader2
              v-if="batchStore.isSubmitting"
              class="size-4 motion-safe:animate-spin"
              aria-hidden="true"
            />
            <Play v-else class="size-4" aria-hidden="true" />
            <span>
              {{ batchStore.isSubmitting ? t('batch.submittingBtn') : t('batch.startBatchBtn') }}
            </span>
          </AppButton>
        </template>
      </SideRail>
    </template>
  </SplitWorkspace>
</template>
