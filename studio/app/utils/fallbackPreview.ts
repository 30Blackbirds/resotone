// Fallback preview — what visual editing shows when the space has no frontend
// preview URL. It renders the live delivery envelope generically, driven by the
// schema, inside a sandboxed iframe. It is NOT the site: the banner says so.
//
// Security model (three independent layers — each must hold on its own):
//   1. Rendering: the page is sent as data (utils/richText/tree) and its
//      elements are built one by one, so a draft string is only ever text. A
//      link gets an address only when that is http, https or mailto.
//   2. The iframe: `sandbox="allow-scripts"` WITHOUT allow-same-origin, so the
//      document runs in an opaque origin — it cannot read the Studio's cookies,
//      storage or DOM even if markup got through.
//   3. CSP inside the document: scripts only with a per-render nonce, so an
//      injected <script> or inline handler (onerror=…) does not run even if (1)
//      failed; no network (default-src 'none'), images only over https/data.
import { componentsIn, fieldsOf, holdsComponents } from '~/utils/editor/componentTree'
import { STUDIO_ICONS, type StudioIcon } from '~/utils/icons'
import { plainText } from '~/utils/richText/portableText'
import { richTree, type Tree } from '~/utils/richText/tree'
import type { BlockType, Field } from '~/composables/useResonans'
import { BRIDGE_VERSION, FROM_BRIDGE, FROM_STUDIO } from '~/utils/visualEditing'

type Env = { data?: Record<string, unknown>; components?: Record<string, unknown>[] }

// Block icons, grundtone's like everywhere else. The sandboxed document has no
// Vue, so it holds the icons as markup: constants, never draft text.
const ICONS: Record<string, StudioIcon> = {
  rich_text: 'file-text', video_embed: 'app-window', media_embed: 'app-window', image: 'image', callout: 'info-circle',
  quiz: 'help-circle', code: 'braces', download: 'file', iframe_embed: 'app-window', hero: 'image', cta: 'arrow-right',
  quote: 'message-square', feature_grid: 'layout-grid', columns: 'layout-grid',
}

const iconOf = (type: string): StudioIcon => ICONS[type] ?? 'box'

function label(type: string): string {
  const t = type.replace(/_/g, '-')
  return t.charAt(0).toUpperCase() + t.slice(1)
}

/** What a choice of an Option field is called. */
type ChoiceName = (f: Field, value: string) => string

// Short, plain representation of a value for a card's meta line.
function short(f: Field, v: unknown, choice: ChoiceName): string {
  if (f.type === 'enum') return (Array.isArray(v) ? v : [v]).map((x) => choice(f, String(x)) || String(x)).join(', ')
  if (f.type === 'asset') {
    const a = v as Record<string, unknown>
    return String(a?.alt ? `"${a.alt}"` : (a?.url ?? 'asset'))
  }
  if (f.type === 'reference') {
    const r = v as Record<string, unknown>
    return String(r?.slug ?? r?.id ?? '')
  }
  if (typeof v === 'object' && f.type !== 'richtext') return f.type
  const s = typeof v === 'object' ? plainText(v).replace(/\s+/g, ' ') : String(v)
  return s.length > 80 ? `${s.slice(0, 80)}…` : s
}

const PRIMARY = ['heading', 'title', 'quote', 'label', 'value', 'caption', 'videoId']

// One card = one block (prototype: .pv__gblk). The primary field fills the body;
// every other filled field is a `name: value` item in the meta line. Every
// element carries the same data-resotone-path contract as the real bridge, so
// selection works identically — only the VIEW is generic. The components inside
// a block are cards inside its card, each selected on its own (US-R112).
function card(path: string, type: string, fields: Field[], values: Record<string, unknown>, components: BlockType[], choice: ChoiceName): Tree {
  const filled = fields.filter((f) => !holdsComponents(f) && values[f.name] != null && values[f.name] !== '')
  const inside = fields.filter(holdsComponents).flatMap((f) =>
    componentsIn(f, values[f.name]).map((c, i) => {
      const at = f.type === 'component' ? `${path}.${f.name}` : `${path}.${f.name}.${i}`
      return card(at, c._type, fieldsOf(c._type, components), c, components, choice)
    }),
  )
  const primary = PRIMARY.map((n) => filled.find((f) => f.name === n)).find(Boolean)
  const at = (f: Field) => ({ 'data-resotone-path': `${path}.${f.name}` })
  const body: Tree[] = primary
    ? [['div', { class: 'body', ...at(primary) }, ...(primary.type === 'richtext' ? richTree(values[primary.name]) : [['b', {}, short(primary, values[primary.name], choice)] as Tree])]]
    : []
  const meta = filled
    .filter((f) => f !== primary)
    .flatMap((f, i): Tree[] => [...(i ? [' · '] : []), ['span', at(f), `${f.name}: ${short(f, values[f.name], choice)}`]])
  return [
    'div',
    { class: 'gblk', 'data-resotone-path': path },
    ['span', { class: 'tag', 'data-icon': iconOf(type) }, label(type)],
    ...body,
    ...(meta.length ? [['div', { class: 'meta' }, ...meta] as Tree] : []),
    ...inside,
  ]
}

// renderBody turns an envelope into cards: the document's own fields first,
// then one card per block. Deliberately NOT a page: no page template, no
// "nice" typography — an editor must not make layout decisions on a fake site.
// `labels` holds the translated card tags, because this runs outside setup.
export function renderBody(
  env: Env,
  docFields: Field[],
  blockDefs: BlockType[],
  labels: { document: string; unknown: string },
  choice: ChoiceName = (_, value) => value,
): Tree[] {
  const data = env.data ?? {}
  const docCardFields: Field[] = [{ name: 'title', type: 'string' }, ...docFields.filter((f) => f.type !== 'blocks')]
  const own = card('data', labels.document, docCardFields, data, blockDefs, choice) as Exclude<Tree, string>
  own[1]['data-resotone-path'] = 'data.title'
  return [
    own,
    ...(env.components ?? []).map((b, i) => {
      const type = String(b._type ?? '')
      return card(`components.${i}`, type || labels.unknown, fieldsOf(type, blockDefs), b, blockDefs, choice)
    }),
  ]
}

function nonce(): string {
  const b = new Uint8Array(16)
  crypto.getRandomValues(b)
  return Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
}

// buildSrcdoc returns the sandboxed document. The script is the bridge protocol
// v1 in miniature: it posts to the Studio's exact origin and accepts messages
// only from window.parent + that origin. The document's own origin is opaque
// ("null"), which is why the Studio pins the iframe's WINDOW, not an origin.
export type Theme = { bg: string; surface: string; border: string; text: string; muted: string; primary: string }

const COLOR = /^(#[0-9a-fA-F]{3,8}|rgba?\(\s*\d{1,3}\s*,\s*\d{1,3}\s*,\s*\d{1,3}\s*(,\s*(0|1|0?\.\d+)\s*)?\))$/
const FALLBACK_THEME: Theme = { bg: '#ffffff', surface: '#f6f7f9', border: '#e3e6ea', text: '#1c2024', muted: '#6b7280', primary: '#3b5bdb' }

export function buildSrcdoc(studioOrigin: string, theme: Partial<Theme>, selectedLabel: string): string {
  // Theme values land in CSS: only a plain hex or rgb()/rgba() color is accepted.
  const t = { ...FALLBACK_THEME }
  for (const k of Object.keys(t) as (keyof Theme)[]) {
    const v = theme[k]?.trim()
    if (v && COLOR.test(v)) t[k] = v
  }
  const n = nonce()
  const csp = `default-src 'none'; img-src https: data:; style-src 'unsafe-inline'; script-src 'nonce-${n}'`
  const script = String.raw`
(function () {
  var O = ${JSON.stringify(studioOrigin)}, V = ${BRIDGE_VERSION};
  var FROM_S = ${JSON.stringify(FROM_STUDIO)}, FROM_B = ${JSON.stringify(FROM_BRIDGE)};
  var RE = /^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+){0,19}$/;
  var main = document.getElementById('fp'), sel = null;
  function post(m) { m.source = FROM_B; m.v = V; parent.postMessage(m, O); }
  function byPath(p) { return p && RE.test(p) ? document.querySelector('[data-resotone-path="' + p + '"]') : null; }
  // Only what a page of ours is made of; anything else is left out.
  var ICONS = ${JSON.stringify(Object.fromEntries(Object.values({ ...ICONS, any: 'box' as StudioIcon }).map((n) => [n, STUDIO_ICONS[n]])))};
  var TAGS = /^(div|span|b|i|p|h[1-6]|ul|ol|li|blockquote|pre|strong|em|u|s|code|a|img)$/;
  var ATTRS = /^(class|href|src|alt|data-resotone-path|data-level)$/;
  function build(node) {
    if (!Array.isArray(node)) return document.createTextNode(String(node));
    var el = document.createElement(TAGS.test(node[0]) ? node[0] : 'span');
    for (var k in node[1]) {
      if (ATTRS.test(k)) el.setAttribute(k, node[1][k]);
      else if (k === 'data-icon' && ICONS[node[1][k]]) {
        el.innerHTML = '<svg aria-hidden="true">' + ICONS[node[1][k]].body + '</svg>';
        el.firstChild.setAttribute('viewBox', ICONS[node[1][k]].viewBox);
      }
    }
    for (var i = 2; i < node.length; i++) el.appendChild(build(node[i]));
    return el;
  }
  function mark(p) {
    var old = document.querySelector('.fp-on'); if (old) old.classList.remove('fp-on');
    var chip = document.querySelector('.fp-chip'); if (chip) chip.remove();
    // A field that is not drawn is marked on the component it is in.
    sel = p; var el = byPath(p);
    while (p && !el) { p = p.slice(0, Math.max(0, p.lastIndexOf('.'))); el = byPath(p); }
    if (!el) return;
    el.classList.add('fp-on');
    // The chip sits on the CARD that contains the selection (prototype).
    var cardEl = el.closest('.gblk') || el;
    chip = document.createElement('span'); chip.className = 'fp-chip'; chip.textContent = ${JSON.stringify(selectedLabel)};
    cardEl.appendChild(chip);
    el.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }
  // EVERY click is prevented: the document must never navigate away, because
  // the Studio can only address an opaque-origin frame with targetOrigin '*'.
  document.addEventListener('click', function (e) {
    e.preventDefault();
    var el = e.target.closest && e.target.closest('[data-resotone-path]');
    if (!el) return;
    var p = el.getAttribute('data-resotone-path'); if (!RE.test(p)) return;
    mark(p); post({ type: 'select', path: p });
  }, true);
  // Search opens from here too (US-R103).
  document.addEventListener('keydown', function (e) {
    if (!(e.metaKey || e.ctrlKey) || e.shiftKey || e.altKey || String(e.key).toLowerCase() !== 'k') return;
    e.preventDefault(); post({ type: 'palette' });
  }, true);
  addEventListener('message', function (e) {
    if (e.source !== parent || e.origin !== O) return;
    var d = e.data; if (!d || d.source !== FROM_S || d.v !== V) return;
    if (d.type === 'render' && Array.isArray(d.tree)) { main.textContent = ''; d.tree.forEach(function (n) { main.appendChild(build(n)); }); if (sel) mark(sel); }
    else if (d.type === 'select') mark(typeof d.path === 'string' ? d.path : null);
  });
  post({ type: 'ready', href: 'fallback' });
})();`
  return `<!doctype html><html lang="da"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>
body{margin:0;padding:14px;font:12.5px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;color:${t.text};background:${t.surface}}
*{box-sizing:border-box}
.gblk{position:relative;background:${t.bg};border:1px solid ${t.border};border-radius:7px;padding:10px 12px;margin-bottom:8px}
.gblk .gblk{margin:8px 0 0}
.gblk .tag{display:inline-flex;align-items:center;gap:5px;font-size:9px;font-weight:600;text-transform:uppercase;letter-spacing:.04em;color:${t.muted};margin-bottom:5px}
.gblk .tag svg{width:12px;height:12px;fill:none;stroke:${t.primary};stroke-width:2;stroke-linecap:round;stroke-linejoin:round}
.gblk .body{font-size:12.5px;color:${t.text};line-height:1.5}
.gblk .body b{font-weight:600}.gblk .body>*{margin:0 0 4px;white-space:pre-wrap}.gblk .body img{max-width:100%}.gblk [data-level="2"]{padding-left:4.5em}.gblk [data-level="3"]{padding-left:6.5em}
.gblk .meta{font-size:10.5px;color:${t.muted};margin-top:4px}
[data-resotone-path]{cursor:pointer}
[data-resotone-path]:hover{outline:1px solid ${t.primary};outline-offset:1px;border-radius:3px}
.fp-on{outline:2px solid ${t.primary} !important;outline-offset:0;border-radius:7px}
.fp-chip{position:absolute;top:-9px;left:8px;background:${t.primary};color:${t.bg};font-size:10px;font-weight:500;padding:2px 7px;border-radius:5px;pointer-events:none}
</style></head><body>
<main id="fp"></main>
<script nonce="${n}">${script}</script>
</body></html>`
}
