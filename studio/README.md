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
document editor (scalars + field-level da/en). **Sequenced next**:

- grundtone theme mapped onto the theming variables.
- Email doc-type authoring (Beslutning R amendment).

## Folders of pages

The page tree shows folders first, then pages, each by name. A page's slug is its folder's
address and one more part; the editor (`useDraftEditor`) holds only the last part, so what is
typed and the folder cannot disagree. Moving a page or renaming a folder saves at once
through the API, which owns every rule; the new address goes live with the page's next
publish.

- `utils/editor/folders.ts` splits addresses and builds the tree, `usePageFolders` holds the
  project's folders for every part of the screen.
- `FolderField` is the one place to choose a folder: in New document, **Move to folder** and Info.
- A new page goes in the folder that was opened last, else in the open page's.
- A preview address keeps the slashes of `{slug}` and `{path}`, so the site's route must take several parts.

## Review

- `app/utils/editor/review.ts` decides what a page says about its review; `ReviewTag` is the
  state beside the lamp and in the tree, `ReviewNote` the line above the page.
- `mayReview` in `app/utils/workspace.ts` is the one place that says which roles answer a
  review. It is not a rank: an Editor may not. The API checks the same.
- `useDraftEditor` sends and answers; an answer names the revision on screen, so the API can
  refuse one for a page that changed.

## Comments

A mention is stored in the text as `@[person id]`, so a changed name is right everywhere and a
removed person has none. The API gives the names of those who are members now as `mentionNames`.

- `app/utils/editor/comments.ts` is the only place that reads and writes that form: `textParts`,
  `stored` (what was typed, as it is kept) and `written` (the other way, for editing).
- `CommentBox` is the one box, for a comment, a reply and an edit, with the list of members;
  `CommentText` shows a text; `CommentItem` is one comment with its menu.
- `useCommentRights` says what the person may do; the API checks the same.
- Activity opens a page at `?comment=<id>&on=<component key>`; the editor takes that out of the
  address again.

## Activity

`components/shell/ActivitySection.vue` is the project's Activity: what happened, what waits and the
project's numbers (`components/activity/ProjectHappened.vue`), and what the project uses.

- `components/activity/ActivityFeed.vue` is the list of rows with its days, menus and **Load older**.
  It knows nothing of a project: it is told how to `load`, which `kinds` and `members` to filter by,
  the time `zone`, and with `placeOf` where a row leads. A row without a place is text. With
  `exportFile` it has **Export**, which saves what is chosen as `activity.csv`; a project gives it to
  an Admin, and an organisation has none.
- `components/organisation/WhatHappened.vue` is the same list for an organisation, a tab of its members
  page (`/organization?tab=activity`). Its days are on the reader's own clock.
- `utils/activity/said.ts` has one sentence for each action of the server
  (`internal/activity/actions.go`). Its test reads that file, so a new action needs a sentence, in
  English and Danish.
- `utils/activity/project.ts` has the places and the kinds of a project's rows, by role.
- `?overlay=activity&tab=<kind>` opens a project's Activity at one kind, such as `people`.
- `components/activity/ProjectUsage.vue` is the tab **Usage** (`?overlay=activity&tab=usage`), which
  only an Admin has. How its figures are said, and the bars, are in `utils/activity/usage.ts`. A
  figure the server did not count is `null` and never shown as 0.
- Two more addresses belong to a page, and are taken out again: `?history=<time>` opens History at
  the version the page had then, and `?pages=changed` or `?pages=scheduled` shows only those pages in
  the page tree.

## Rich text

The value is Portable Text ([docs/api/rich-text.md](../docs/api/rich-text.md)), edited with TipTap:

- `app/utils/richText/convert.ts` — to and from the editor's document. A block nobody changed comes
  back as the very value it was; in a changed one, everything unknown is carried along.
- `app/utils/richText/schema.ts` — what the editor can hold, its keys and its paste rules. It holds
  every text there is; the field's **Allowed formatting** decides what can be made or pasted.
- `app/components/RichTextField.vue` — the toolbar and the boxes. It is fetched with the first rich
  text shown. TipTap's own undo is off: the page has the one history.

It is not `GTRichText`, which drops formatting it does not know, asks for links by address only and
has an undo of its own. Its style classes are used, so the two look the same.

## Links and references

One picker chooses what a link field, a link in a text and a reference point to:

- `components/editor/TargetPicker.vue` — a tab for each kind that is allowed. An address is stored
  while it is written, and Cancel puts back what was there; a page or a file is stored when it is
  chosen. `LinkField` and `ReferenceField` show what is chosen with `TargetRow`.
- `components/editor/TargetSearch.vue` — the search box and its results. `GTAutocomplete`
  can show the same suggestions, but not what to do when nothing is found, and its results lie over the page.
- `composables/useTargets.ts` — the documents behind the ids. `ComponentPanel` asks for all of a
  document's when it opens, in one call, so a field says at once that its target is deleted or not
  published. While that is not known, nothing is claimed.
- `utils/editor/targets.ts` — where the ids are in a document, and the words for each case.

A reference may allow a global component. It is found and shown like any other, with no address.

## The components of a page

One selection is shared by the page, **Layers** and the panel, for a page and for a global alike:

- `app/utils/editor/componentTree.ts` — where the components of a body are, and adding, moving,
  copying and removing one. Pure functions; a component is known by its `_key`, never by its place.
- `app/composables/useComponentEditor.ts` — the selection, the limits of a field (**Fewest** and
  **Most**) and what a change says. Every change is one step of `useDraftEditor`'s undo. A gallery
  of files has the same two limits; `components/editor/AssetGallery.vue` says how many there are.
- `app/utils/editor/undo.ts` — the steps back, for the page and for one field of it. They reach back
  to when the page was opened, past a save too. `useEditorHistory.ts` decides what ⌘Z is about: the
  field with the cursor first, then the page. A box whose text is not in the document has
  `data-own-undo`, and keeps the browser's own.
- `app/composables/useContentLanguages.ts` — the languages of the project and the one being edited:
  one choice for the panel, the page and the JSON.
- `app/composables/useBodyProblems.ts` — the rules the values on screen break, said under each field.
  The API is asked (`POST /api/v1/problems`), so no rule is written in Studio.
- `app/components/editor/TextCount.vue` — the count under a text with a longest length, in code
  points as the API counts. It is read aloud when typing pauses.
- `app/composables/useTimeZone.ts` — the clock a date with time is shown and typed on: the project's
  time zone, or the browser's when the project has none. The page, the default value of a field and
  Publish later all ask here. `app/utils/zonedTime.ts` does the arithmetic, and `ZoneNote.vue` names
  the zone under the box.
- `app/utils/choices.ts` — the name of a typed choice: in the language of Studio, else in the main
  language, else its value.
- `app/components/ChoicePicker.vue` — one or several choices from a list too long for a drop-down:
  Grundtone's `GTItemPicker` with Studio's words. The server searches. A field on a page and the
  default value of a field both use it.
- `app/components/editor/ComponentPanel.vue` — the path, the buttons and the fields of the selected
  component. `ComponentList.vue` is a field that holds components, `LayersPanel.vue` the tree.
- `app/components/editor/PageTree.vue` — the pages of the project. What was searched for, the
  filters and the place in the list are kept per project while pages change.
- `app/composables/usePageActions.ts` — rename, duplicate, move to the Bin, restore and delete for
  good, and who may. `PageMenu.vue` offers them on a row of the tree and in the document bar;
  `PageDialogs.vue`, `BinDialog.vue` and `NewDocumentDialog.vue` are mounted once, in `app.vue`.
  Whoever shows a list of pages reads it again when `usePagesChanged` counts up.
- `app/components/editor/TagsField.vue` — the tags of a page, in Info. They have no draft: a change
  is live at once.

The editor's frame goes from edge to edge (page meta `fill`, read in `app.vue`):

- `app/pages/[type]/[id].vue` — the document bar over three parts: Pages and Layers (`SideRail.vue`),
  the site, and Edit, Info, Comments, History and JSON (`EditorRail.vue`).
- `app/components/VisualPreview.vue` — the site in a window, with the sizes and the choice of preview
  address over it. It talks only to the origin of the address that is shown.
- `app/utils/editor/previewAddress.ts` — which address a person sees, what is filled in to it, and
  what is wrong with one. `siteAnswer.ts` finds out whether a site without an answer is there at all.
- `app/assets/editor.css` — the icon rails and the quiet buttons, shared by the parts.

**Changes** compares the page on screen with the published page or a version:

- `app/utils/editor/compare.ts` — what was changed, added, removed or moved. Components are matched
  by `_key`. `textChanges.ts` compares the words of a text, with `diff`. Pure functions, no network.
- `app/utils/editor/valueWords.ts` — what a stored value says to a person. `useNames.ts` reads the
  names of pages, files and choices, each once.
- `app/components/editor/ChangesView.vue` — the view. The address has `?view=changes`, and
  `&version=<n>` for a version.

A project without a site to preview gets a generic preview, whose cards can be clicked too. On a real
site, a click selects a component when the page includes the bridge (`internal/bridge`), and **Edit text on the page**
needs v2 of it. `useComponentEditor.ts` decides which typed texts are taken: only those of a plain text field. A site
that answers and has no bridge is said to have none after 10 seconds.

## Dev

```bash
pnpm install
# point at a running Resotone backend + a dev tenant:
NUXT_PUBLIC_API_BASE=http://localhost:3000 NUXT_PUBLIC_DEV_TENANT=<uuid> pnpm dev
```

The backend must run with auth disabled (dev) so `X-Dev-Tenant` is honoured, or
behind the real BetterAuth session in prod.
