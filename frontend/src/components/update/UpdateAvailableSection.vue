<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRight, ExternalLink } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import KitMark from '@/components/common/KitMark.vue'
import { t } from '@/lib/i18n'
import type { UpdateViewModel } from '@/presentation/update'
import type { UpdateInfo } from '@/types/update'

const props = withDefaults(
  defineProps<{
    info: UpdateInfo | null
    view: UpdateViewModel
    busy?: boolean
  }>(),
  {
    busy: false,
  },
)

const emit = defineEmits<{
  download: []
  openRelease: [url: string]
  skip: [version: string]
}>()

const canSelfUpdate = computed(() => Boolean(props.info?.canSelfUpdate))
const releaseUrl = computed(() => props.info?.releaseUrl?.trim() ?? '')
const showReleaseLink = computed(() => canSelfUpdate.value && Boolean(releaseUrl.value))

const handleOpenRelease = () => {
  if (!releaseUrl.value || props.busy) return
  emit('openRelease', releaseUrl.value)
}

const handleSkip = () => {
  if (props.busy) return
  emit('skip', props.info?.latestVersion ?? '')
}
</script>

<template>
  <div class="w-full px-7" :class="canSelfUpdate ? 'pt-7 pb-5' : 'pt-5 pb-4'">
    <div class="flex items-center gap-4">
      <div class="surface-card flex size-14 shrink-0 items-center justify-center rounded-xl p-2.5">
        <KitMark class="size-full" />
      </div>

      <div class="min-w-0 flex-1">
        <h1 class="truncate pr-6 text-title leading-snug font-semibold tracking-tight">
          {{ view.title }}
        </h1>

        <div
          v-if="info"
          class="mt-2 flex flex-wrap items-center justify-between gap-2 text-body text-muted-foreground tabular-nums"
        >
          <div class="inline-flex min-w-0 items-center gap-1.5">
            <span class="truncate">v{{ info.currentVersion }}</span>
            <ArrowRight class="size-3.5 shrink-0 text-muted-foreground/65" aria-hidden="true" />
            <span
              data-testid="update-latest-version"
              class="rounded-md bg-muted px-2 py-0.5 leading-tight font-medium text-foreground dark:bg-surface-3"
            >
              v{{ info.latestVersion }}
            </span>
          </div>

          <button
            v-if="showReleaseLink"
            type="button"
            data-testid="update-release-link"
            :disabled="busy"
            class="-mr-1.5 inline-flex shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-caption text-muted-foreground transition-[color,background-color,scale] duration-150 ease-out hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none active:scale-[0.96] disabled:pointer-events-none disabled:opacity-45 dark:hover:bg-accent"
            @click="handleOpenRelease"
          >
            <span>{{ t('settings.updater.viewRelease') }}</span>
            <ExternalLink class="size-3 shrink-0" aria-hidden="true" />
          </button>
        </div>
      </div>
    </div>

    <p
      :class="
        canSelfUpdate ? 'sr-only' : 'mt-3 text-body leading-snug text-pretty text-muted-foreground'
      "
    >
      {{ view.description }}
    </p>

    <div
      class="flex items-center justify-between gap-3"
      :class="canSelfUpdate ? 'mt-8.5' : 'mt-3.5'"
    >
      <AppButton
        type="button"
        variant="ghost"
        data-testid="update-dismiss-btn"
        class="-ml-3 px-3 text-body font-normal text-muted-foreground hover:text-foreground"
        :disabled="busy"
        @click="handleSkip"
      >
        {{ t('settings.updater.ignoreVersion') }}
      </AppButton>

      <AppButton
        v-if="canSelfUpdate"
        type="button"
        data-testid="update-apply-btn"
        class="px-5"
        :disabled="busy"
        @click="emit('download')"
      >
        {{ t('settings.updater.applyNow') }}
      </AppButton>
      <AppButton
        v-else
        type="button"
        data-testid="update-download-btn"
        class="px-4"
        :disabled="busy || !releaseUrl"
        @click="handleOpenRelease"
      >
        {{ t('settings.updater.goToDownload') }}
        <ExternalLink class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>
  </div>
</template>
