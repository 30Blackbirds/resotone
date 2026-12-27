# Resotone Studio

The Resotone editor — a **schema-driven**, **theme-agnostic** Nuxt 4 SPA. It has
**no hardcoded content types**: the nav, document lists and forms are all
rendered from the backend registry (`GET /api/v1/schema`), so the same editor
serves course and lesson content, blog posts, marketing pages and email — one
editor, many domains.

## Design principles

- **Schema-driven.** `SchemaField.vue` maps a schema field (type + i18n) to an
  input. Add a content type in the backend YAML → it appears here, no code change.
- **Swappable theming** (product-grade / external-CMS track). Everything is
  styled via CSS custom properties in `app/assets/theme.css`. grundtone — or any
  external org's brand — maps onto these variables; components never import a
  design system directly.

## Status (Fase 4 — editor-shell)

GT-independent core: shell + schema-driven nav + document list + generic
document editor (scalars + field-level da/en). **Sequenced next** (waiting on
[grundtone] GTRichText organism + [designer] product-grade design):

- Rich-text block editor (GTRichText) — currently a plain textarea.
- grundtone theme mapped onto the theming variables.
- A picker for reference fields (they currently take an id).
- Email doc-type authoring (Beslutning R amendment).

## The components of a page

One selection is shared by the page, **Layers** and the panel, for a page and for a global alike:

- `app/utils/editor/componentTree.ts` — where the components of a body are, and adding, moving,
  copying and removing one. Pure functions; a component is known by its `_key`, never by its place.
- `app/composables/useComponentEditor.ts` — the selection, the limits of a field (**Fewest** and
  **Most**) and what a change says. Every change is one step of `useDraftEditor`'s undo.
- `app/utils/editor/undo.ts` — the steps back, for the page and for one field of it. They reach back
  to when the page was opened, past a save too. `useEditorHistory.ts` decides what ⌘Z is about: the
  field with the cursor first, then the page. A box whose text is not in the document has
  `data-own-undo`, and keeps the browser's own.
- `app/composables/useContentLanguages.ts` — the languages of the project and the one being edited:
  one choice for the panel, the page and the JSON.
- `app/composables/useBodyProblems.ts` — the rules the values on screen break, said under each field.
  The API is asked (`POST /api/v1/problems`), so no rule is written in Studio.
- `app/components/editor/ComponentPanel.vue` — the path, the buttons and the fields of the selected
  component. `ComponentList.vue` is a field that holds components, `LayersPanel.vue` the tree.

A project without a site to preview gets a generic preview, whose cards can be clicked too. On a real
site, a click selects a component when the page includes the bridge (`internal/bridge`).

## Dev

```bash
pnpm install
# point at a running Resotone backend + a dev tenant:
NUXT_PUBLIC_API_BASE=http://localhost:3000 NUXT_PUBLIC_DEV_TENANT=<uuid> pnpm dev
```

The backend must run with auth disabled (dev) so `X-Dev-Tenant` is honoured, or
behind the real BetterAuth session in prod.
