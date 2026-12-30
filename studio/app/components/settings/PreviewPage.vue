<script setup lang="ts">
// Preview (US-R311): the named addresses the editor can show the site from. The
// first is shown until a person picks another. One Save for the page: until
// then nothing is changed, so taking an address away asks nothing.
import { GTAlert, GTEmptyState, GTIcon, GTIconButton, GTTable } from '@grundtone/vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import { usePreviewAddresses } from '~/composables/usePreviewAddresses'
import { addressProblems, namesPage, type AddressProblem, type PreviewAddress } from '~/utils/editor/previewAddress'
import { apiError } from '~/utils/editor/errors'
import { mayChange } from '~/utils/settingsPages'

interface Row extends PreviewAddress {
  id: number
}

const { t } = useT()
const ws = useWorkspace()
const canEdit = computed(() => mayChange('preview', ws.role.value))
const { data } = await usePreviewAddresses()

let ids = 0
const row = (a: PreviewAddress): Row => ({ id: ids++, name: a.name, url: a.url })
const rows = ref<Row[]>([])
const plain = (all: PreviewAddress[]) => all.map(({ name, url }) => ({ name, url }))
const dirty = computed(() => JSON.stringify(plain(rows.value)) !== JSON.stringify(plain(data.value?.addresses ?? [])))
watch(data, (d) => (rows.value = (d?.addresses ?? []).map(row)), { immediate: true })

const columns = computed(() => [
  { key: 'name', label: t('Name'), width: '30%' },
  { key: 'url', label: t('URL') },
  ...(canEdit.value ? [{ key: 'actions', label: t('Actions'), labelHidden: true, width: '48px' }] : []),
])

const root = useTemplateRef<HTMLElement>('root')
const uid = useId()
const box = (id: number, field: 'name' | 'url') => root.value?.querySelector<HTMLInputElement>(`#${CSS.escape(`${uid}-${field}-${id}`)}`)
async function add() {
  const made = row({ name: '', url: '' })
  rows.value.push(made)
  await nextTick()
  box(made.id, 'name')?.focus()
}
async function remove(id: number) {
  rows.value = rows.value.filter((r) => r.id !== id)
  // The button that had the focus is gone.
  await nextTick()
  root.value?.querySelector<HTMLElement>('.rz-addrow')?.focus()
}
function edit(id: number, field: 'name' | 'url', e: Event) {
  const at = rows.value.find((r) => r.id === id)!
  at[field] = (e.target as HTMLInputElement).value
  delete problems.value[`${field}-${id}`]
}

// --- saving -------------------------------------------------------------------
const problems = ref<Record<string, string>>({})
function why(p: string): string {
  const words: Record<AddressProblem, string> = {
    name_required: t('Give the address a name'),
    name_taken: t('Another address has this name'),
    no_token: t('Add {token}. The site needs it to show the draft'),
    not_https: t('Use https. http is for localhost only'),
    invalid_url: t('This is not an address with a fixed host'),
  }
  return words[p as AddressProblem] ?? ''
}
async function save() {
  const now = rows.value
  const found = addressProblems(now).flatMap((p, i) => (['name', 'url'] as const).filter((f) => p[f]).map((f) => [`${f}-${now[i]!.id}`, why(p[f])]))
  problems.value = Object.fromEntries(found)
  if (found.length) return false
  try {
    data.value = await useResonans().setPreviewAddresses(plain(now))
    track('project.preview_addresses_saved', { addresses: now.length })
    return true
  } catch (e) {
    const { code, data: said } = apiError(e)
    const at = now[Number(said.index)]
    const text = why(code)
    if (!at || !text) throw e
    problems.value = { [`${code === 'invalid_url' ? 'url' : 'name'}-${at.id}`]: text }
    return false
  }
}
</script>

<template>
  <SettingsPage
    page="preview"
    :title="t('Preview')"
    :lede="t('The editor shows the site from one of these addresses. Pick one in the editor')"
    :dirty="dirty"
    :problem="data ? '' : t('Could not load the preview addresses.')"
    :save="save"
  >
    <div v-if="data" ref="root" class="pa">
      <GTAlert v-if="canEdit && !data.tokensReady" variant="warning">{{ t('The server has no preview key (RESONANS_PREVIEW_SECRET), so the preview cannot open.') }}</GTAlert>
      <div class="rz-tablebox">
        <GTEmptyState v-if="!rows.length" :heading-level="3" :title="t('No preview address yet')" :text="canEdit ? t('Add one so editors can see drafts on the site.') : t('An Admin or a Developer can set one.')" />
        <GTTable v-else :columns="columns" :rows="rows as unknown as Record<string, unknown>[]" :caption="t('Preview addresses')" variant="borderless" density="compact" responsive>
          <template v-for="f in (['name', 'url'] as const)" :key="f" #[`cell-${f}`]="{ row: r }">
            <span v-if="!canEdit" :class="{ pa__mono: f === 'url' }">{{ r[f] }}</span>
            <div v-else class="pa__cell">
              <input
                :id="`${uid}-${f}-${r.id}`"
                class="rz-input"
                :class="{ pa__mono: f === 'url' }"
                :name="`preview-${f}`"
                type="text"
                autocomplete="off"
                :spellcheck="false"
                :maxlength="f === 'name' ? 60 : 2000"
                :aria-label="f === 'name' ? t('Name') : t('URL')"
                :aria-invalid="problems[`${f}-${r.id}`] ? true : undefined"
                :aria-describedby="problems[`${f}-${r.id}`] || f === 'url' ? `${uid}-${f}-${r.id}-note` : undefined"
                :value="r[f]"
                @input="edit(r.id as number, f, $event)"
              />
              <p v-if="problems[`${f}-${r.id}`]" :id="`${uid}-${f}-${r.id}-note`" class="pa__note pa__note--error">{{ problems[`${f}-${r.id}`] }}</p>
              <p v-else-if="f === 'url'" :id="`${uid}-${f}-${r.id}-note`" class="pa__note" aria-live="polite">
                <template v-if="r.url && !namesPage(String(r.url))">
                  <GTIcon name="alert-triangle" size="sm" />
                  {{ t('The address has no {path} or {slug}, so the editor cannot open a page') }}
                </template>
              </p>
            </div>
          </template>
          <template #cell-actions="{ row: r }">
            <GTIconButton class="pa__remove" icon="close" variant="unstyled" size="sm" :label="t('Remove {name}', { name: String(r.name) || t('the new address') })" @click="remove(r.id as number)" />
          </template>
        </GTTable>
        <button v-if="canEdit" type="button" class="rz-addrow" @click="add"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add preview URL') }}</button>
      </div>
      <p v-if="canEdit" class="rz-field__hint pa__hint">
        {{ t('The first address is shown until a person picks another.') }}
        {{ t('Placeholders:') }} <code>{path}</code> <code>{type}</code> <code>{slug}</code> <code>{locale}</code> {{ t('and') }}
        <code>{token}</code> {{ t('(required). https only; http only for localhost.') }}
      </p>
    </div>
  </SettingsPage>
</template>

<style scoped>
.pa {
  display: grid;
  gap: 16px;
}
/* A row stays in line when one of its boxes has a note under it. */
.pa :deep(td) {
  vertical-align: top;
}
.pa :deep(.pa__remove) {
  margin-top: 6px;
}
.pa__mono {
  font-family: var(--rz-font-mono);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.pa__cell {
  width: 100%;
}
.pa__note {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 4px 0 0;
  font-size: 13px;
  text-align: left;
}
.pa__note:empty {
  display: none;
}
.pa__note--error {
  color: var(--rz-danger);
}
.pa__hint {
  margin: 0;
}
</style>
