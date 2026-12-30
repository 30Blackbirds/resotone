<script setup lang="ts">
// The frame of a page of Project settings (US-R321): its name, one Save for
// all that is changed on it, and what came of it. A page with buttons of its
// own has no `save`. Leaving with changes that are not saved asks first.
import { GTAlert, GTButton, GTCluster, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import { useOverlayDirty } from '~/composables/useLeaveGuard'
import { errorText } from '~/utils/errorText'
import { mayChange, whoMayChange, type SettingsPageId } from '~/utils/settingsPages'

const props = defineProps<{
  page: SettingsPageId
  title: string
  lede?: string
  /** Something is changed and not saved. */
  dirty?: boolean
  /** Why the page could not be read: then there is nothing to change. */
  problem?: string
  /** What the page is set to, in words. It is what a person who may not change
   *  the page sees, in place of the fields. Empty until it is read. */
  values?: { label: string; value: string }[]
  /** Checks what is typed and asks what has to be asked first; false saves nothing. */
  confirm?: () => boolean | Promise<boolean>
  /** Saves what is changed. False when a field says what is wrong; a text, or
   *  what it throws, is said over the page. What was typed stays either way. */
  save?: () => Promise<boolean | string>
}>()
const { t } = useT()
const ws = useWorkspace()
const canChange = computed(() => mayChange(props.page, ws.role.value))

const overlayDirty = useOverlayDirty()
watch(() => !!props.dirty, (d) => {
  overlayDirty.value = d
  if (d) note.value = ''
}, { flush: 'sync' })
onBeforeUnmount(() => (overlayDirty.value = false))

const saving = ref(false)
const failed = ref('')
const note = ref('')
const root = useTemplateRef<HTMLElement>('root')
let busy = false
async function toWrongField() {
  await nextTick()
  root.value?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
}
async function submit() {
  if (!props.save || !props.dirty || busy) return
  busy = true
  failed.value = note.value = ''
  try {
    if (props.confirm && !(await props.confirm())) return await toWrongField()
    saving.value = true
    const done = await props.save()
    if (done === true) {
      note.value = t('Saved')
      track('project.settings_saved', { page: props.page })
    } else if (done) failed.value = done
    else await toWrongField()
  } catch (e) {
    failed.value = errorText(t, e)
  } finally {
    busy = saving.value = false
  }
}
if (props.save) useEditorCommands().register({ save: () => (canChange.value ? submit() : false) })
</script>

<template>
  <section ref="root" class="sp" :aria-label="title">
    <GTCluster as="header" align="start" justify="between">
      <div class="sp__name">
        <h2 class="sp__title">{{ title }}</h2>
        <p v-if="lede" class="sp__lede">{{ lede }}</p>
      </div>
      <div v-if="save && canChange && !problem" class="sp__save">
        <span role="status" class="rz-field__hint">{{ note }}</span>
        <GTButton variant="primary" :disabled="!dirty" :loading="saving" @click="submit">{{ t('Save') }}</GTButton>
      </div>
    </GTCluster>
    <GTAlert v-if="problem || failed" variant="error" role="alert">{{ problem || failed }}</GTAlert>
    <template v-if="!problem">
      <p v-if="!canChange" class="sp__lede">{{ whoMayChange(t, page) }}</p>
      <GTSummaryList v-if="values && !canChange">
        <GTSummaryItem v-for="v in values" :key="v.label" :label="v.label">{{ v.value }}</GTSummaryItem>
      </GTSummaryList>
      <slot v-else :can-change="canChange" />
    </template>
  </section>
</template>

<style scoped>
.sp {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 16px;
  padding: 20px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-bg);
}
.sp__name {
  flex: 1 1 200px;
}
.sp__title {
  margin: 0;
}
.sp__lede {
  margin: 4px 0 0;
  color: var(--rz-text-muted);
}
.sp__save {
  display: flex;
  align-items: center;
}
.sp__save > :first-child:not(:empty) {
  margin-right: 12px;
}
</style>
