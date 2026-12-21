<script setup lang="ts">
// A menu bar button and its drop-down menu: GTOverflowMenu, open one at a
// time (useShell().menu) and dressed as the menu bar's. The keyboard is
// GTOverflowMenu's (WAI-ARIA menu button); Esc closes the menu without
// reaching the overlay under it (US-R101).
//
// Not GTMenuBar: that is a bar of menus only, and this bar also holds links,
// section buttons and the search between its menus.
import { GTOverflowMenu, type OverflowMenuGroup, type OverflowMenuItem } from '@grundtone/vue'

export interface MenuEntry {
  id: string
  label: string
  icon?: string
  /** Entries of one group sit together, a line between groups. */
  group?: string
  /** true: the current one, with a check; false: room for the check. */
  checked?: boolean
  /** Grey text at the right: a count or a key. */
  hint?: string
  /** A link opened in a new tab (or the mail program), not an action. */
  href?: string
}

const props = withDefaults(
  defineProps<{
    /** Which menu this is; one menu is open at a time (useShell().menu). */
    menuId: string
    /** The menu's accessible name, and the button's when it shows no text. */
    label: string
    heading?: string
    items: MenuEntry[]
    align?: 'left' | 'right'
    /** The button is an icon only, outlined while open. */
    iconOnly?: boolean
  }>(),
  { heading: undefined, align: 'left', iconOnly: false },
)
const emit = defineEmits<{ select: [entry: MenuEntry] }>()

const shell = useShell()
const open = computed({
  get: () => shell.menu.value === props.menuId,
  set: (v) => {
    if (v) shell.menu.value = props.menuId
    else if (open.value) shell.menu.value = null
  },
})

const toItem = (e: MenuEntry): OverflowMenuItem => ({
  value: e.id,
  label: e.label,
  icon: e.icon,
  checked: e.checked,
  hint: e.hint,
  href: e.href,
  target: e.href && !e.href.startsWith('mailto:') ? '_blank' : undefined,
})

/** The entries as GTOverflowMenu's groups, the heading over the first. */
const groups = computed<OverflowMenuGroup[]>(() => {
  const out: OverflowMenuGroup[] = []
  props.items.forEach((entry, i) => {
    if (!i || entry.group !== props.items[i - 1]!.group) out.push({ label: i ? undefined : props.heading, items: [] })
    out.at(-1)!.items.push(toItem(entry))
  })
  return out
})

function choose(item: OverflowMenuItem) {
  const entry = props.items.find((e) => e.id === item.value)
  if (entry) emit('select', entry)
}
</script>

<template>
  <GTOverflowMenu
    v-model:open="open"
    class="rz-menu"
    :class="{ 'rz-menu--icon': iconOnly }"
    :groups="groups"
    :align="align"
    @select="choose"
    @keydown.tab="open = false"
  >
    <template #trigger>
      <span class="rz-menu__trigger" :title="iconOnly ? label : undefined">
        <slot name="trigger" />
        <span v-if="iconOnly" class="rz-visually-hidden">{{ label }}</span>
      </span>
    </template>
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </GTOverflowMenu>
</template>

<style scoped>
/* The button, as .rz-mi draws the bar's other items (theme.css). */
.rz-menu :deep(.gt-overflow-menu__trigger) {
  height: 28px;
  min-width: 0;
  min-height: 0;
  padding: 0;
  border: 1px solid transparent;
  border-radius: 4px;
  font: inherit;
  font-weight: 500;
  color: var(--rz-text);
  white-space: nowrap;
}
.rz-menu :deep(.gt-overflow-menu__trigger:hover) {
  background: var(--rz-surface-2);
}
.rz-menu__trigger {
  height: 100%;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px;
}
.rz-menu--icon :deep(.gt-overflow-menu__trigger) {
  width: 28px;
  color: var(--rz-text-muted);
}
.rz-menu--icon .rz-menu__trigger {
  padding: 0;
}
.rz-menu--icon.gt-overflow-menu--open :deep(.gt-overflow-menu__trigger) {
  border-color: var(--rz-ink);
  background: var(--rz-selection-soft);
  color: var(--rz-ink);
}

/* The panel: a small window with the ink outline and the hard shadow. */
.rz-menu :deep(.gt-overflow-menu__panel) {
  /* GTOverflowMenu sets its gap inline; the panel hangs from the bar's lower edge. */
  margin-top: 4px !important;
  min-width: 224px;
  padding: 4px;
  border-color: var(--rz-ink);
  border-radius: 6px;
  box-shadow: var(--shadow-hard);
  animation: gt-rise var(--rise-duration) var(--ease-out);
}
.rz-menu :deep(.gt-overflow-menu__list) {
  padding: 0;
}
.rz-menu :deep(.gt-overflow-menu__group-label) {
  padding: 8px 8px 4px;
  font-size: 12px;
  font-weight: 400;
  color: var(--rz-text-muted);
}
.rz-menu :deep(.gt-overflow-menu__separator) {
  margin: 4px 0;
  border-color: var(--rz-border);
}
.rz-menu :deep(.gt-overflow-menu__link) {
  height: 32px;
  gap: 8px;
  padding: 0 8px;
  border-radius: 4px;
  font: inherit;
}
.rz-menu :deep(.gt-overflow-menu__link:is(:hover, :focus-visible)) {
  background: var(--rz-selection);
  color: var(--rz-on-selection);
}
/* The check and an item's icon share one column. */
.rz-menu :deep(.gt-overflow-menu__checkmark) {
  width: 16px;
  text-align: center;
}
.rz-menu :deep(.gt-overflow-menu__checkmark:has(+ .gt-overflow-menu__icon)) {
  display: none;
}
.rz-menu :deep(.gt-overflow-menu__hint) {
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
.rz-menu :deep(.gt-overflow-menu__link:is(:hover, :focus-visible) .gt-overflow-menu__hint) {
  color: inherit;
}
.rz-menu :deep(.gt-overflow-menu__footer) {
  margin-top: 4px;
  padding: 8px 8px 4px;
  border-color: var(--rz-border);
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
</style>
