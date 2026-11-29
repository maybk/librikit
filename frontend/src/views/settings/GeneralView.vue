<script setup lang="ts">
import { computed, onMounted } from 'vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import SettingCard from '@/components/settings/SettingCard.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import { DEFAULT_RECIPE_ID } from '@/domain/settings'
import { t } from '@/lib/i18n'
import { SUPPORTED_LOCALES } from '@/locales'
import { formatDisplayPath } from '@/presentation/format'
import { getPresetDisplayName } from '@/presentation/task'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import type { AppLanguage } from '@/types/appearance'
import type { CloseAction, ConflictPolicy } from '@/types/settings'

const settingsStore = useSettingsStore()
const systemStore = useSystemStore()
const presetsStore = usePresetsStore()

onMounted(() => {
  if (!presetsStore.loaded) {
    void presetsStore.loadAll()
  }
})

const languageOptions = computed<SelectOption[]>(() => [
  { value: 'system', label: t('settings.general.followSystem') },
  ...SUPPORTED_LOCALES.map((item) => ({
    value: item.code,
    label: item.label,
  })),
])

const closeActionOptions = computed(() => [
  {
    value: 'tray' as const,
    label: t('settings.general.closeToTray'),
    testId: 'settings-close-tray',
  },
  {
    value: 'quit' as const,
    label: t('settings.general.closeAndQuit'),
    testId: 'settings-close-quit',
  },
])

const defaultRecipeOptions = computed<SelectOption[]>(() => {
  if (presetsStore.recipes.length > 0) {
    return presetsStore.recipes.map((item) => ({
      value: item.id,
      label: getPresetDisplayName(item),
    }))
  }
  return [{ value: DEFAULT_RECIPE_ID, label: t('presets.builtin.recipeDefault') }]
})

const selectedDefaultRecipe = computed(() => {
  const current = settingsStore.settings.defaultRecipe
  if (defaultRecipeOptions.value.some((opt) => opt.value === current)) return current
  if (defaultRecipeOptions.value.some((opt) => opt.value === DEFAULT_RECIPE_ID)) {
    return DEFAULT_RECIPE_ID
  }
  return defaultRecipeOptions.value[0]?.value ?? DEFAULT_RECIPE_ID
})

const isCustomOutput = computed(() => settingsStore.settings.defaultOutput.mode === 'custom')

const customOutputDisplayPath = computed(() =>
  formatDisplayPath(settingsStore.settings.defaultOutput.path, systemStore.systemInfo.dataDir),
)

const conflictOptions = computed(() => [
  {
    value: 'rename' as const,
    label: t('settings.general.conflictRename'),
    testId: 'settings-conflict-rename',
  },
  {
    value: 'overwrite' as const,
    label: t('settings.general.conflictOverwrite'),
    testId: 'settings-conflict-overwrite',
  },
])

const concurrencyOptions = [1, 2, 3, 4].map((count) => ({
  value: String(count),
  label: String(count),
  testId: `settings-concurrency-${count}`,
}))

const handleLanguageChange = (value: string) => {
  void settingsStore.saveSettings({ language: value as AppLanguage })
}

const handleCloseActionChange = (value: CloseAction) => {
  void settingsStore.saveSettings({ closeAction: value })
}

const handleDefaultRecipeChange = (value: string) => {
  const recipeId = value.trim()
  if (!recipeId || recipeId === settingsStore.settings.defaultRecipe) return
  void settingsStore.saveSettings({ defaultRecipe: recipeId })
}

const handlePickOutputDir = async () => {
  const picked = await systemStore.pickDirectory()
  if (!picked) return
  void settingsStore.saveSettings({ defaultOutput: { mode: 'custom', path: picked } })
}

const handleResetOutputBeside = () => {
  void settingsStore.saveSettings({
    defaultOutput: { mode: 'beside', path: settingsStore.settings.defaultOutput.path },
  })
}

const handleConflictChange = (value: ConflictPolicy) => {
  void settingsStore.saveSettings({ conflict: value })
}

const handleConcurrencyChange = (value: string) => {
  const parsed = Number.parseInt(value, 10)
  if (parsed >= 1 && parsed <= 4) {
    void settingsStore.saveSettings({ taskConcurrency: parsed })
  }
}
</script>

<template>
  <div class="space-y-5">
    <SettingCard :title="t('settings.general.startupAndPrefs')">
      <SettingRow :label="t('settings.general.autoCheckUpdates')">
        <AppSwitch
          data-testid="auto-check-update-switch"
          :model-value="settingsStore.settings.autoCheckUpdate"
          :aria-label="t('settings.general.autoCheckUpdates')"
          @update:model-value="settingsStore.saveSettings({ autoCheckUpdate: $event })"
        />
      </SettingRow>

      <SettingRow
        :label="t('settings.general.closeAction')"
        :help="t('settings.general.closeActionHelp')"
      >
        <SegmentedControl
          :model-value="settingsStore.settings.closeAction"
          :options="closeActionOptions"
          :aria-label="t('settings.general.closeActionAria')"
          @update:model-value="handleCloseActionChange"
        />
      </SettingRow>

      <SettingRow :label="t('settings.general.language')">
        <SelectField
          :model-value="settingsStore.settings.language"
          :options="languageOptions"
          :aria-label="t('settings.general.languageAria')"
          test-id="settings-language-select"
          size="sm"
          class="w-44"
          @update:model-value="handleLanguageChange"
        />
      </SettingRow>
    </SettingCard>

    <SettingCard :title="t('settings.general.processingDefaults')">
      <SettingRow
        :label="t('settings.general.defaultRecipe')"
        :help="t('settings.general.defaultRecipeHelp')"
      >
        <SelectField
          :model-value="selectedDefaultRecipe"
          :options="defaultRecipeOptions"
          :aria-label="t('settings.general.defaultRecipeAria')"
          test-id="settings-default-recipe-select"
          size="sm"
          class="w-44"
          @update:model-value="handleDefaultRecipeChange"
        />
      </SettingRow>

      <SettingRow
        :label="t('settings.general.defaultOutput')"
        :help="t('settings.general.defaultOutputHelp')"
      >
        <template #description>
          <p
            v-if="isCustomOutput"
            data-testid="settings-custom-output-path"
            :title="settingsStore.settings.defaultOutput.path"
            class="truncate font-mono text-caption text-muted-foreground select-text"
          >
            {{ customOutputDisplayPath || t('settings.general.noPathSelected') }}
          </p>
          <p
            v-else
            data-testid="settings-output-beside-label"
            class="text-caption text-muted-foreground"
          >
            {{ t('settings.general.outputBeside') }}
          </p>
        </template>

        <div class="flex items-center gap-2">
          <AppButton
            v-if="isCustomOutput"
            type="button"
            variant="outline"
            size="sm"
            data-testid="settings-reset-output-btn"
            @click="handleResetOutputBeside"
          >
            {{ t('settings.general.resetOutputBeside') }}
          </AppButton>
          <AppButton
            type="button"
            variant="outline"
            size="sm"
            data-testid="settings-pick-output-dir"
            @click="handlePickOutputDir"
          >
            {{ isCustomOutput ? t('settings.general.changeDir') : t('settings.general.chooseDir') }}
          </AppButton>
        </div>
      </SettingRow>

      <SettingRow
        :label="t('settings.general.conflictPolicy')"
        :help="t('settings.general.conflictPolicyHelp')"
      >
        <SegmentedControl
          :model-value="settingsStore.settings.conflict"
          :options="conflictOptions"
          :aria-label="t('settings.general.conflictPolicyAria')"
          @update:model-value="handleConflictChange"
        />
      </SettingRow>

      <SettingRow
        :label="t('settings.general.taskConcurrency')"
        :help="t('settings.general.taskConcurrencyHelp')"
      >
        <SegmentedControl
          :model-value="String(settingsStore.settings.taskConcurrency)"
          :options="concurrencyOptions"
          :aria-label="t('settings.general.taskConcurrencyAria')"
          block
          class="w-44"
          @update:model-value="handleConcurrencyChange"
        />
      </SettingRow>
    </SettingCard>

    <SettingCard :title="t('settings.general.logsAndDiagnostics')">
      <SettingRow
        :label="t('settings.general.debugLogging')"
        :help="t('settings.general.debugLoggingHelp')"
      >
        <AppSwitch
          data-testid="debug-logging-switch"
          :model-value="settingsStore.settings.debugLogging"
          :aria-label="t('settings.general.debugLogging')"
          @update:model-value="settingsStore.saveSettings({ debugLogging: $event })"
        />
      </SettingRow>

      <SettingRow
        :label="t('settings.general.diagnostics')"
        :help="t('settings.general.diagnosticsHelp')"
      >
        <AppButton
          type="button"
          variant="outline"
          size="sm"
          data-testid="open-logs-dir-btn"
          :aria-busy="systemStore.isOpeningLogsDir"
          :disabled="systemStore.isOpeningLogsDir"
          @click="systemStore.openLogsDir()"
        >
          {{ t('settings.general.openLogsDirBtn') }}
        </AppButton>
      </SettingRow>
    </SettingCard>
  </div>
</template>
