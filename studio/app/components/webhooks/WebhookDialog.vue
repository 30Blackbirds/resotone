<script setup lang="ts">
// Adds or changes a webhook (US-R330, US-R332). The kind says what is sent and
// stays as it was made. The value of an extra header is write-only: the server
// returns only the end of it, and wants it again when the address moves to
// another host.
import { GTAlert, GTButton, GTCheckbox, GTInput, GTModal, GTPasswordInput, GTSelect } from '@grundtone/vue'
import { errorText } from '~/utils/errorText'
import { emptyForm, eventLabel, formFrom, needsHeaderAgain, toInput, type WebhookBodyMode, type WebhookList, type WebhookTarget, type WebhookWithSecret } from '~/utils/webhooks'

const props = defineProps<{ /** The one to change; none for a new one. */ target?: WebhookTarget; list: WebhookList; types: string[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ saved: [webhook: WebhookWithSecret] }>()
const { t } = useT()
const api = useResonans()

const form = ref(emptyForm())
type Field = 'name' | 'url' | 'events' | 'headerName' | 'headerValue'
const errors = ref<Partial<Record<Field, string>>>({})
const failed = ref('')
const busy = ref(false)
watch(open, (o) => {
  if (!o) return
  form.value = props.target ? formFrom(props.target) : emptyForm()
  errors.value = {}
  failed.value = ''
}, { immediate: true })

const kinds = computed<{ value: WebhookBodyMode; label: string; disabled?: boolean }[]>(() => [
  { value: 'empty', label: t('Build hook: a plain POST, for Vercel, Netlify, Cloudflare Pages or Coolify') },
  { value: 'json', label: t('Signed JSON: the change as JSON, signed with a secret'), disabled: !props.list.canStoreSecrets },
  { value: 'github_dispatch', label: t('GitHub workflow: starts one with repository_dispatch'), disabled: !props.list.canStoreSecrets },
])
const urlHelp = computed(() =>
  form.value.bodyMode === 'empty' ? t('In Vercel: Project settings, Git, Deploy Hooks') : form.value.bodyMode === 'github_dispatch' ? 'https://api.github.com/repos/…/dispatches' : '',
)
const headerAgain = computed(() => needsHeaderAgain(form.value, props.target))
const headerHelp = computed(() => {
  if (headerAgain.value) return t('Write the value again: it is not sent to another server or under another name than it was given for.')
  return props.target?.headerName && form.value.headerName ? t('Stored {hint}. Leave empty to keep it.', { hint: props.target.headerHint }) : ''
})
/** GitHub always needs its header; for the others it is behind Advanced. */
const advanced = computed(() => form.value.bodyMode === 'github_dispatch' || !!props.target?.headerName || !!props.target?.contentTypes.length)

const toggled = (list: string[], value: string, on: boolean) => (on ? [...list, value] : list.filter((x) => x !== value))

/** What is wrong before anything is sent. */
function check(): Partial<Record<Field, string>> {
  const f = form.value
  return {
    ...(!f.name.trim() && { name: t('Name is required') }),
    ...(!/^https?:\/\/./i.test(f.url.trim()) && { url: t('Use an https address') }),
    ...(!f.events.length && { events: t('Choose at least one event') }),
    ...(headerAgain.value && { headerValue: headerHelp.value }),
  }
}
async function show(found: Partial<Record<Field, string>>) {
  errors.value = found
  await nextTick()
  document.getElementById('webhook-form')?.querySelector<HTMLElement>('[aria-invalid="true"], .wd__events--wrong input')?.focus()
}

async function save() {
  if (busy.value) return
  failed.value = ''
  const found = check()
  if (Object.keys(found).length) return show(found)
  errors.value = {}
  busy.value = true
  try {
    const { id } = form.value
    const saved = id ? await api.updateWebhook(id, toInput(form.value)) : await api.createWebhook(toInput(form.value))
    track(id ? 'webhook.updated' : 'webhook.created', { kind: form.value.bodyMode })
    open.value = false
    emit('saved', saved)
  } catch (e) {
    // The API starts with the name of the field that is wrong.
    const said = String((e as { data?: { error?: string } }).data?.error ?? '')
    const field = /^(name|url|events|headerName|headerValue)\b/.exec(said)?.[1] as Field | undefined
    const text = said === 'url must be https' ? t('Use an https address') : errorText(t, e)
    if (field) await show({ [field]: text })
    else failed.value = text
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal v-model:open="open" size="lg" :title="target ? t('Edit webhook') : t('Add webhook')">
    <form id="webhook-form" class="wd" novalidate @submit.prevent="save">
      <GTInput v-model="form.name" name="webhook-name" :label="t('Name')" :placeholder="t('Vercel build')" required block autocomplete="off" :error-text="errors.name" />
      <GTSelect v-model="form.bodyMode" name="webhook-kind" placeholder="" :label="t('Kind')" :options="kinds" :disabled="!!target" :help-text="target ? t('The kind stays as it was made. Add another webhook for another kind.') : list.canStoreSecrets ? undefined : t('The server has no key for secrets (RESONANS_WEBHOOK_KEY), so only a build hook can be added.')" />
      <GTInput v-model="form.url" name="webhook-url" type="url" :label="t('URL')" placeholder="https://" required block autocomplete="off" spellcheck="false" :help-text="urlHelp" :error-text="errors.url" />
      <fieldset class="wd__group" :class="{ 'wd__events--wrong': errors.events }" :aria-describedby="errors.events ? 'webhook-events-error' : undefined">
        <legend>{{ t('When') }}</legend>
        <GTCheckbox v-for="e in list.events" :key="e" :model-value="form.events.includes(e)" :name="`event-${e}`" :label="eventLabel(t, e)" @update:model-value="(on: boolean) => (form.events = toggled(form.events, e, on))" />
        <p v-if="errors.events" id="webhook-events-error" class="wd__error" role="alert">{{ errors.events }}</p>
      </fieldset>
      <details class="wd__more" :open="advanced">
        <summary>{{ t('Advanced') }}</summary>
        <div class="wd">
          <fieldset v-if="types.length" class="wd__group">
            <legend>{{ t('Content types') }}</legend>
            <p class="rz-field__hint wd__hint">{{ t('None selected means every content type.') }}</p>
            <GTCheckbox v-for="c in types" :key="c" :model-value="form.contentTypes.includes(c)" :name="`webhook-type-${c}`" :label="c" @update:model-value="(on: boolean) => (form.contentTypes = toggled(form.contentTypes, c, on))" />
          </fieldset>
          <GTInput v-model="form.headerName" name="webhook-header-name" :label="t('Extra header name')" placeholder="Authorization" block autocomplete="off" spellcheck="false" :disabled="!list.canStoreSecrets" :help-text="t('For a service that needs a token in a header. Clear the name to remove the header.')" :error-text="errors.headerName" />
          <GTPasswordInput v-model="form.headerValue" name="webhook-header-value" :label="t('Extra header value')" autocomplete="new-password" :disabled="!list.canStoreSecrets || !form.headerName.trim()" :help-text="headerHelp" :error-text="errors.headerValue" :show-label="t('Show')" :hide-label="t('Hide')" />
        </div>
      </details>
      <GTAlert v-if="failed" variant="error" role="alert">{{ failed }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="outlined" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" type="submit" form="webhook-form" :loading="busy">{{ target ? t('Save') : t('Add webhook') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.wd {
  display: grid;
  gap: 16px;
}
.wd__group {
  display: grid;
  gap: 8px;
  margin: 0;
  padding: 0;
  border: 0;
}
.wd__group legend {
  padding: 0 0 4px;
  font-weight: 500;
}
.wd__hint {
  margin: 0;
}
.wd__error {
  margin: 0;
  color: var(--rz-danger);
}
.wd__more summary {
  cursor: pointer;
}
.wd__more[open] summary {
  margin-bottom: 12px;
}
</style>
