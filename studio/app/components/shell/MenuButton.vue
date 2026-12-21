<script setup lang="ts">
// A menu bar button and its drop-down menu: a heading, items in groups with a
// line between groups, an icon, a check on the current item, a hint at the
// right, and a footer line.
//
// TODO(grundtone): GTOverflowMenu (3.8.0) has the trigger slot, groups,
// icons, hints, footer and link items, but its open state is its own: the
// menu bar needs one menu open at a time (useShell().menu), and Esc must
// close the menu before the overlay under it. Both wait for GTMenuBar
// (grundtone#410), which is not released.
//
// Keyboard (WAI-ARIA menu button): Enter, Space or ↓ opens and focuses the
// first item; ↑ ↓ Home End move; Esc closes and returns focus to the button,
// without reaching the overlay under it (US-R101: a menu closes before the
// overlay); Tab closes.
import { GTIcon } from '@grundtone/vue'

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
    align?: 'start' | 'end'
    /** The button is an icon only, outlined while open. */
    iconOnly?: boolean
  }>(),
  { heading: undefined, align: 'start', iconOnly: false },
)
const emit = defineEmits<{ select: [entry: MenuEntry] }>()

const shell = useShell()
const open = computed(() => shell.menu.value === props.menuId)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)
const list = ref<HTMLElement | null>(null)
const uid = useId()

/** The entries, with a separator before each new group. */
const rows = computed(() =>
  props.items.map((item, i) => ({ item, lineBefore: i > 0 && item.group !== props.items[i - 1]!.group })),
)

function itemEls(): HTMLElement[] {
  return Array.from(list.value?.querySelectorAll<HTMLElement>('[role^="menuitem"]') ?? [])
}

async function show(focus: 'first' | 'last' = 'first') {
  shell.menu.value = props.menuId
  await nextTick()
  const els = itemEls()
  ;(focus === 'first' ? els[0] : els[els.length - 1])?.focus()
}

function hide(returnFocus = true) {
  if (shell.menu.value === props.menuId) shell.menu.value = null
  if (returnFocus) button.value?.focus()
}

function toggle() {
  if (open.value) hide()
  else void show()
}

function onButtonKey(e: KeyboardEvent) {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    void show(e.key === 'ArrowDown' ? 'first' : 'last')
  }
}

function onMenuKey(e: KeyboardEvent) {
  const els = itemEls()
  const at = els.indexOf(document.activeElement as HTMLElement)
  const to = (i: number) => {
    e.preventDefault()
    els[(i + els.length) % els.length]?.focus()
  }
  if (e.key === 'ArrowDown') to(at + 1)
  else if (e.key === 'ArrowUp') to(at - 1)
  else if (e.key === 'Home') to(0)
  else if (e.key === 'End') to(els.length - 1)
  else if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    hide()
  } else if (e.key === 'Tab') hide(false)
}

function choose(entry: MenuEntry) {
  hide(false)
  emit('select', entry)
}

// A click anywhere else closes the menu.
function onPointerDown(e: PointerEvent) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) hide(false)
}
onMounted(() => document.addEventListener('pointerdown', onPointerDown))
onBeforeUnmount(() => document.removeEventListener('pointerdown', onPointerDown))
</script>

<template>
  <div ref="root" class="rz-menu">
    <button
      ref="button"
      type="button"
      class="rz-mi"
      :class="{ 'rz-mi--icon': iconOnly, on: open && iconOnly }"
      aria-haspopup="menu"
      :aria-expanded="open"
      :aria-controls="open ? `${uid}-menu` : undefined"
      :aria-label="iconOnly ? label : undefined"
      :title="iconOnly ? label : undefined"
      @click="toggle"
      @keydown="onButtonKey"
    >
      <slot name="trigger" />
    </button>
    <div
      v-if="open"
      :id="`${uid}-menu`"
      ref="list"
      class="rz-dmenu animate-rise"
      :class="`rz-dmenu--${align}`"
      role="menu"
      :aria-label="label"
      @keydown="onMenuKey"
    >
      <div v-if="heading" class="rz-dmenu__lbl" aria-hidden="true">{{ heading }}</div>
      <template v-for="{ item, lineBefore } in rows" :key="item.id">
        <hr v-if="lineBefore" role="separator" />
        <a
          v-if="item.href"
          :href="item.href"
          :target="item.href.startsWith('mailto:') ? undefined : '_blank'"
          rel="noopener noreferrer"
          role="menuitem"
          tabindex="-1"
          class="rz-dmenu__item"
          @click="choose(item)"
        >
          <GTIcon v-if="item.icon" :name="item.icon" size="sm" />
          <span v-else class="rz-dmenu__blank" />
          <span class="rz-dmenu__text">{{ item.label }}</span>
          <span v-if="item.hint" class="rz-dmenu__hint">{{ item.hint }}</span>
        </a>
        <button
          v-else
          type="button"
          :role="item.checked === undefined ? 'menuitem' : 'menuitemradio'"
          :aria-checked="item.checked === undefined ? undefined : item.checked"
          tabindex="-1"
          class="rz-dmenu__item"
          @click="choose(item)"
        >
          <GTIcon v-if="item.checked" name="check" size="sm" />
          <GTIcon v-else-if="item.icon" :name="item.icon" size="sm" />
          <span v-else class="rz-dmenu__blank" />
          <span class="rz-dmenu__text">{{ item.label }}</span>
          <span v-if="item.hint" class="rz-dmenu__hint">{{ item.hint }}</span>
        </button>
      </template>
      <div v-if="$slots.footer" class="rz-dmenu__foot">
        <slot name="footer" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.rz-menu {
  position: relative;
  display: inline-flex;
}
.rz-dmenu {
  position: absolute;
  top: calc(100% + 4px);
  min-width: 224px;
  background: var(--rz-surface);
  border: 1px solid var(--rz-ink);
  border-radius: 6px;
  box-shadow: var(--shadow-hard);
  padding: 4px;
  z-index: var(--z-dropdown);
}
.rz-dmenu--start {
  left: 0;
}
.rz-dmenu--end {
  right: 0;
}
.rz-dmenu__lbl {
  font-size: 12px;
  color: var(--rz-text-muted);
  padding: 8px 8px 4px;
}
.rz-dmenu hr {
  border: 0;
  border-top: 1px solid var(--rz-border);
  margin: 4px 0;
}
.rz-dmenu__item {
  width: 100%;
  height: 32px;
  display: flex;
  align-items: center;
  gap: 8px;
  background: none;
  border: 0;
  padding: 0 8px;
  border-radius: 4px;
  text-align: left;
  font: inherit;
  color: var(--rz-text);
  text-decoration: none;
  cursor: pointer;
  white-space: nowrap;
}
.rz-dmenu__item:hover,
.rz-dmenu__item:focus-visible {
  background: var(--rz-selection);
  color: var(--rz-on-selection);
}
.rz-dmenu__item:focus-visible {
  outline-offset: -2px;
}
.rz-dmenu__text {
  flex: 1;
}
.rz-dmenu__hint {
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
.rz-dmenu__item:hover .rz-dmenu__hint,
.rz-dmenu__item:focus-visible .rz-dmenu__hint {
  color: inherit;
}
.rz-dmenu__blank {
  width: 16px;
  flex: none;
}
.rz-dmenu__foot {
  border-top: 1px solid var(--rz-border);
  margin-top: 4px;
  padding: 8px 8px 4px;
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
</style>
