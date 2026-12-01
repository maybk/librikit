<script setup lang="ts">
import { ref, watch } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import { t } from '@/lib/i18n'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    defaultName?: string
    saveRecipe?: (name: string) => Promise<boolean>
  }>(),
  {
    defaultName: '',
    saveRecipe: undefined,
  },
)

const recipeName = ref('')
const saving = ref(false)

watch(
  open,
  (isOpen) => {
    if (isOpen) recipeName.value = props.defaultName || ''
  },
  { immediate: true },
)

const confirmSave = async () => {
  if (saving.value || !props.saveRecipe) return
  const trimmed = recipeName.value.trim()
  if (!trimmed) return
  saving.value = true
  try {
    const ok = await props.saveRecipe(trimmed)
    if (ok) open.value = false
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('workbench.outputBar.saveRecipeTitle')"
    :description="t('workbench.outputBar.saveRecipeDesc')"
    :busy="saving"
    size="sm"
  >
    <FieldGroup :label="t('workbench.outputBar.saveRecipeNameLabel')" vertical>
      <AppInput
        v-model="recipeName"
        :disabled="saving"
        data-testid="save-recipe-name-input"
        :placeholder="t('workbench.outputBar.saveRecipeNamePlaceholder')"
        @keydown.enter.prevent="confirmSave"
      />
    </FieldGroup>
    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="saving" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="saving || !recipeName.trim()"
        :aria-busy="saving || undefined"
        data-testid="save-recipe-confirm-btn"
        @click="confirmSave"
      >
        <Loader2 v-if="saving" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ t('common.save') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
