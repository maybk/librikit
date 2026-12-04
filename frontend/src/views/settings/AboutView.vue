<script setup lang="ts">
import { Check, Copy, ExternalLink } from '@lucide/vue'
import KitMark from '@/components/common/KitMark.vue'
import StatusDot from '@/components/common/StatusDot.vue'
import SettingCard from '@/components/settings/SettingCard.vue'
import UpdateCheckButton from '@/components/settings/UpdateCheckButton.vue'
import { useCopyFeedback } from '@/composables/useCopyFeedback'
import { GITHUB_REPO_LABEL, GITHUB_REPO_URL } from '@/constants/releases'
import { DEFAULT_DATA_DIR_LABEL } from '@/constants/system'
import { t } from '@/lib/i18n'
import { useSystemStore } from '@/stores/useSystemStore'
import { useUpdateStore } from '@/stores/useUpdateStore'

const systemStore = useSystemStore()
const updateStore = useUpdateStore()
const { copiedKey, copy } = useCopyFeedback()
</script>

<template>
  <div class="space-y-5">
    <SettingCard :padded="false">
      <div class="flex flex-wrap items-center justify-between gap-4 p-5">
        <div class="flex min-w-0 items-center gap-3.5">
          <KitMark size="md" class="size-11 p-1" />
          <div class="min-w-0 space-y-0.5">
            <div class="flex items-center gap-2">
              <span class="text-title font-bold text-foreground">LibriKit</span>
              <span
                data-testid="about-version-badge"
                class="inline-flex min-h-5.5 items-center rounded-md bg-foreground/6 px-2 py-0.5 font-mono text-caption leading-4.5 font-medium text-muted-foreground tabular-nums select-text"
              >
                <span class="leading-none text-box-cap">v{{ systemStore.systemInfo.version }}</span>
              </span>
              <StatusDot
                v-if="updateStore.hasUpdateBadge"
                data-testid="settings-about-update-dot"
                tone="brand"
              />
            </div>
            <div class="truncate text-caption text-muted-foreground">
              {{ t('settings.about.tagline') }}
            </div>
          </div>
        </div>

        <UpdateCheckButton />
      </div>

      <dl data-testid="about-info-list" class="min-w-0 divide-y divide-border-subtle text-caption">
        <div class="flex items-center justify-between gap-4 px-5 py-3.5">
          <dt class="shrink-0 text-muted-foreground">{{ t('settings.about.dataDirLabel') }}</dt>
          <dd class="flex min-w-0 items-center gap-1.5">
            <span
              data-testid="about-data-dir"
              class="min-w-0 truncate font-mono text-foreground select-text"
              :title="systemStore.systemInfo.dataDir"
            >
              {{ DEFAULT_DATA_DIR_LABEL }}
            </span>
            <button
              v-if="systemStore.systemInfo.dataDir"
              type="button"
              data-testid="about-copy-data-dir"
              :aria-label="
                copiedKey === 'dataDir'
                  ? t('settings.about.copiedDataDir')
                  : t('settings.about.copyDataDir')
              "
              :title="
                copiedKey === 'dataDir'
                  ? t('settings.about.copiedDataDir')
                  : t('settings.about.copyDataDir')
              "
              class="inline-flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]"
              @click="copy(systemStore.systemInfo.dataDir, 'dataDir')"
            >
              <Check
                v-if="copiedKey === 'dataDir'"
                class="size-3.5 text-tone-success-fg"
                aria-hidden="true"
              />
              <Copy v-else class="size-3.5" aria-hidden="true" />
            </button>
          </dd>
        </div>

        <div class="flex items-center justify-between gap-4 px-5 py-3.5">
          <dt class="shrink-0 text-muted-foreground">{{ t('settings.about.openSourceRepo') }}</dt>
          <dd class="min-w-0 truncate">
            <button
              type="button"
              data-testid="about-open-repo"
              :title="GITHUB_REPO_URL"
              class="inline-flex max-w-full cursor-pointer items-center gap-1 font-mono text-foreground transition-colors hover:text-tone-brand-fg focus-visible:underline focus-visible:outline-none"
              @click="systemStore.openRepository()"
            >
              <span class="truncate">{{ GITHUB_REPO_LABEL }}</span>
              <ExternalLink class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
            </button>
          </dd>
        </div>
      </dl>
    </SettingCard>
  </div>
</template>
