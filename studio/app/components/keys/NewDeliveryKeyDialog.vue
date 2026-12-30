<script setup lang="ts">
// Makes a read-only key for the delivery API (US-R336): a name, what it reads,
// and an end date if it should have one. Then the same dialog shows the key,
// once: the server keeps only a hash, and closing the dialog forgets it here.
import { GTAlert, GTButton, GTCopyBox, GTDateInput, GTInput, GTModal, GTSelect, GTStack } from '@grundtone/vue'
import type { DeliveryAccess } from '~/utils/apiKeys'
import { accessLabel, keyRefusal } from '~/utils/apiKeys'
import { toInstant } from '~/utils/editor/schedule'
import { ownZone } from '~/utils/zonedTime'
import { copyTexts } from '~/utils/grundtoneTexts'

const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ created: [] }>()
const { t } = useT()

const name = ref('')
const access = ref<DeliveryAccess>('published')
const noDate = () => ({ day: '', month: '', year: '' })
const expires = ref(noDate())
const busy = ref(false)
const error = ref('')
const fresh = ref('')
const box = useTemplateRef<InstanceType<typeof GTCopyBox>>('box')

watch(open, () => {
  name.value = ''
  access.value = 'published'
  expires.value = noDate()
  error.value = ''
  fresh.value = ''
})

const accesses = computed(() => (['published', 'preview'] as const).map((value) => ({ value, label: accessLabel(t, value) })))

/** The end of the chosen day, undefined for no date, null for one that cannot be used. */
function expiry(): Date | undefined | null {
  const { day, month, year } = expires.value
  if (!day && !month && !year) return undefined
  const at = toInstant(expires.value, '23:59', ownZone())
  return at && at.getTime() > Date.now() ? at : null
}

async function create() {
  if (busy.value) return
  error.value = ''
  const at = expiry()
  if (!name.value.trim()) error.value = t('Give the key a name.')
  else if (at === null) error.value = t('Pick a date in the future, or leave it empty.')
  if (error.value) return
  busy.value = true
  try {
    const made = await useResonans().createApiKey({
      name: name.value.trim(),
      access: access.value,
      expiresAt: at?.toISOString(),
    })
    track('apikey.created', { access: access.value })
    fresh.value = made.key
    emit('created')
    await nextTick()
    box.value?.focus()
  } catch (e) {
    error.value = keyRefusal(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <!-- With the key on screen only Done closes it, so a stray click does not lose the key. -->
  <GTModal v-model:open="open" :persistent="!!fresh" :title="fresh ? t('Copy your key') : t('New key')">
    <GTCopyBox
      v-if="fresh"
      ref="box"
      :heading="t('You cannot see this again')"
      :value="fresh"
      :hint="t('Keep it on your server, where you keep other secrets.')"
      v-bind="copyTexts(t)"
    />
    <GTStack v-else id="new-delivery-key" as="form" novalidate @submit.prevent="create">
      <GTInput v-model="name" name="key-name" :label="t('Name')" :help-text="t('Say which site uses it.')" required block autocomplete="off" />
      <GTSelect v-model="access" placeholder="" name="key-access" :label="t('Access')" :options="accesses" />
      <GTDateInput
        v-model="expires"
        :label="t('Expires (optional)')"
        :help-text="t('Leave empty for a key that works until you revoke it.')"
        :day-label="t('Day')"
        :month-label="t('Month')"
        :year-label="t('Year')"
      />
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </GTStack>
    <template #footer>
      <GTButton v-if="fresh" variant="primary" @click="open = false">{{ t('Done') }}</GTButton>
      <template v-else>
        <GTButton variant="outlined" @click="open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" type="submit" form="new-delivery-key" :loading="busy">{{ t('Create') }}</GTButton>
      </template>
    </template>
  </GTModal>
</template>
