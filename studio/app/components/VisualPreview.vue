<script setup lang="ts">
// VisualPreview — the preview pane of visual editing (prototype:
// docs/design/resotone/prototypes/preview-split-screen.html, #4). It loads the
// tenant's frontend in draft mode (with a short-lived token), pushes the
// envelope of the UNSAVED body into it on every edit, and exchanges the selected
// element both ways. All postMessage traffic is pinned to one origin — the one
// the server derived from the tenant's preview URL — in both directions.
//
// Without a preview URL it shows the FALLBACK preview (utils/fallbackPreview):
// a generic, schema-driven render of the same envelope in a sandboxed srcdoc
// iframe with an opaque origin — so every space gets a preview before its site
// integrates the bridge.
import type { BlockType, Field, PreviewSettings } from '~/composables/useResonans'
import { buildSrcdoc, renderBody } from '~/utils/fallbackPreview'
import { GTAlert, GTCheckbox, GTIcon } from '@grundtone/vue'
import { BRIDGE_VERSION, FROM_STUDIO, fillPreviewUrl, parseBridgeMessage } from '~/utils/visualEditing'
import { errorText } from '~/utils/errorText'
import { track } from '~/utils/telemetry'
import { Heartbeat } from '~/utils/editor/heartbeat'

const props = defineProps<{
  settings: PreviewSettings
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

const frame = ref<HTMLIFrameElement | null>(null)
const src = ref('')
const error = ref('')
const connected = ref(false)
// What the site's bridge announced: its protocol version and what it can do.
const bridgeVersion = ref(BRIDGE_VERSION)
const capabilities = ref<string[]>([])
/** What the frame is called (US-R136): the page's address, and that it is the draft. */
const address = computed(() => t('/{slug}, draft', { slug: props.slug }))
const canInline = computed(() => capabilities.value.includes('inline'))
// The site is there, so what its bridge has not announced it does not have.
const loaded = ref(false)
const noInline = computed(() => !canInline.value && (fallback.value || connected.value || loaded.value))
// "Edit text on the page" is off by default (US-R114).
const inline = ref(false)
const stalled = ref(false)
const heartbeat = new Heartbeat(
  (id) => send({ type: 'ping', id }),
  (s) => (stalled.value = s),
)
function resetBridge() {
  connected.value = false
  bridgeVersion.value = BRIDGE_VERSION
  capabilities.value = []
  inline.value = false
  loaded.value = false
  heartbeat.stop()
}
const viewports = computed(() => [
  { id: 'desktop', label: t('Desktop'), width: 0 },
  { id: 'tablet', label: t('Tablet'), width: 768 },
  { id: 'mobile', label: t('Mobile'), width: 390 },
] as const)
// The choice stays while the person goes from page to page in the project.
const viewport = useState<'desktop' | 'tablet' | 'mobile'>(`preview-size-${useWorkspace().project.value?.id ?? ''}`, () => 'desktop')
function chooseViewport(id: typeof viewport.value) {
  viewport.value = id
  track('editor.breakpoint_changed', { breakpoint: id })
}

// The site lays out for the chosen width whatever room there is: with less, it
// is drawn smaller, not narrower.
const room = ref(0)
const stage = useTemplateRef<HTMLElement>('stage')
const watchRoom = new ResizeObserver(([entry]) => (room.value = entry!.contentRect.width))
watch(stage, (el) => {
  watchRoom.disconnect()
  if (el) watchRoom.observe(el)
})
const frameWidth = computed(() => viewports.value.find((v) => v.id === viewport.value)!.width)
const scale = computed(() => (frameWidth.value && room.value ? Math.min(1, room.value / frameWidth.value) : 1))
const frameStyle = computed(() =>
  frameWidth.value ? { width: `${frameWidth.value}px`, height: `${100 / scale.value}%`, transform: scale.value < 1 ? `scale(${scale.value})` : undefined } : undefined,
)

// Fallback when the space has no usable preview URL. Also when the URL points at
// the Studio's OWN origin: allow-scripts + allow-same-origin on our own origin
// would let the framed page remove its sandbox (resotone#50).
const sameOrigin = computed(
  () => !!props.settings.previewOrigin && props.settings.previewOrigin === globalThis.location.origin,
)
const fallback = computed(() => !props.settings.previewReady || sameOrigin.value)
const srcdoc = ref('')
// An opaque-origin document reports its origin as "null" and can only be
// addressed with targetOrigin '*'; both directions are pinned to the frame's
// window instead (parseBridgeMessage checks e.source).
const peerOrigin = computed(() => (fallback.value ? 'null' : props.settings.previewOrigin))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && props.fullscreen) emit('update:fullscreen', false)
}

async function load() {
  error.value = ''
  resetBridge()
  if (fallback.value) {
    src.value = ''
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
  try {
    // A fresh token per (re)load: it is scoped to this (type, slug) and expires
    // in 15 minutes, so it is never reused across documents or long sessions.
    const { token } = await previewToken(props.type, props.slug)
    src.value = fillPreviewUrl(props.settings.previewUrl, {
      type: props.type,
      slug: props.slug,
      token,
      locale: props.locale,
    })
  } catch (e) {
    error.value = t('Could not get the preview token: {message}', { message: errorText(t, e) })
  }
}

function send(message: Record<string, unknown>) {
  const win = frame.value?.contentWindow
  if (!win || !connected.value || !peerOrigin.value) return
  const target = fallback.value ? '*' : props.settings.previewOrigin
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
      bridgeVersion.value = msg.version
      capabilities.value = msg.capabilities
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
// A new document or preview URL needs a new token; a new locale does not — the
// live envelope carries it — but reloading keeps the server-rendered first
// paint in the same language.
watch(() => [props.type, props.slug, props.settings.previewUrl, props.locale, fallback.value], load)

onMounted(() => {
  globalThis.addEventListener('message', onMessage)
  globalThis.addEventListener('keydown', onKey)
  load()
})
onBeforeUnmount(() => {
  heartbeat.stop()
  watchRoom.disconnect()
  globalThis.removeEventListener('message', onMessage)
  globalThis.removeEventListener('keydown', onKey)
})
</script>

<template>
  <div class="pv">
    <div class="pv__top">
      <span v-if="fallback" class="pv__badge pv__gbadge"><GTIcon name="alert-triangle" size="sm" /> {{ t('Generic preview') }}</span>
      <span v-else class="pv__badge">{{ t('Draft preview') }}</span>
      <span class="pv__status" :class="{ 'pv__status--on': connected }" :title="settings.previewOrigin">
        {{ connected ? t('Connected') : t('Waiting for preview…') }}
      </span>
      <span class="pv__sp" />
      <!--
        Not in fallback: the generic cards only stack narrower — they have no
        responsive layout to show, so the selector would promise a simulation the
        fallback cannot deliver. The real site keeps it.
      -->
      <fieldset v-if="!fallback" class="pv__seg" :aria-label="t('Viewport width')">
        <button
          v-for="v in viewports"
          :key="v.id"
          type="button"
          :class="{ on: viewport === v.id }"
          :aria-pressed="viewport === v.id"
          @click="chooseViewport(v.id)"
        >
          {{ v.label }}
        </button>
      </fieldset>
      <button
        type="button"
        class="pv__reload"
        :title="fullscreen ? t('Back to split view (Esc)') : t('Fullscreen')"
        :aria-pressed="fullscreen"
        @click="emit('update:fullscreen', !fullscreen)"
      >
        {{ fullscreen ? t('Split view') : t('Fullscreen') }}
      </button>
      <button type="button" class="pv__reload" :title="t('Reload preview')" @click="load">{{ t('Reload') }}</button>
    </div>
    <p v-if="error" class="pv__error">{{ error }}</p>
    <div class="pv__inline">
      <GTCheckbox
        v-model="inline"
        :label="t('Edit text on the page')"
        :disabled="!canInline || !canEdit || stalled"
        :help-text="noInline ? t('This site does not support editing on the page') : undefined"
      />
    </div>
    <GTAlert v-if="stalled" variant="warning">{{ t('The site stopped answering. You can keep editing in the panel.') }}</GTAlert>
    <div class="pv__render" :class="{ 'pv__render--generic': fallback }">
      <!-- Outside the iframe: the sandboxed document may not navigate, the link must. -->
      <div v-if="fallback" class="pv__gbanner">
        <GTIcon name="alert-triangle" size="sm" />
        {{ t('Generic preview: you are seeing the structure, not your real site.') }}
        <NuxtLink to="/settings">{{ t('Add a preview bridge') }}</NuxtLink>
      </div>
      <!--
        sandbox: scripts and same-origin (the frontend needs both to render and
        to read its own cookies) — but NO allow-top-navigation, so the preview
        can never navigate the Studio away.
      -->
      <!--
        Fallback: sandbox="allow-scripts" only — opaque origin, no forms, no
        popups, no navigation of the Studio. Its CSP allows only its own
        nonce'd script, so markup that slipped past DOMPurify cannot run.
      -->
      <iframe
        v-if="fallback && srcdoc"
        ref="frame"
        :srcdoc="srcdoc"
        class="pv__frame pv__frame--generic"
        :title="t('Generic preview of {address}', { address })"
        sandbox="allow-scripts"
      />
      <div v-else-if="src" ref="stage" class="pv__stage">
        <div class="pv__fit" :style="{ width: frameWidth ? `${frameWidth * scale}px` : '100%' }">
          <iframe
            ref="frame"
            :src="src"
            :style="frameStyle"
            class="pv__frame"
            :title="t('Preview of {address}', { address })"
            referrerpolicy="no-referrer"
            @load="loaded = true"
            sandbox="allow-scripts allow-same-origin allow-forms allow-popups"
          />
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* Measurements from the prototype (#4); colors are the Studio theme tokens. */
.pv {
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  background: var(--rz-bg);
}
/* Fallback (prototype #4, "Fallback" section): generic badge + banner. */
.pv__gbadge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  background: color-mix(in srgb, #ffc107 30%, transparent);
  color: var(--rz-warning-text);
}
.pv__render--generic {
  flex-direction: column;
  align-items: center;
}
.pv__gbanner {
  display: flex;
  align-items: center;
  gap: 8px;
  align-self: stretch;
  padding: 9px 12px;
  border-radius: 8px;
  background: color-mix(in srgb, #ffc107 16%, transparent);
  border: 1px solid color-mix(in srgb, #ffc107 40%, transparent);
  font-size: 13px;
  color: var(--rz-warning-text);
  margin-bottom: 12px;
}
.pv__gbanner a {
  color: inherit;
  font-weight: 600;
  text-decoration: underline;
  margin-left: auto;
  white-space: nowrap;
}
.pv__inline {
  margin: 4px 0;
}
.pv__top {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 0 8px;
  font-size: 13px;
}
.pv__badge {
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 500;
  background: color-mix(in srgb, #ffc107 22%, transparent);
  color: var(--rz-warning-text);
}
.pv__status {
  font-size: 11px;
  color: var(--rz-text-muted);
}
.pv__status--on {
  color: var(--rz-success-text);
}
.pv__sp {
  flex: 1;
}
.pv__seg {
  display: inline-flex;
  margin: 0;
  padding: 0;
  min-width: 0;
  border: 1px solid var(--rz-border);
  border-radius: 7px;
  overflow: hidden;
}
.pv__seg button {
  padding: 4px 10px;
  border: none;
  background: var(--rz-bg);
  color: var(--rz-text-muted);
  font: inherit;
  font-size: 11px;
  font-weight: 500;
  cursor: pointer;
}
.pv__seg button.on {
  background: var(--rz-primary);
  color: var(--rz-primary-contrast);
}
.pv__reload {
  border: 1px solid var(--rz-border);
  border-radius: 7px;
  background: var(--rz-bg);
  color: var(--rz-text-muted);
  font-size: 12px;
  padding: 2px 8px;
  cursor: pointer;
}
.pv__error {
  margin: 0;
  padding: 8px 12px;
  font-size: 12px;
  color: var(--rz-danger);
}
.pv__render {
  flex: 1;
  min-height: 0;
  padding: 8px 0 24px;
  display: flex;
  justify-content: center;
  overflow: auto;
}
.pv__stage {
  flex: 1;
  min-width: 0;
}
.pv__fit {
  height: 100%;
  margin-inline: auto;
}
/* The outline is no border: that would take its width from the site's. */
.pv__frame {
  display: block;
  width: 100%;
  height: 100%;
  border: 0;
  border-radius: 16px;
  outline: 1px solid var(--rz-border);
  background: var(--rz-bg);
  transform-origin: top left;
}
.pv__frame--generic {
  flex: 1;
  min-height: 0;
}
</style>
