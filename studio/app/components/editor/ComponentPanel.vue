<script setup lang="ts">
// The panel an editor works in, for a page and for a global (US-R113, US-R115
// to US-R117): the fields of the selected component under where it is and what
// can be done to it, or the document's own fields; and the document's
// components at the bottom.
import { GTAlert, GTButton, GTIcon } from '@grundtone/vue'
import FieldForm from '~/components/editor/FieldForm.vue'
import SchemaField from '~/components/SchemaField.vue'
import { COMPONENT_EDITOR, type ComponentEditor } from '~/composables/useComponentEditor'
import { usePages } from '~/composables/usePages'
import { fieldLabel } from '~/utils/components'
import { fieldsOf } from '~/utils/editor/componentTree'
import { focusControl } from '~/utils/editor/focusField'
import { SELECTED_PATH } from '~/utils/fieldLayout'
import type { Field } from '~/composables/useResonans'

const props = withDefaults(
  defineProps<{
    editor: ComponentEditor
    fields: Field[]
    /** What the document is called, at the top of the path. */
    title: string
    /** Show translated fields in this language only. */
    locale?: string
    headingLevel?: 2 | 4
  }>(),
  { locale: undefined, headingLevel: 2 },
)
const { t } = useT()
provide(COMPONENT_EDITOR, {
  ...props.editor,
  // The new component is shown in this panel, ready to be filled in.
  async add(...what: Parameters<ComponentEditor['add']>) {
    props.editor.add(...what)
    await nextTick()
    focusControl(root.value?.querySelector<HTMLElement>('.cp__fields'))
  },
})
provide(SELECTED_PATH, props.editor.selectedPath)
// Every form shown here, one after another, shares one list of pages.
usePages()

const { selected, trail, blocked, deleted, components, canEdit } = props.editor

/** The list at the bottom: the document's first field with components. */
const main = computed(() => props.fields.find((f) => f.type === 'blocks'))
const ownFields = computed(() => props.fields.filter((f) => f !== main.value))

const root = useTemplateRef<HTMLElement>('root')
/** Gives the cursor to the first of these buttons that can take it: the one
 *  pressed may be gone or disabled by what it did. */
async function focusOn(...names: string[]) {
  await nextTick()
  for (const name of names) {
    const el = root.value?.querySelector<HTMLButtonElement>(`[data-act="${name}"]:not(:disabled)`)
    if (el) return el.focus()
  }
}
function move(by: -1 | 1) {
  props.editor.move(by)
  void focusOn(...(by < 0 ? ['up', 'down'] : ['down', 'up']))
}
function remove() {
  props.editor.remove()
  void focusOn(...(deleted.value ? ['undo'] : ['delete']))
}
function undoDelete() {
  props.editor.undoDelete()
  void focusOn('delete')
}

// The field in use is the selected one, on the page too.
function onFocus(e: FocusEvent) {
  const path = (e.target as HTMLElement | null)?.closest<HTMLElement>('[data-field-path]')?.dataset.fieldPath
  if (path) props.editor.pickField(path)
}
</script>

<template>
  <div ref="root" class="cp">
    <div role="status">
      <GTAlert v-if="deleted" variant="info" class="cp__said">
        {{ deleted }}
        <GTButton variant="link" size="sm" data-act="undo" @click="undoDelete">{{ t('Undo') }}</GTButton>
      </GTAlert>
    </div>

    <template v-if="selected">
      <nav class="cp__path" :aria-label="t('Path')">
        <button type="button" @click="editor.select('')">{{ title }}</button>
        <template v-for="p in trail" :key="p.key">
          <span aria-hidden="true"> / </span>
          <span v-if="p === selected" aria-current="true">{{ p.component._type }}</span>
          <button v-else type="button" @click="editor.select(p.key)">{{ p.component._type }}</button>
        </template>
      </nav>
      <div class="cp__head">
        <component :is="`h${headingLevel}`" class="cp__name">{{ selected.component._type }}</component>
        <div v-if="canEdit" role="group" :aria-label="selected.component._type" class="cp__acts">
          <GTButton variant="outlined" size="sm" data-act="up" :title="t('Move up')" :aria-label="t('Move up')" :disabled="selected.index === 0" @click="move(-1)"><GTIcon name="chevron-up" size="sm" /></GTButton>
          <GTButton variant="outlined" size="sm" data-act="down" :title="t('Move down')" :aria-label="t('Move down')" :disabled="selected.index === selected.siblings - 1" @click="move(1)"><GTIcon name="chevron-down" size="sm" /></GTButton>
          <GTButton variant="outlined" size="sm" :title="t('Duplicate')" :aria-label="t('Duplicate')" @click="editor.duplicate()"><GTIcon name="copy" size="sm" /></GTButton>
          <GTButton variant="outlined" size="sm" data-act="delete" :title="t('Delete')" :aria-label="t('Delete')" @click="remove"><GTIcon name="trash" size="sm" /></GTButton>
        </div>
      </div>
      <p role="alert" class="cp__blocked">{{ blocked }}</p>
      <FieldForm
        :key="selected.key"
        class="cp__fields"
        :fields="fieldsOf(selected.component._type, components)"
        :values="selected.component"
        :path="selected.path"
        :block-defs="components"
        :locale="locale"
        @focusin="onFocus"
        @update="editor.setField"
      />
    </template>
    <FieldForm
      v-else-if="ownFields.length"
      :fields="ownFields"
      :values="editor.body.value"
      :block-defs="components"
      :locale="locale"
      @focusin="onFocus"
      @update="editor.setField"
    />

    <div v-if="main" class="cp__body">
      <SchemaField
        :field="main"
        :path="main.name"
        :heading="t('{field} of {title}', { field: fieldLabel(main), title })"
        :model-value="editor.body.value[main.name]"
        :block-defs="components"
      />
    </div>
  </div>
</template>

<style scoped>
.cp {
  min-width: 0;
}
.cp__said {
  margin-bottom: 12px;
}
.cp__path {
  margin-bottom: 4px;
  font: 11px var(--rz-font-mono);
  color: var(--rz-text-muted);
  overflow-wrap: anywhere;
}
.cp__path button {
  padding: 4px 0;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.cp__path button:hover {
  color: var(--rz-text);
  text-decoration: underline;
}
.cp__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.cp__name {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.cp__acts {
  display: flex;
  gap: 4px;
}
.cp__blocked {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--rz-danger);
}
.cp__blocked:empty {
  display: none;
}
.cp__body {
  margin-top: 24px;
  padding-top: 16px;
  border-top: 1px solid var(--rz-border);
}
.cp__body:first-child,
.cp > [role='status']:empty + .cp__body {
  margin-top: 0;
  padding-top: 0;
  border-top: 0;
}
</style>
