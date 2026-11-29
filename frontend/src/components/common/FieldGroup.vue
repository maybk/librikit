<script setup lang="ts">
import { useId, type HTMLAttributes } from 'vue'
import AppLabel from '@/components/base/AppLabel.vue'
import HelpTip from '@/components/common/HelpTip.vue'
import { t } from '@/lib/i18n'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    label: string
    forId?: string
    helpText?: string
    optional?: boolean
    vertical?: boolean
    /** 控件为单选组等非表单元素时，标签改用 `labelId` 供 `aria-labelledby` 关联。 */
    group?: boolean
    error?: string
    class?: HTMLAttributes['class']
  }>(),
  {
    forId: undefined,
    helpText: undefined,
    optional: false,
    vertical: false,
    group: false,
    error: undefined,
    class: undefined,
  },
)

const fieldId = useId()
const labelId = `${fieldId}-label`
const errorId = `${fieldId}-error`
</script>

<template>
  <div
    :class="
      cn(
        'min-w-0',
        vertical ? 'space-y-1.5' : 'grid grid-cols-[7.25rem_minmax(0,1fr)] items-center gap-3',
        props.class,
      )
    "
  >
    <div class="flex items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <AppLabel
          :id="labelId"
          :for="group ? undefined : (forId ?? fieldId)"
          :class="cn('font-medium text-foreground', vertical ? 'text-caption' : 'text-body')"
        >
          {{ label }}
        </AppLabel>
        <span v-if="optional" class="text-micro text-muted-foreground">
          ({{ t('common.optional') }})
        </span>
        <HelpTip v-if="helpText" :text="helpText" />
      </div>
      <slot name="actions" />
    </div>
    <div class="min-w-0">
      <slot
        :field-id="forId ?? fieldId"
        :label-id="labelId"
        :error-id="error ? errorId : undefined"
        :invalid="Boolean(error)"
      />
      <p v-if="error" :id="errorId" role="alert" class="mt-1 text-caption text-tone-danger-fg">
        {{ error }}
      </p>
    </div>
  </div>
</template>
