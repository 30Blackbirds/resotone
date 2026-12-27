<script setup lang="ts">
// What a link in a text goes to (US-R118): an address, or a page of the
// project, which is kept by its id. The value is that of a Link field.
import { GTAlert, GTButton, GTModal, GTStack } from '@grundtone/vue'
import LinkField from '~/components/editor/LinkField.vue'
import { isSafeAddress, type Obj } from '~/utils/richText/portableText'

const props = defineProps<{ open: boolean; /** The link that is there, if any. */ link: Obj | null }>()
const emit = defineEmits<{ close: []; save: [link: Obj]; remove: [] }>()
const { t } = useT()

const FIELD = { name: 'link', type: 'link' as const, linkKinds: ['url', 'page'], newTab: true }
const value = ref<Obj>({})
const wrong = ref(false)
watch(
  () => props.open,
  (open) => {
    if (!open) return
    wrong.value = false
    const { kind = 'url', target = props.link?.href ?? '', newTab } = props.link ?? {}
    value.value = { kind, target, ...(newTab ? { newTab } : {}) }
  },
  { immediate: true },
)

function save() {
  let target = String(value.value.target ?? '').trim()
  if (value.value.kind === 'url') {
    // "example.com" is what people type.
    if (/^[^\s:/@]+\.[^\s:@]+$/.test(target)) target = `https://${target}`
    else if (/^[^\s:/@]+@[^\s:/@]+$/.test(target)) target = `mailto:${target}`
  }
  wrong.value = value.value.kind === 'url' ? !isSafeAddress(target) : !target
  if (!wrong.value) emit('save', { ...value.value, target })
}
</script>

<template>
  <GTModal :open="open" :title="t('Link')" @update:open="(v: boolean) => !v && emit('close')">
    <GTStack as="form" novalidate @submit.prevent="save">
      <GTAlert v-if="wrong" variant="error" role="alert">
        {{ value.kind === 'url' ? t('Write an address that starts with https://, http:// or mailto:') : t('Choose what the link goes to.') }}
      </GTAlert>
      <LinkField :field="FIELD" :name="t('Link to')" :model-value="value" @update:model-value="value = { ...$event }" />
    </GTStack>
    <template #footer>
      <GTButton v-if="link" variant="link" @click="emit('remove')">{{ t('Remove link') }}</GTButton>
      <GTButton variant="outlined" @click="emit('close')">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" @click="save">{{ t('Save link') }}</GTButton>
    </template>
  </GTModal>
</template>
