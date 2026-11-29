<script setup lang="ts">
import { computed } from 'vue'
import AppInput from '@/components/base/AppInput.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import { BOOK_GENRE_IDS, isKnownBookGenre } from '@/constants/bookGenres'
import { t } from '@/lib/i18n'
import type { BookMetadataPatch } from '@/types/workbench'

const model = defineModel<BookMetadataPatch>({ required: true })

const props = withDefaults(
  defineProps<{
    nameError?: string
    disabled?: boolean
    testIdPrefix?: string
  }>(),
  {
    nameError: undefined,
    disabled: false,
    testIdPrefix: 'book-meta',
  },
)

const emit = defineEmits<{
  submit: []
}>()

const genreOptions = computed<SelectOption[]>(() => {
  const options: SelectOption[] = [
    { value: '', label: t('workbench.genres.none') },
    ...BOOK_GENRE_IDS.map((id) => ({
      value: id,
      label: t(`workbench.genres.${id}`),
    })),
  ]
  const current = model.value.genre.trim()
  if (current && !isKnownBookGenre(current)) {
    options.push({ value: current, label: current })
  }
  return options
})

const updateField = <K extends keyof BookMetadataPatch>(key: K, value: BookMetadataPatch[K]) => {
  model.value = { ...model.value, [key]: value }
}
</script>

<template>
  <div class="grid min-w-0 grid-cols-1 gap-3.5 sm:grid-cols-2">
    <FieldGroup
      :label="t('workbench.bookDialog.titleLabel')"
      :error="nameError"
      vertical
      class="sm:col-span-2"
    >
      <template #default="{ fieldId, errorId, invalid }">
        <AppInput
          :id="fieldId"
          :model-value="model.name"
          size="sm"
          :disabled="props.disabled"
          :aria-invalid="invalid"
          :aria-describedby="errorId"
          :data-testid="`${props.testIdPrefix}-name`"
          :placeholder="t('workbench.bookDialog.titlePlaceholder')"
          @update:model-value="updateField('name', String($event))"
          @keydown.enter.prevent="emit('submit')"
        />
      </template>
    </FieldGroup>

    <FieldGroup :label="t('workbench.bookDialog.authorLabel')" optional vertical>
      <template #default="{ fieldId }">
        <AppInput
          :id="fieldId"
          :model-value="model.author"
          size="sm"
          :disabled="props.disabled"
          :data-testid="`${props.testIdPrefix}-author`"
          :placeholder="t('workbench.bookDialog.authorPlaceholder')"
          @update:model-value="updateField('author', String($event))"
          @keydown.enter.prevent="emit('submit')"
        />
      </template>
    </FieldGroup>

    <FieldGroup :label="t('workbench.bookDialog.genreLabel')" optional vertical group>
      <SelectField
        size="sm"
        class="w-full"
        :disabled="props.disabled"
        :options="genreOptions"
        :model-value="model.genre"
        :aria-label="t('workbench.bookDialog.genreLabel')"
        :test-id="`${props.testIdPrefix}-genre`"
        @update:model-value="updateField('genre', $event)"
      />
    </FieldGroup>
  </div>
</template>
