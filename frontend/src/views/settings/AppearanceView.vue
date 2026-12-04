<script setup lang="ts">
import { computed } from 'vue'
import { Check, Monitor, Moon, Sun } from '@lucide/vue'
import AppRadioGroup from '@/components/base/AppRadioGroup.vue'
import AppRadioGroupItem from '@/components/base/AppRadioGroupItem.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SettingCard from '@/components/settings/SettingCard.vue'
import SettingRow from '@/components/settings/SettingRow.vue'
import ReadingThemeGrid from '@/components/workbench/ReadingThemeGrid.vue'
import ReadingTypographyControls from '@/components/workbench/ReadingTypographyControls.vue'
import { ACCENT_META, THEME_MODE_META } from '@/constants/appearance'
import { resolveReadingThemeScheme } from '@/constants/reading'
import { t } from '@/lib/i18n'
import { useSettingsStore } from '@/stores/useSettingsStore'
import type { ReadingSettingsPatch } from '@/types/settings'

const settingsStore = useSettingsStore()

const themeIcons = { system: Monitor, light: Sun, dark: Moon }
const themeOptions = computed(() =>
  THEME_MODE_META.map((item) => ({
    value: item.id,
    label: t(item.labelKey),
    testId: `settings-theme-${item.id}`,
  })),
)

const readingPreviewTheme = computed(() =>
  settingsStore.settings.reading.theme === 'system'
    ? undefined
    : settingsStore.settings.reading.theme,
)
const readingPreviewScheme = computed(() =>
  readingPreviewTheme.value ? resolveReadingThemeScheme(readingPreviewTheme.value) : undefined,
)

const handleAccentChange = (accent: unknown) => {
  const next = ACCENT_META.find((item) => item.id === accent)?.id
  if (next) void settingsStore.saveSettings({ accent: next })
}

const handleReadingUpdate = (patch: ReadingSettingsPatch) => {
  void settingsStore.saveSettings({ reading: patch })
}
</script>

<template>
  <div class="space-y-5">
    <SettingCard>
      <SettingRow :label="t('settings.appearance.themeMode')">
        <SegmentedControl
          :model-value="settingsStore.settings.theme"
          :options="themeOptions"
          :aria-label="t('settings.appearance.themeModeAria')"
          @update:model-value="settingsStore.saveSettings({ theme: $event })"
        >
          <template #option="{ option }">
            <component :is="themeIcons[option.value]" class="size-3.5" aria-hidden="true" />
            <span>{{ option.label }}</span>
          </template>
        </SegmentedControl>
      </SettingRow>

      <SettingRow :label="t('settings.appearance.accentColor')" vertical>
        <AppRadioGroup
          :model-value="settingsStore.settings.accent"
          data-testid="settings-accent-picker"
          :aria-label="t('settings.appearance.accentColorAria')"
          class="grid grid-cols-1 gap-2.5 sm:grid-cols-3"
          @update:model-value="handleAccentChange"
        >
          <AppRadioGroupItem
            v-for="item in ACCENT_META"
            :key="item.id"
            :value="item.id"
            :data-testid="`settings-accent-${item.id}`"
            class="flex cursor-pointer items-center gap-2.5 rounded-lg border border-border bg-surface-1 px-3 py-2.5 text-left transition-[color,background-color,border-color,box-shadow,scale] duration-150 outline-none hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring/50 active:data-[state=unchecked]:scale-[0.985] data-[state=checked]:border-tone-brand-border data-[state=checked]:bg-tone-brand-soft/60 data-[state=checked]:ring-1 data-[state=checked]:ring-tone-brand-border"
          >
            <span
              class="relative flex size-6 shrink-0 items-center justify-center rounded-full shadow-2xs ring-1 ring-black/10 dark:ring-white/15"
              :style="{
                backgroundColor: item.swatchColor,
                backgroundImage: `linear-gradient(135deg, color-mix(in oklab, ${item.swatchColor} 84%, white) 0%, ${item.swatchColor} 52%, color-mix(in oklab, ${item.swatchColor} 80%, black) 100%)`,
              }"
            >
              <Check
                v-if="settingsStore.settings.accent === item.id"
                class="size-3.5 drop-shadow-2xs"
                :style="{ color: item.swatchForeground }"
                aria-hidden="true"
              />
            </span>
            <span class="min-w-0 space-y-0.5">
              <span class="block truncate text-caption font-semibold text-foreground">
                {{ t(item.labelKey) }}
              </span>
              <span class="block truncate text-micro text-muted-foreground">
                {{ t(item.descriptionKey) }}
              </span>
            </span>
          </AppRadioGroupItem>
        </AppRadioGroup>
      </SettingRow>
    </SettingCard>

    <SettingCard :title="t('settings.reading.sectionTitle')">
      <SettingRow
        :label="t('settings.reading.themeLabel')"
        :help="t('settings.reading.themeHelp')"
        vertical
      >
        <ReadingThemeGrid
          :columns="3"
          :model-value="settingsStore.settings.reading.theme"
          @update:model-value="handleReadingUpdate({ theme: $event })"
        />
      </SettingRow>

      <SettingRow :label="t('settings.reading.previewLabel')" vertical>
        <div
          data-testid="settings-reading-preview"
          :data-reading-theme="readingPreviewTheme"
          :data-reading-scheme="readingPreviewScheme"
          class="reading-theme-surface rounded-lg border border-border bg-background px-5 py-4 text-foreground"
        >
          <div class="reading-measure">
            <h4 class="reading-surface pb-2.5 text-reading-title font-semibold tracking-tight">
              {{ t('settings.reading.previewTitle') }}
            </h4>
            <p
              :class="[
                'reading-surface reading-paragraph text-reading text-justify [line-break:strict] [text-autospace:normal]',
                settingsStore.settings.reading.firstLineIndent && 'reading-indent',
              ]"
            >
              {{ t('settings.reading.previewParagraph1') }}
            </p>
            <p
              :class="[
                'reading-surface reading-paragraph text-reading text-justify [line-break:strict] [text-autospace:normal]',
                settingsStore.settings.reading.firstLineIndent && 'reading-indent',
              ]"
            >
              {{ t('settings.reading.previewParagraph2') }}
            </p>
          </div>
        </div>
      </SettingRow>

      <div class="py-4">
        <ReadingTypographyControls
          :reading="settingsStore.settings.reading"
          @update="handleReadingUpdate"
        />
      </div>
    </SettingCard>
  </div>
</template>
