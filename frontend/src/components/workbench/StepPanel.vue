<script setup lang="ts">
import { computed } from 'vue'
import AppTabs from '@/components/base/AppTabs.vue'
import AppTabsContent from '@/components/base/AppTabsContent.vue'
import StepTabs from '@/components/common/StepTabs.vue'
import CleanStep from '@/components/steps/CleanStep.vue'
import FilterStep from '@/components/steps/FilterStep.vue'
import OutputStep from '@/components/steps/OutputStep.vue'
import RecognitionStep from '@/components/steps/RecognitionStep.vue'
import SplitStep from '@/components/steps/SplitStep.vue'
import { buildRecipeStepTabs } from '@/presentation/task'
import type { WorkbenchStepKey } from '@/stores/useWorkbenchStore'
import type { PresetItem } from '@/types/preset'
import type {
  CleanSpec,
  FilterSpec,
  OutputSpec,
  Recipe,
  RecognitionSpec,
  SplitSpec,
} from '@/types/recipe'
import type { BuiltinCleanDef, SessionSnapshot } from '@/types/workbench'

const props = defineProps<{
  activeStep: WorkbenchStepKey
  recipe: Recipe
  snapshot: SessionSnapshot
  rules: readonly PresetItem[]
  cleansets: readonly PresetItem[]
  namingPresets: readonly PresetItem[]
  builtinCleanDefs: readonly BuiltinCleanDef[]
}>()

const emit = defineEmits<{
  'update:activeStep': [step: WorkbenchStepKey]
  'update:recipe': [recipe: Recipe]
  'recognition-change': [spec: RecognitionSpec]
  'clean-change': [spec: CleanSpec]
  'filter-change': [spec: FilterSpec | null]
  'split-change': [spec: SplitSpec]
  'output-change': [spec: OutputSpec]
  'jump-line': [line: number]
  'full-scan': []
  'pick-directory': []
}>()

const updatePart = <K extends keyof Recipe>(key: K, value: Recipe[K]) => {
  emit('update:recipe', { ...props.recipe, [key]: value })
}

const totalCleanHits = computed(() =>
  (props.snapshot.clean?.rules ?? []).reduce((sum, item) => sum + item.hits, 0),
)

const stepItems = computed(() =>
  buildRecipeStepTabs(props.recipe, { cleanHits: totalCleanHits.value, withTestIds: true }),
)

const hasVolumes = computed(() => props.snapshot.outline.style !== 'flat')

const sampleVolumeTitle = computed(
  () =>
    props.snapshot.outline.nodes.find((n) => n.kind === 'heading' && n.level === 2)?.title
      .display ?? '',
)

const sampleChapterNodes = computed(() =>
  props.snapshot.outline.nodes.filter(
    (n) => (n.kind === 'heading' && n.level >= 3) || n.kind === 'special',
  ),
)

const sampleFirstTitle = computed(
  () =>
    sampleChapterNodes.value[0]?.title.display ||
    props.snapshot.outline.nodes.find((n) => n.title.display)?.title.display ||
    '',
)

const sampleLastTitle = computed(
  () => sampleChapterNodes.value[sampleChapterNodes.value.length - 1]?.title.display || '',
)
</script>

<template>
  <aside
    data-testid="workbench-step-panel"
    class="flex min-h-0 w-(--layout-rail-width) shrink-0 flex-col border-l border-border bg-surface-0"
  >
    <AppTabs
      :model-value="activeStep"
      class="flex min-h-0 flex-1 flex-col gap-0"
      @update:model-value="emit('update:activeStep', String($event) as WorkbenchStepKey)"
    >
      <StepTabs :items="stepItems" class="shrink-0" />

      <div class="min-h-0 flex-1 overflow-y-auto p-3.5">
        <AppTabsContent value="recognition" class="mt-0">
          <RecognitionStep
            :model-value="recipe.recognition"
            :available-rules="rules"
            :rule-summary="snapshot.outline.rule"
            :source-format="snapshot.source.format"
            @update:model-value="updatePart('recognition', $event)"
            @change="emit('recognition-change', $event)"
          />
        </AppTabsContent>

        <AppTabsContent value="clean" class="mt-0">
          <CleanStep
            :model-value="recipe.clean"
            :builtin-defs="builtinCleanDefs"
            :cleansets="cleansets"
            :report="snapshot.clean"
            @update:model-value="updatePart('clean', $event)"
            @change="emit('clean-change', $event)"
            @jump-line="emit('jump-line', $event)"
            @full-scan="emit('full-scan')"
          />
        </AppTabsContent>

        <AppTabsContent value="filter" class="mt-0">
          <FilterStep
            :model-value="recipe.filter"
            @update:model-value="updatePart('filter', $event)"
            @change="emit('filter-change', $event)"
          />
        </AppTabsContent>

        <AppTabsContent value="split" class="mt-0">
          <SplitStep
            :model-value="recipe.split"
            :has-volumes="hasVolumes"
            @update:model-value="updatePart('split', $event)"
            @change="emit('split-change', $event)"
          />
        </AppTabsContent>

        <AppTabsContent value="output" class="mt-0">
          <OutputStep
            :model-value="recipe.output"
            :naming-presets="namingPresets"
            :split-mode="recipe.split.mode"
            :split-spec="recipe.split"
            :has-volumes="hasVolumes"
            :sample-book-name="snapshot.source.name"
            :sample-title="sampleFirstTitle"
            :sample-last-title="sampleLastTitle"
            :sample-volume="sampleVolumeTitle"
            @update:model-value="updatePart('output', $event)"
            @change="emit('output-change', $event)"
            @pick-directory="emit('pick-directory')"
          />
        </AppTabsContent>
      </div>
    </AppTabs>
  </aside>
</template>
