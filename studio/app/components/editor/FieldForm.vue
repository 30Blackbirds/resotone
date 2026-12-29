<script setup lang="ts">
// The fields of a page or a component as an editor fills them in: in the
// developer's order, with a tab per group (US-R238), half-width fields side by
// side (US-R239), and a field that waits for another shown as soon as that one
// is filled in (US-R241). Used for pages, global settings and components
// inside either, so all of them follow the same settings.
import { GTTabPanel, GTTabs } from '@grundtone/vue'
import SchemaField from '~/components/SchemaField.vue'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTargets } from '~/composables/useTargets'
import { SELECTED_PATH, groupFields, groupLabel, groupOf, visibleFields } from '~/utils/fieldLayout'
import type { BlockType, Field } from '~/composables/useResonans'

const props = defineProps<{
  fields: Field[]
  values: Record<string, unknown>
  blockDefs?: BlockType[]
  /** Where these fields sit in the document's body; empty at the top. */
  path?: string
}>()
const emit = defineEmits<{ update: [name: string, value: unknown] }>()

const { t } = useT()
const { main } = useContentLanguages()
// Every link and reference in here, however deep, shares what is read of them.
useTargets()

const shown = computed(() => visibleFields(props.fields, props.values, main.value))
const groups = computed(() => groupFields(shown.value))
// The tabs' ids are this form's own, by the group's place among all of them:
// forms sit inside each other, and a group may be called anything.
const uid = useId()
const idOf = (name: string) => `${uid}-${groupFields(props.fields).findIndex((g) => g.name === name)}`
const tabs = computed(() => groups.value.map((g) => ({ id: idOf(g.name), label: groupLabel(t, g.name) })))

// Whether there are tabs is settled by all the fields, not by those shown now:
// the form must not be drawn anew, and the cursor lost, when a field appears.
const tabbed = computed(() => groupFields(props.fields).length > 1)

const chosen = ref('')
const choose = (id: string) => (chosen.value = id)
const tab = computed(() => (tabs.value.some((x) => x.id === chosen.value) ? chosen.value : (tabs.value[0]?.id ?? '')))

const pathOf = (f: Field) => (props.path ? `${props.path}.${f.name}` : f.name)

// A field picked elsewhere (the preview, a problem to fix) is in some tab:
// that tab opens, also when this form is drawn because the tab around it did.
const selected = inject(SELECTED_PATH, ref<string | null>(null))
watch(
  selected,
  (at) => {
    const f = at && props.fields.find((x) => at === pathOf(x) || at.startsWith(`${pathOf(x)}.`))
    if (f) choose(idOf(groupOf(f)))
  },
  { immediate: true },
)
</script>

<template>
  <div class="ff">
    <component :is="tabbed ? GTTabs : 'div'" v-bind="tabbed ? { modelValue: tab, tabs, ariaLabel: t('Groups'), 'onUpdate:modelValue': choose } : {}">
      <component :is="tabbed ? GTTabPanel : 'div'" v-for="g in groups" :id="tabbed ? idOf(g.name) : undefined" :key="g.name">
        <div class="ff__grid">
          <SchemaField
            v-for="f in g.fields"
            :key="f.name"
            :class="{ 'ff__half': f.width === 'half' }"
            :field="f"
            :path="pathOf(f)"
            :block-defs="blockDefs ?? []"
            :model-value="values[f.name]"
            @update:model-value="(v: unknown) => emit('update', f.name, v)"
          />
        </div>
      </component>
    </component>
  </div>
</template>

<style scoped>
/* The panel's own width decides, not the window's: the form is in a column. */
.ff {
  container-type: inline-size;
}
.ff__grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 16px;
}
.ff__grid > * {
  grid-column: 1 / -1;
}
.ff__grid > .ff__half {
  grid-column: auto;
}
@container (max-width: 400px) {
  .ff__grid > .ff__half {
    grid-column: 1 / -1;
  }
}
</style>
