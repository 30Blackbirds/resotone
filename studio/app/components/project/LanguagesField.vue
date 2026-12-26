<script setup lang="ts">
// The language codes of a project (US-R043), typed or pasted. The API is the one
// that checks them, and how many: GTTagInput keeps what it refuses as text and
// tells no one, so a save would leave that out without a word.
import { GTTagInput } from '@grundtone/vue'
import { tagTexts } from '~/utils/grundtoneTexts'

defineProps<{ errorText?: string; disabled?: boolean }>()
const codes = defineModel<string[]>({ required: true })
const { t } = useT()
</script>

<template>
  <GTTagInput
    v-model="codes"
    v-bind="tagTexts(t)"
    :separator="/[,;\s]+/"
    :label="t('Languages')"
    placeholder="da, en"
    :help-text="t('Language codes with commas between.')"
    :error-text="errorText"
    :disabled="disabled"
  />
</template>
