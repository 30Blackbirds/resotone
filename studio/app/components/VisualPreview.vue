<script setup lang="ts">
// VisualPreview — the preview pane of visual editing (prototype:
// docs/design/resotone/prototypes/preview-split-screen.html, #4). It loads the
// tenant's frontend in draft mode (with a short-lived token), pushes the
// envelope of the UNSAVED body into it on every edit, and exchanges the selected
// element both ways. All postMessage traffic is pinned to one origin — the one
// the server derived from the address that is shown — in both directions. A
// project can have several addresses; each person picks theirs (US-R312).
//
// Without a preview address it shows the FALLBACK preview (utils/fallbackPreview):
// a generic, schema-driven render of the same envelope in a sandboxed srcdoc
// iframe with an opaque origin — so every space gets a preview before its site
// integrates the bridge.
import type { BlockType, Field, PreviewAddresses } from '~/composables/useResonans'
import { buildSrcdoc, renderBody } from '~/utils/fallbackPreview'
import { GTAlert, GTButton, GTCard, GTCheckbox, GTEmptyState, GTIcon, GTIconButton, GTSelect } from '@grundtone/vue'
import { BRIDGE_V2, BRIDGE_VERSION, FROM_STUDIO, parseBridgeMessage } from '~/utils/visualEditing'
import { errorText } from '~/utils/errorText'
import { track } from '~/utils/telemetry'
import { Heartbeat } from '~/utils/editor/heartbeat'
import { chooseAddress, chosenAddress, fillAddress, sitePath } from '~/utils/editor/previewAddress'
import { SiteAnswer, siteAnswers } from '~/utils/editor/siteAnswer'
import { mayChange } from '~/utils/settingsPages'

const props = defineProps<{
  /** The project's addresses; null when they could not be read. */
  preview: PreviewAddresses | null
  /** The page is the front page of the site. */
  home?: boolean
  type: string
  slug: string
  locale: string
  envelope: Record<string, unknown> | null
  // Envelope path of the element selected in the editor (null = none).
  selected: string | null
  // Schema of the document, for the fallback renderer.
  docFields: Field[]
  blockDefs: BlockType[]
  // The selected component's _key, for a v2 bridge (US-R112).
  selectedKey?: string
  // Whether the person may change the page, so may type on it (US-R114).
  canEdit?: boolean
  /** The preview has the whole editor to itself; Esc gives the panels back. */
  fullscreen?: boolean
}>()
const emit = defineEmits<{
  select: [path: string, key?: string]
  selectKey: [key: string]
  text: [path: string, value: string]
  'update:fullscreen': [on: boolean]
}>()

const { t } = useT()
const { previewToken } = useResonans()
const shell = useShell()
const ws = useWorkspace()
const project = ws.project.value?.id ?? ''

// --- the address --------------------------------------------------------------
const addresses = computed(() => props.preview?.addresses ?? [])
/** Counts the choices: which one it is, is kept in the browser. */
const picks = ref(0)
const chosen = computed(() => (picks.value, chosenAddress(addresses.value, project)))
const origin = computed(() => chosen.value?.origin ?? '')
/** What to try when the chosen one does not answer. */
const other = computed(() => addresses.value.find((a) => a.name !== chosen.value?.name))
function pick(name: string) {
  chooseAddress(name, project)
  picks.value++
  track('preview.address_picked', { addresses: addresses.value.length })
}
/** Who may change the addresses in Project settings (US-R311). */
const canSet = computed(() => mayChange('preview', ws.role.value))

const frame = ref<HTMLIFrameElement | null>(null)
const src = ref('')
const error = ref('')
const connected = ref(false)
// What the site's bridge announced: its protocol version and what it can do.
const bridgeVersion = ref(BRIDGE_VERSION)
const capabilities = ref<string[]>([])
const canInline = computed(() => capabilities.value.includes('inline'))
// The site is there, so what its bridge has not announced it does not have.
const loaded = ref(false)
const inlineHint = computed(() => {
  if (canInline.value || !(fallback.value || connected.value || loaded.value)) return undefined
  if (!fallback.value && connected.value && bridgeVersion.value < BRIDGE_V2) return t('The site needs the newer bridge for this')
  return t('This site does not support editing on the page')
})
// "Edit text on the page" is off by default (US-R114).
const inline = ref(false)
const stalled = ref(false)
const heartbeat = new Heartbeat(
  (id) => send({ type: 'ping', id }),
  (s) => (stalled.value = s),
)
// "The site did not answer": not shown again for an address once it is hidden.
const silent = ref(false)
const hidden = useState<string[]>('preview-silence-hidden', () => [])
const noAnswer = computed(() => silent.value && !hidden.value.includes(origin.value))
// The site is there and drawn, and no bridge has spoken: it may still do so.
const answered = ref(false)
const noBridge = computed(() => answered.value && loaded.value && !connected.value)
watch(noBridge, (missing) => { if (missing) track('bridge.missing') })
const answer = new SiteAnswer(
  () => siteAnswers(origin.value),
  (s) => {
    silent.value = s
    if (s) track('preview.load_failed', { addresses: addresses.value.length })
  },
  (back) => (back ? void load() : (answered.value = true)),
)
/** The browser itself may stop a page on https from showing one on http. */
const mayBeStopped = computed(() => globalThis.location.protocol === 'https:' && origin.value.startsWith('http:'))
const status = computed(() => {
  if (connected.value) return t('Connected')
  if (noAnswer.value) return t('No answer')
  return noBridge.value ? t('The site has no bridge, click selection is off') : t('Waiting for preview…')
})

function resetBridge() {
  connected.value = false
  bridgeVersion.value = BRIDGE_VERSION
  capabilities.value = []
  inline.value = false
  loaded.value = false
  answered.value = false
  heartbeat.stop()
  answer.stop()
}
const viewports = computed(() => [
  { id: 'desktop', label: t('Desktop'), icon: 'monitor', width: 0 },
  { id: 'tablet', label: t('Tablet'), icon: 'tablet', width: 768 },
  { id: 'mobile', label: t('Mobile'), icon: 'smartphone', width: 390 },
] as const)
// The choice stays while the person goes from page to page in the project.
const viewport = useState<'desktop' | 'tablet' | 'mobile'>(`preview-size-${project}`, () => 'desktop')
function chooseViewport(id: typeof viewport.value) {
  viewport.value = id
  track('editor.breakpoint_changed', { breakpoint: id })
}

// The site lays out for the chosen width whatever room there is: with less, it
// is drawn smaller, not narrower.
const room = ref(0)
const stage = useTemplateRef<HTMLElement>('stage')
/** The window's lines at its sides take none of the site's width. */
const LINES = 2
const watchRoom = new ResizeObserver(([entry]) => (room.value = entry!.contentRect.width - LINES))
onMounted(() => watchRoom.observe(stage.value!))
const frameWidth = computed(() => viewports.value.find((v) => v.id === viewport.value)!.width)
const scale = computed(() => (frameWidth.value && room.value ? Math.min(1, room.value / frameWidth.value) : 1))
const frameStyle = computed(() =>
  frameWidth.value ? { width: `${frameWidth.value}px`, height: `${100 / scale.value}%`, transform: scale.value < 1 ? `scale(${scale.value})` : undefined } : undefined,
)

// Fallback when the project has no usable address. Also when it points at
// the Studio's OWN origin: allow-scripts + allow-same-origin on our own origin
// would let the framed page remove its sandbox (resotone#50).
const fallback = computed(() => !props.preview?.tokensReady || !origin.value || origin.value === globalThis.location.origin)
const srcdoc = ref('')
/** The page's address, over the site (US-R136). Only what the project knows as
 *  its site, never the preview's own address: that one has a token. */
const address = computed(() => `${fallback.value ? '' : new URL(origin.value).host}/${props.slug}`)
const frameName = computed(() => t('{address}, draft', { address: address.value }))
// An opaque-origin document reports its origin as "null" and can only be
// addressed with targetOrigin '*'; both directions are pinned to the frame's
// window instead (parseBridgeMessage checks e.source).
const peerOrigin = computed(() => (fallback.value ? 'null' : origin.value))

/** The page's path on the site, for an address that asks for it. */
const path = computed(() => (chosen.value?.url.includes('{path}') ? sitePath(props.slug, !!props.home) : ''))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.fullscreen) emit('update:fullscreen', false)
}

/** The address in the frame. */
let shown = ''
let loads = 0
async function load() {
  const mine = ++loads
  error.value = ''
  resetBridge()
  if (fallback.value) {
    src.value = shown = ''
    // The sandboxed document cannot read the Studio's CSS variables, so the
    // theme is passed in (and validated as plain colors inside buildSrcdoc).
    const css = getComputedStyle(document.documentElement)
    const v = (name: string) => css.getPropertyValue(name).trim()
    srcdoc.value = buildSrcdoc(
      globalThis.location.origin,
      {
        bg: v('--rz-bg'),
        surface: v('--rz-bg-subtle'),
        border: v('--rz-border'),
        text: v('--rz-text'),
        muted: v('--rz-text-muted'),
        primary: v('--rz-primary'),
      },
      t('Selected component'),
    )
    return
  }
  srcdoc.value = ''
  // The bridge announces `ready` from inside the page, which can happen BEFORE
  // the iframe's load event — so "connected" is reset here, when a new src is
  // set, and never on load.
  connected.value = false
  const { url } = chosen.value!
  // Another address: what the old one shows, and its bridge, are gone at once.
  if (url !== shown) src.value = ''
  shown = url
  try {
    // A fresh token per (re)load: it is scoped to this (type, slug) and expires
    // in 15 minutes, so it is never reused across documents or long sessions.
    const { token } = await previewToken(props.type, props.slug)
    if (mine !== loads) return
    src.value = fillAddress(url, { path: path.value, type: props.type, slug: props.slug, locale: props.locale, token })
    answer.start()
  } catch (e) {
    if (mine !== loads) return
    error.value = t('Could not get the preview token: {message}', { message: errorText(t, e) })
  }
}

function send(message: Record<string, unknown>) {
  const win = frame.value?.contentWindow
  if (!win || !connected.value || !peerOrigin.value) return
  const target = fallback.value ? '*' : origin.value
  win.postMessage({ source: FROM_STUDIO, v: fallback.value ? BRIDGE_VERSION : bridgeVersion.value, ...message }, target)
}

// Drawn again when a name it shows has been read.
const { names } = useNames()
const drawn = computed(() =>
  fallback.value && props.envelope
    ? renderBody(toRaw(props.envelope), props.docFields, props.blockDefs, { document: t('document'), unknown: t('unknown') }, names.choice)
    : undefined,
)

function pushEnvelope(env: Record<string, unknown> | null) {
  if (!env) return
  if (fallback.value) {
    send({ type: 'render', tree: drawn.value })
  } else {
    send({ type: 'update', envelope: toRaw(env) })
  }
}

function onMessage(e: MessageEvent) {
  const msg = parseBridgeMessage(e, peerOrigin.value, frame.value?.contentWindow)
  if (!msg) return
  switch (msg.type) {
    case 'ready':
      connected.value = true
      answer.stop()
      bridgeVersion.value = msg.version
      capabilities.value = msg.capabilities
      if (!fallback.value) track('bridge.connected', { version: msg.version })
      if (msg.capabilities.includes('ping')) heartbeat.start()
      pushEnvelope(props.envelope)
      sendSelection()
      if (inline.value) send({ type: 'inline', enabled: true })
      break
    case 'select':
      // The path also names the field, which gets the cursor; not while text is
      // typed on the page, where the cursor is.
      if (msg.path && !(msg.key && inline.value)) emit('select', msg.path, msg.key ?? undefined)
      else if (msg.key) emit('selectKey', msg.key)
      break
    case 'text':
      if (inline.value && props.canEdit) emit('text', msg.path, msg.value)
      break
    case 'palette':
      // Closing it gives the focus back to the frame, and so to the field in it.
      frame.value?.focus()
      shell.openPalette()
      searchedFromPage = true
      break
    case 'pong':
      heartbeat.pong(msg.id)
      break
  }
}

// v1 selects by value path, v2 by component key.
function sendSelection() {
  if (bridgeVersion.value >= 2) send({ type: 'select', key: props.selectedKey || null })
  else send({ type: 'select', path: props.selected })
}

watch(
  [() => props.envelope, drawn],
  ([env]) => pushEnvelope(env),
)
watch(() => [props.selected, props.selectedKey], sendSelection)
watch(inline, (on) => send({ type: 'inline', enabled: on }))

// Firefox gives a frame no focus from within a key press, so the search cannot
// give it back when Escape closes it: its box keeps the focus until it is gone.
let searchedFromPage = false
watch(shell.palette, (open) => {
  if (open || !searchedFromPage) return
  searchedFromPage = false
  const box = document.activeElement
  setTimeout(() => { if ([box, document.body].includes(document.activeElement)) frame.value?.focus() })
})
// A new document or address needs a new token; a new locale does not — the
// live envelope carries it — but reloading keeps the server-rendered first
// paint in the same language.
watch(() => [props.type, props.slug, path.value, chosen.value?.url, props.locale, fallback.value], load)

onMounted(() => {
  globalThis.addEventListener('message', onMessage)
  globalThis.addEventListener('keydown', onKey)
  load()
})
onBeforeUnmount(() => {
  loads++
  heartbeat.stop()
  answer.stop()
  watchRoom.disconnect()
  globalThis.removeEventListener('message', onMessage)
  globalThis.removeEventListener('keydown', onKey)
})
</script>

<template>
  <section class="pv" :class="{ 'pv--full': fullscreen }">
    <h2 class="rz-visually-hidden">{{ t('Preview') }}</h2>
    <div class="pv__bar">
      <!--
        Not in fallback: the generic cards only stack narrower — they have no
        responsive layout to show, so the selector would promise a simulation the
        fallback cannot deliver. The real site keeps it.
      -->
      <fieldset v-if="!fallback" class="pv__sizes" :aria-label="t('Viewport width')">
        <GTIconButton
          v-for="v in viewports"
          :key="v.id"
          variant="unstyled"
          class="rz-quiet"
          :icon="v.icon"
          :label="v.label"
          :aria-pressed="viewport === v.id"
          @click="chooseViewport(v.id)"
        />
      </fieldset>
      <GTSelect
        v-if="chosen && addresses.length > 1"
        class="pv__address"
        size="sm"
        name="preview-address"
        placeholder=""
        :aria-label="t('Preview address')"
        :options="addresses.map(({ name }) => ({ value: name, label: name }))"
        :model-value="chosen.name"
        @update:model-value="pick"
      />
      <span class="pv__status" :title="origin">{{ status }}</span>
      <GTIconButton variant="unstyled" class="rz-quiet" icon="refresh" :label="t('Reload')" @click="load" />
      <GTIconButton
        variant="unstyled"
        class="rz-quiet"
        :icon="fullscreen ? 'minimize' : 'maximize'"
        :label="fullscreen ? t('Split view') : t('Fullscreen')"
        @click="emit('update:fullscreen', !fullscreen)"
      />
      <GTCheckbox
        v-model="inline"
        class="pv__inline"
        :label="t('Edit text on the page')"
        :disabled="!canInline || !canEdit || stalled"
        :help-text="inlineHint"
      />
    </div>
    <p v-if="error" class="pv__note pv__note--error">{{ error }}</p>
    <GTAlert v-if="stalled" variant="warning">{{ t('The site stopped answering. You can keep editing in the panel.') }}</GTAlert>
    <!-- Outside the iframe: the sandboxed document may not navigate, the link must. -->
    <div v-if="fallback" class="pv__note">
      <GTIcon name="alert-triangle" size="sm" />
      <span v-if="preview && !addresses.length">
        {{ t('No preview address is set. You are seeing the structure, not your real site.') }}
        <template v-if="!canSet">{{ t('An Admin or a Developer can set one.') }}</template>
      </span>
      <span v-else>{{ t('Generic preview: you are seeing the structure, not your real site.') }}</span>
      <GTButton v-if="canSet && preview" variant="link" size="sm" class="pv__set" @click="shell.openSection('settings', { tab: 'preview' })">
        {{ addresses.length ? t('See the preview addresses') : t('Set a preview address') }}
      </GTButton>
      <GTButton v-if="preview && !addresses.length" variant="link" size="sm" class="pv__set" @click="shell.openSection('start')">{{ t('Getting started') }}</GTButton>
    </div>
    <div ref="stage" class="pv__stage">
      <GTCard variant="window" fill :title="address" class="pv__window" :style="frameWidth ? { width: `${frameWidth * scale}px` } : undefined">
        <template #titlebar><span class="pv__draft">{{ t('draft') }}</span></template>
        <!--
          Fallback: sandbox="allow-scripts" only — opaque origin, no forms, no
          popups, no navigation of the Studio. Its CSP allows only its own
          nonce'd script, so markup that slipped past DOMPurify cannot run.
        -->
        <iframe
          v-if="fallback && srcdoc"
          ref="frame"
          :srcdoc="srcdoc"
          class="pv__frame"
          :title="t('Generic preview of {address}', { address: frameName })"
          sandbox="allow-scripts"
        />
        <!--
          sandbox: scripts and same-origin (the frontend needs both to render and
          to read its own cookies) — but NO allow-top-navigation, so the preview
          can never navigate the Studio away.
        -->
        <iframe
          v-else-if="src"
          ref="frame"
          :src="src"
          :style="frameStyle"
          :inert="noAnswer"
          class="pv__frame"
          :title="t('Preview of {address}', { address: frameName })"
          referrerpolicy="no-referrer"
          @load="loaded = true"
          sandbox="allow-scripts allow-same-origin allow-forms allow-popups"
        />
        <GTEmptyState
          v-if="noAnswer && chosen"
          class="pv__silent"
          live
          icon="alert-triangle"
          :heading-level="4"
          :title="t('The site did not answer at {name}', { name: chosen.name })"
          :text="[
            t('Studio tried {origin}. Is the site running there?', { origin }),
            mayBeStopped ? t('Or the browser stopped it: Safari opens no http address from here, and Chrome asks first.') : '',
            t('You can keep editing. When the site answers, it is shown.'),
          ].filter(Boolean).join(' ')"
        >
          <GTButton v-if="other" variant="primary" size="sm" @click="pick(other.name)">{{ t('Show {name}', { name: other.name }) }}</GTButton>
          <GTButton variant="outlined" size="sm" @click="load">{{ t('Reload') }}</GTButton>
          <GTButton variant="link" size="sm" @click="hidden = [...hidden, origin]">{{ t('Hide this message') }}</GTButton>
        </GTEmptyState>
      </GTCard>
    </div>
  </section>
</template>

<style scoped>
.pv {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 16px 24px 24px;
}
.pv > :not(.rz-visually-hidden) {
  width: 100%;
  max-width: 1100px;
}
.pv--full > :not(.rz-visually-hidden) {
  max-width: none;
}
.pv__bar {
  display: flex;
  align-items: flex-start;
  flex-wrap: wrap;
  gap: 4px;
  font-size: 13px;
  line-height: 28px;
  color: var(--rz-text-muted);
}
.pv__sizes {
  display: flex;
  gap: 4px;
  margin: 0 4px 0 0;
  padding: 0;
  min-width: 0;
  border: 0;
}
/* Takes what is left and breaks its text, so the icons after it stay at the right. */
.pv__status {
  flex: 1 1 8rem;
  padding: 6px 0;
  font-size: 12px;
  line-height: 16px;
}
.pv__inline {
  margin: 4px 0 0 8px;
}
.pv__inline :deep(.gt-choice__label) {
  font-size: 13px;
  color: inherit;
}
.pv__inline :deep(.gt-choice__hint) {
  font-size: 12px;
}
.pv__note {
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 8px 12px;
  border: 1px solid var(--rz-border);
  border-radius: 6px;
  background: var(--rz-surface);
  font-size: 13px;
}
.pv__note--error {
  color: var(--rz-danger);
}
.pv__set {
  margin-left: auto;
  white-space: nowrap;
}
.pv__set + .pv__set {
  margin-left: 0;
}
.pv__address {
  width: auto;
  margin: 2px 8px 0 0;
  max-width: 200px;
}
.pv__silent {
  position: absolute;
  inset: 0;
  justify-content: center;
  overflow: auto;
  background: var(--rz-surface);
}
.pv__stage {
  flex: 1;
  min-height: 0;
}
/* The site has the width that was chosen, inside the lines. */
.pv__window {
  box-sizing: content-box;
  max-width: calc(100% - 2px);
  height: calc(100% - 2px);
  margin-inline: auto;
}
/* The title and "draft" are one text on the bar. */
.pv__window :deep(.gt-card__titlebar) {
  gap: 0;
}
.pv__draft {
  padding-right: 8px;
  background: var(--rz-surface);
  font-size: 13px;
  line-height: 20px;
  color: var(--rz-text-muted);
}
.pv__frame {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  border: 0;
  background: var(--rz-bg);
  transform-origin: top left;
}
</style>
