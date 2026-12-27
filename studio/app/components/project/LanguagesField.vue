<script setup lang="ts">
// The language codes of a project (US-R043), typed or pasted. What is no
// language code stays as text with the reason under it: whoever saves waits
// until there is none left (`v-model:text`), or it would be left out without a
// word. How many there may be is for the API to say.
import { GTTagInput } from '@grundtone/vue'
import { tagTexts } from '~/utils/grundtoneTexts'
import { languageCodesOnly } from '~/utils/projects'

defineProps<{ errorText?: string; disabled?: boolean }>()
const codes = defineModel<string[]>({ required: true })
/** What is typed and not a language code yet. */
const text = defineModel<string>('text', { default: '' })
const { t } = useT()
/** As the API checks them (internal/settings, ValidLocale). */
const LANGUAGE_TAG = /^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){0,3}$/
</script>

<template>
  <GTTagInput
    v-model="codes"
    v-model:text="text"
    v-bind="tagTexts(t)"
    :separator="/[,;\s]+/"
    :validate="(code: string) => (LANGUAGE_TAG.test(code) ? undefined : languageCodesOnly(t))"
    :label="t('Languages')"
    placeholder="da, en"
    :help-text="t('Language codes with commas between.')"
    :error-text="errorText"
    :disabled="disabled"
  />
</template>
