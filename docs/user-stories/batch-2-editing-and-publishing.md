# User stories, batch 2: editing and publishing (Resotone Studio)

Status: Draft, 2026-12-18.

Conventions
- Test layer per criterion: Unit, Integration, API, E2E.
- Scenarios use visible text and roles, not selectors.
- UI labels are the English ones from the prototype and the use cases.
- `[CLARIFY: ...]` marks something not decided. All of them are collected at the end. Stories whose title says "(not yet designed)" have no design in the redesign or the prototype; their criteria are the smallest reasonable reading and need the maintainer's answer before they are built.
- Example data (Musikskolen Gasolin', Kobber Natbus, Home, Midnat Havn, `release`, `hero`) is data only. Resotone has no special case for any site.
- Rules for feedback, errors, telemetry and durable work live in `platform-standards.md`. This file refers to it by name and only says what differs.

Decisions applied
- Menu bar replaces the left sidebar. Every function is reachable from one place; "No duplicates".
- The editor is the main view. Pages are switched only in the editor's page tree (and with ⌘K). There is no Content overlay.
- Overlays: one at a time; Media, Global settings, Components, Lists, Tags, Activity, Project settings, Getting started.
- Project roles: Viewer reads, Reviewer also approves pages or sends them back, Editor writes drafts (and edits global settings, media, comments), Publisher also publishes, Admin also changes components and settings.
- Status lamp (Published green, Draft empty, Changed coral) is shown wherever a document appears. Scheduled has no lamp of its own.
- "Publish later", Unpublish and Discard changes are in the publish menu (the arrow next to Publish), not in Info.
- Publishes within one minute are bundled into one webhook call.
- History lives only in the right panel. JSON shows what the delivery API returns.
- Global settings is one overlay with a tab per global component; a project may have several navigations.
- Workflows and staging are later.
- Where an item says Assumed in the use cases, the story keeps it only where a story needs it, and marks it `[CLARIFY]` when the answer changes behaviour.

---

## Epic 5: Studio shell and search

### US-R100 - Find my way with the menu bar
As a signed-in person, I want one bar across the top with every function in it, so that I always know where to go.
- The bar shows on every Studio screen except sign-in screens (E2E).
- Left: logo, organisation name, then "/" and the project name when a project is open (E2E).
- Outside a project the sections are **Projects** and **Members** (E2E).
- Inside a project the sections are **Getting started** (until the person dismisses it, US-R306), **Media**, **Global settings**, **Components**, **Lists**, **Tags** (E2E).
- Right: **Search ⌘K**, **New**, then inside a project the **Activity** icon and the **Project settings** icon, then the **Help** (?) icon and the user menu (E2E).
- The open section is marked in gold; the mark is not the only cue (the item is also exposed as the current page to assistive tools) (E2E).
- A section the person's role cannot use is not shown, or is shown disabled with a reason; it is never a dead click (E2E).
- Each function has exactly one home. Project settings is the icon, and not in the user menu (decided, C1) (Unit).
- Inside the editor the menu bar has no Content or Dashboard item (E2E).
- The name of a section is never cut off. As the window gets narrower the names of the organisation and the project are shortened, then Search is its icon and key and my name my initials, and then the sections are one menu, **Menu** (E2E).

```gherkin
Scenario: Menu bar inside a project
  Given I am signed in and the project "Kobber Natbus" under "Musikskolen Gasolin'" is open
  Then the menu bar shows "Musikskolen Gasolin' / Kobber Natbus"
  And I see Media, Global settings, Components, Lists and Tags
  And I see "Search ⌘K", "New", Activity, Project settings, Help and my user menu

Scenario: Menu bar outside a project
  Given I am on the projects overview
  Then I see Projects and Members
  And I do not see Media or Components

Scenario: Sign-in screens have no bar
  Given I am not signed in
  When I open the sign-in page
  Then the menu bar is not shown
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person; sections follow the project role.
- API: none of its own; reads the session, organisation and project (`GET /api/v1/me`, management API; 401 when signed out).
- User feedback: while the project loads the bar shows the organisation and a placeholder for the project name; if the project cannot be loaded it says "Could not load the project" with a retry, and the bar stays usable for Projects.
- Activity: none.
- Telemetry and errors: `shell.section_opened` (section name only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R101 - Open and close an overlay
As a project member, I want sections to open as windows over the editor, so that I keep my place on the page.
- Clicking a section opens it as a window filling almost the whole screen, with a small margin showing the editor (E2E).
- The title bar reads "<section> over <page title>" and shows an "esc" hint (E2E).
- It closes with the close box, Esc, or a click on the dimmed margin, and Studio returns to the same page (E2E).
- Only one overlay is open at a time; clicking another section replaces it (E2E).
- Esc closes in this order: an open dialog, then an open menu, then the overlay (E2E).
- Focus moves into the overlay on open and returns to the menu bar item on close; focus stays inside while it is open (E2E).
- The projects overview and organisation members are normal pages, not overlays (E2E).
- Unsaved changes in an overlay: closing asks "Discard unsaved changes?" with **Keep editing** and **Discard**. [CLARIFY: the use case says Assumed, not designed. C2] (E2E)
- A control inside an overlay that opens another overlay (for example **Change** on the logo opens Media) must not lose the place. Media opens on top of the overlay that asked, and closing it, with or without a file, returns to that overlay as it was, unsaved changes included (E2E).

```gherkin
Scenario: Open and close Media
  Given I am in the editor on the page "Home"
  When I click "Media"
  Then a window titled "Media over Home" opens with the hint "esc"
  When I press Esc
  Then the window closes and I am on "Home" in the editor

Scenario: Esc closes the dialog first
  Given the Components overlay is open with the "Add field" dialog on top
  When I press Esc
  Then the dialog closes and the overlay stays open
  When I press Esc again
  Then the overlay closes

Scenario: Another section replaces the overlay
  Given the Media overlay is open
  When I click "Lists" in the menu bar
  Then the Lists overlay is open and Media is not
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer.
- API: none.
- User feedback: the overlay shows its own loading state; the editor behind stays as it was.
- Activity: none.
- Telemetry and errors: `shell.overlay_opened`, `shell.overlay_closed` (section name only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R102 - Create something from "New"
As a signed-in person, I want one **New** menu, so that I can start any creation flow from anywhere.
- Inside a project the menu offers **Document**, **Upload media** (opens Media) and **Component or content type** (E2E).
- Always: **Project** and **Organisation** (E2E).
- Items the person's role cannot do are not shown: a Viewer sees no project items; an Editor sees no **Component or content type** (E2E).
- Choosing an item opens the matching dialog or overlay (the same dialogs the stories for documents, media, components, projects and organisations use) (E2E).
- Pressing **New** again, or Esc, closes the menu (E2E).
- Outside a project only **Project** and **Organisation** show (E2E).
- Import from Storyblok is not in this menu. [CLARIFY: the redesign says it is reached from "+ New", the prototype has it in ⌘K, Getting started, the New project dialog and project settings. C4] (E2E)

```gherkin
Scenario: New inside a project as Editor
  Given I am an Editor in the open project
  When I open "New"
  Then I see Document, Upload media, Project and Organisation
  And I do not see "Component or content type"

Scenario: Choose Document
  Given the "New" menu is open
  When I choose "Document"
  Then the dialog "New document" opens
```

**Operations** (rules in `platform-standards.md`)
- Role: signed-in person; each item needs the role of the thing it creates (Editor for Document and Upload media, Admin for Component, as the target story says).
- API: none of its own; the target flows call their own endpoints.
- User feedback: menu opens at once; no loading state.
- Activity: none from the menu itself.
- Telemetry and errors: `shell.new_menu_item_chosen` (item name only).
- Background work: no.
- PR: resotone 5.

### US-R103 - Search and go with ⌘K
As a signed-in person, I want one search box over pages, sections, projects and actions, so that I can get anywhere without the mouse.
- ⌘K (Ctrl+K on Windows and Linux) or **Search ⌘K** opens the window "Go to" with the cursor in the box, on every screen except sign-in screens (E2E).
- Results are grouped: **Pages** (title, slug and status lamp), **Go to** (Media, Global settings, Components, Lists, Tags, Activity, Project settings), **Projects** (every other project the person can open, with its organisation) and **Actions** (US-R104) (E2E).
- Typing filters every group by title and the grey detail text; matching ignores case (Unit, E2E).
- ↑ and ↓ move the selection and wrap around; moving the mouse over a row selects it (E2E).
- Enter or a click opens the selected row: a page opens in the editor, a section opens as an overlay, a project opens in its editor (E2E).
- Opening a project in another organisation switches organisation (E2E).
- Nothing matches: the window says "Nothing found" (E2E).
- Esc, the close box, a click outside, or ⌘K again closes it (E2E).
- Outside a project only Projects and Actions show (E2E).
- Search covers page titles and slugs only, not page content; full-text search is not in the first version (Assumed in the use case) (API).
- Pages and projects the person cannot read never appear (API).
- The search box answers while typing without freezing the window; a slow or failed search shows "Search is not available, try again" and keeps the sections and actions usable (Integration, E2E).
- ⌘K opened inside a text field of the site preview still opens the window and returns focus to the field on close; the preview passes on this one key and nothing else that is typed (Unit, E2E).

```gherkin
Scenario: Go to a page
  Given I am in the project "Kobber Natbus"
  When I press ⌘K and type "midnat"
  Then I see the page "Midnat Havn" under Pages with its slug and status lamp
  When I press Enter
  Then "Midnat Havn" is open in the editor

Scenario: Nothing found
  Given the search window is open
  When I type "zzzz"
  Then I see "Nothing found"

Scenario: Open a project in another organisation
  Given I belong to "Musikskolen Gasolin'" and "Sangakademiet Mew"
  When I search for a project of "Sangakademiet Mew" and press Enter
  Then the menu bar shows "Sangakademiet Mew" and the project is open

Scenario: Wrap around
  Given the first row is selected
  When I press ↑
  Then the last row is selected
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person; results follow project roles.
- API: management API `GET /api/v1/projects/{project}/search?q=` for pages (titles and slugs) and `GET /api/v1/projects` for projects; 401 signed out, 403 and 404 never reveal other projects (a project the person cannot read is simply absent).
- User feedback: loading row "Searching…" while the page list loads; empty "Nothing found"; error "Search is not available, try again".
- Activity: none.
- Telemetry and errors: `search.opened`, `search.result_chosen` (group name only, never the query text). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5 (shell) with page search from resotone 6.

### US-R104 - Run an action from ⌘K
As a signed-in person, I want to run common actions from the search box, so that I do not need the menus.
- Actions: **New document**, **Publish this page**, **Upload media**, **New project**, **New organisation**, **Keyboard shortcuts**, **Log out** (E2E).
- The first three need an open project and a role that allows them; otherwise they are not listed (E2E).
- Typing part of an action's name filters to it; Enter runs it (E2E).
- **Publish this page** follows the same rules as the Publish button, including a block by a required field (US-R132) (E2E, API).
- **Publish this page** publishes at once with no confirmation, like the Publish button (E2E).
- **Log out** ends the session as in the sign-out story and returns to sign-in (E2E).
- If an action's call fails the window closes and the page shows the error message of that action (E2E).

```gherkin
Scenario: Publish from the palette
  Given I am a Publisher and "Midnat Havn" has no empty required fields
  When I press ⌘K, type "publish" and press Enter
  Then I see "Published" and the lamp of "Midnat Havn" is green

Scenario: Editor cannot publish
  Given I am an Editor
  When I press ⌘K and type "publish"
  Then I do not see "Publish this page"

Scenario: Open an action's dialog
  Given I am in the project
  When I press ⌘K, type "new project" and press Enter
  Then the dialog "New project" opens
```

**Operations** (rules in `platform-standards.md`)
- Role: as each action: Editor for New document and Upload media, Publisher for Publish this page, any signed-in person for the rest.
- API: the same endpoints as the action's own story (for example `POST …/documents/{id}/publish`); 403 when the role is too low, 409 or 422 as in US-R132.
- User feedback: as the action; palette closes first.
- Activity: as the action (for example `document.published`).
- Telemetry and errors: `search.action_run` (action name only).
- Background work: as the action.
- PR: resotone 5 (the list), actions from resotone 6, 10 and 13.

### US-R105 - See the keyboard shortcuts
As a signed-in person, I want a list of the shortcuts, so that I can learn them.
- The ? key (when no text field has focus), Help menu › **Keyboard shortcuts**, and ⌘K › **Keyboard shortcuts** open the dialog "Keyboard shortcuts" (E2E).
- It lists: Save ⌘S, Publish ⌘⇧P, Undo ⌘Z, Redo ⌘⇧Z, Search pages, projects and actions ⌘K, Close overlay or dialog Esc, Show shortcuts ? (E2E).
- On Windows and Linux the keys show as Ctrl and Shift (Unit).
- **Close** and Esc close it (E2E).
- The ? key does nothing while typing in a field or in text on the page (E2E).
- Focus is inside the dialog while it is open and returns afterwards (E2E).

```gherkin
Scenario: Open with the question mark
  Given focus is not in a text field
  When I press "?"
  Then the dialog "Keyboard shortcuts" lists "Publish ⌘⇧P"

Scenario: Typing a question mark
  Given I am typing in the field "Headline"
  When I type "?"
  Then the field contains "?" and no dialog opens
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person.
- API: none.
- User feedback: opens at once.
- Activity: none.
- Telemetry and errors: `shell.shortcuts_opened`.
- Background work: no.
- PR: resotone 5.

### US-R106 - Use keyboard shortcuts
As an editor, I want shortcuts for save, publish, undo, redo, search and close, so that I can work fast.
- ⌘S saves the draft (US-R130); the browser's own save dialog does not open (E2E).
- ⌘⇧P publishes (US-R131) for a Publisher or Admin; for an Editor it does nothing and says "You cannot publish" (E2E).
- ⌘Z and ⌘⇧Z undo and redo (US-R122) (E2E).
- ⌘K opens search (US-R103); Esc closes (US-R101); ? shows shortcuts (US-R105) (E2E).
- The editing shortcuts work only when a project is open and a document is open in the editor (E2E).
- Inside an overlay with its own Save (Global settings), ⌘S saves that overlay. [CLARIFY: Assumed in the use case. C5] (E2E)
- On a Mac the shortcuts use ⌘; elsewhere Ctrl (Unit).
- A shortcut pressed while a text field has focus works for ⌘ combinations and is ignored for plain keys such as ? (E2E).

```gherkin
Scenario: Save with the keyboard
  Given I have changed the headline of "Home"
  When I press ⌘S
  Then I see "Saved as draft"

Scenario: Undo
  Given I changed a headline
  When I press ⌘Z
  Then the headline has its earlier value
```

**Operations** (rules in `platform-standards.md`)
- Role: as the action behind the key.
- API: as the action behind the key.
- User feedback: the action's own message.
- Activity: as the action.
- Telemetry and errors: `shell.shortcut_used` (shortcut name only).
- Background work: no.
- PR: resotone 5 (keys) and resotone 6 (editing actions). Note: the prototype wires only ⌘K, Esc and ?.

---

## Epic 6: Editor

### US-R110 - Switch pages in the page tree
As an editor, I want a tree of the project's documents, so that I can open any page.
- Left rail › **Pages** shows a tree of documents and folders; each document has an icon for its content type and a status lamp (E2E).
- **Find a page** narrows the tree by title and slug; a type filter offers **All types** or one content type (E2E, API).
- Folders hold documents and folders, shown indented, and open and close. What is open is remembered while the person works. A search or a filter opens every folder that holds a match and leaves out the others. A folder with nothing in it says "No pages in this folder" (E2E).
- A click on a document opens it: the site in the middle and the document bar switch to it (E2E).
- A legend under the tree explains the lamps, in this order: Published, Draft, Changed since published, Scheduled and Schedule failed (E2E, Unit).
- Pressing **Pages** again hides the panel and gives the site more room (E2E).
- No match shows an empty line "No pages match" with a way to clear the filter (E2E).
- A project with no documents shows "No pages yet" and a **New document** button for those who may create (E2E).
- Global settings never show in the tree (E2E).
- A Viewer sees and opens documents but has no **+** and no **Bin** actions (E2E).
- Switching with unsaved edits asks first, and nothing is lost without a choice (US-R130) (E2E). [CLARIFY: C6, whether Studio also saves by itself]
- **New folder** at the top of the tree makes a folder. A folder's own menu has **New page here**, **New folder**, **Rename** and **Delete**; a Viewer has neither. See US-R126 (E2E).
- A tree longer than its panel scrolls in the panel; the editor around it does not get longer (E2E).

```gherkin
Scenario: Open a page from a folder
  Given the tree shows the folder "releases" with the page "Midnat Havn"
  When I click "Midnat Havn"
  Then the document bar shows "Midnat Havn"
  And Info shows its slug "midnat-havn" in the folder "releases"

Scenario: Filter by type
  Given the project has the types "page" and "release"
  When I choose the type "release"
  Then the tree shows only release documents

Scenario: Search finds nothing
  When I type "zzzz" in "Find a page"
  Then I see "No pages match"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer (read).
- API: management API `GET /api/v1/projects/{project}/documents?q=&type=` returning the tree with id, title, slug, type, status, folderId, and `GET /api/v1/document-folders` with the folders; 401, 403, 404 for an unknown project.
- User feedback: skeleton rows while loading; empty "No pages yet" or "No pages match"; error "Could not load pages" with **Retry**.
- Activity: none.
- Telemetry and errors: `editor.page_opened`, `editor.tree_filtered` (no titles or slugs).
- Background work: no.
- PR: resotone 6.

### US-R111 - Create a document
As an editor, I want to create a document of a content type, so that I can start a new page.
- The dialog "New document" asks for **Title** and **Content type** (the project's content types) (E2E).
- It opens from the page tree **+**, from **New › Document** and from ⌘K › **New document** (E2E).
- **Create** is disabled while the title is empty or no type is chosen (E2E).
- **Create** makes the document as a draft and opens it in the editor (E2E, API).
- **Cancel** or Esc closes without creating (E2E).
- A project with no content types: the dialog says "This project has no content types yet" and points to Components for an Admin; for others it says to ask an Admin (E2E).
- The slug comes from the title (lower case, spaces to dashes, accents removed) and can be changed in Info; it is made unique by adding a number if another document has it. The dialog has no slug field (Unit, API).
- The new document goes in the folder selected in the tree, else in the folder of the open document, else at the top level. The dialog shows which one and can change it (E2E).
- The dialog always asks for a type, and there is no default content type in Project settings. A project with one content type has it chosen already (Unit).
- Creating fails (network, validation): the dialog stays open with the text the person typed and says what went wrong (E2E).
- A Viewer cannot create: no **+**, and the API answers 403 (API).

```gherkin
Scenario: Create a release
  Given the project has the content type "release"
  When I open "New document", enter Title "Midnat Havn", choose "release" and press "Create"
  Then "Midnat Havn" opens in the editor with the lamp "Draft"

Scenario: Title missing
  Given the dialog "New document" is open
  Then the "Create" button is disabled

Scenario: No content types
  Given the project has no content types
  When I open "New document" as an Editor
  Then I see "This project has no content types yet"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: `POST /api/v1/projects/{project}/documents` {title, type, folderId?}; 201; 400 title empty; 403 role; 404 unknown type; 409 slug taken and not made unique.
- User feedback: the button shows a spinner; success opens the document; errors inline.
- Activity: `document.created`.
- Telemetry and errors: `document.created` (type name only, no title).
- Background work: no.
- PR: resotone 6.

### US-R112 - Select a component
As an editor, I want to click a part of the page to edit it, so that I can find the right fields quickly.
- Moving the mouse over the site gives components a faint coral outline; a click gives the clicked one a coral outline and a label with its component name (E2E).
- The right panel switches to **Edit** and shows that component's fields (E2E).
- Left rail › **Layers** shows the document and its components as a tree; a click selects the same way, and the same component is selected on the page, in Layers and in the panel (E2E).
- A click on a nested component (a card in a grid) selects the card, not the grid (E2E).
- Click-to-select on the site needs the bridge in it; without a site the generic preview can be clicked, and Layers and the panel's body list always select (E2E, Integration).
- Layers shows a component's "use as title" field as its label (E2E).
- Keyboard: components in Layers can be reached and selected with arrow keys and Enter (E2E).
- A component the person selects in the site that Studio does not know (a site element without a component) is ignored (Integration).

```gherkin
Scenario: Click a hero
  Given "Home" is open and the site has the bridge
  When I click the hero on the page
  Then the hero has a coral outline labelled "hero"
  And the right panel shows the fields of "hero"

Scenario: Select from Layers
  Given the Layers tree shows "grid" with the card "Concerts"
  When I click "card · Concerts"
  Then the card is selected on the page and in the panel
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer to select; Editor to change.
- API: none (works on the open document; the bridge message is in the preview bridge stories, US-R370 and US-R371).
- User feedback: selection shows at once.
- Activity: none.
- Telemetry and errors: `editor.component_selected` (component name only).
- Background work: no.
- PR: resotone 6 (bridge v2 in resotone 12).

### US-R113 - Edit fields in the right panel
As an editor, I want to change a component's values in the right panel, so that the draft holds my changes.
- The panel shows the path (for example "Home / grid / card"), the component name and **Move up**, **Move down**, **Duplicate**, **Delete** (E2E).
- Below are the component's fields; help text from the field settings shows under each field (E2E).
- Changing a value makes the document "Changed" (published before) or keeps it "Draft" (E2E).
- A value that breaks a field rule (too long, wrong pattern, outside the number range) shows the rule text under the field and does not block saving a draft; it blocks publishing (US-R132) (Unit, E2E). The rules are the API's own, so the field and the publish check never differ.
- Fields with groups show as tabs in the panel (E2E). Not in the prototype.
- Fields with "Show only when" stay hidden until their condition is met and appear and disappear as the other field changes (Unit, E2E).
- Translated fields hold one value per language (US-R120) (E2E).
- At the bottom, "Body of <page>" lists the document's top-level components with **Add component** (E2E).
- A Viewer sees the fields read-only (E2E).
- A required field is marked as required (E2E).

```gherkin
Scenario: Change a headline
  Given the hero is selected on the published page "Home"
  When I change "Headline" to "Welcome"
  Then the lamp of "Home" is "Changed"

Scenario: Conditional field
  Given the field "Link text" is shown only when "Link" is filled in
  When I fill in "Link"
  Then "Link text" appears

Scenario: Viewer is read-only
  Given I am a Viewer
  Then the fields in the right panel cannot be changed
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to change; Viewer reads.
- API: a change is kept in the editor until saved (US-R130); the field rules come from `GET …/schema`.
- User feedback: field errors inline in text; the document bar shows "Unsaved changes".
- Activity: none until saved (the save writes the entry).
- Telemetry and errors: `editor.field_changed` (field type only, never values).
- Background work: no.
- PR: resotone 6.

### US-R114 - Edit text directly on the page
As an editor, I want to type headlines and texts straight on the page, so that I edit in context.
- The check box **Edit text on the page** above the site turns it on; it is off by default (E2E).
- When on, headlines and texts get a dashed coral outline and a text cursor; typing changes the matching field in the right panel too (E2E).
- Fields that are not text (images, links, options) are edited in the panel only (E2E).
- Without a bridge that supports inline editing the check box is disabled with the hint "This site does not support editing on the page", or "The site needs the newer bridge for this" for a site on v1, and everything works with the panel only (E2E).
- Pasted text arrives as plain text, not with the site's styles (Integration).
- A text inside a link, a button or a question that folds can be typed in like any other: a click or a space there does not follow the link, press the button or fold the question (Unit, Integration).
- A Viewer cannot switch it on (E2E).

```gherkin
Scenario: Type on the page
  Given the site supports inline editing
  When I tick "Edit text on the page" and type "Hello" in the headline on the page
  Then the field "Headline" in the right panel says "Hello"

Scenario: Site without the bridge
  Given the site has no bridge
  Then "Edit text on the page" is not available
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: none directly; the bridge talks to Studio in the browser (bridge v2, see US-R370).
- User feedback: the outline shows what is editable; if the bridge stops answering, a line says "The site stopped answering" and the panel remains usable.
- Activity: none until saved.
- Telemetry and errors: `editor.inline_edit_toggled`.
- Background work: no.
- PR: resotone 6 and resotone 12.

### US-R115 - Add a component
As an editor, I want to add a component to the page, so that I can build the page's content.
- **Add component** under the body list, or under a Components field (for example a grid's Items), opens the dialog "Add component" saying "Allowed in body" with one button per allowed component (E2E).
- The list comes from the field's **Allowed components** setting; nothing else is offered (API, E2E). Note: the prototype shows every nestable component for every field.
- Choosing one adds it and selects it (E2E).
- The new component goes right after the selected one when that is in the same list, else at the end of the list (E2E).
- **Cancel** and Esc close the dialog (E2E).
- A field that has reached its **Most** limit does not offer **Add component** and says why (E2E).
- A field with no allowed components says "No components are allowed here" (E2E).
- This is the only way to add a component to a page (E2E).

```gherkin
Scenario: Add a card to a grid
  Given the grid is selected and its field "Items" allows "card"
  When I press "Add component" under "Items" and choose "card"
  Then a card is added to the grid and selected

Scenario: Limit reached
  Given the field "Items" allows at most 3 and has 3
  Then there is no "Add component" under "Items"
  And I see "At most 3 components"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: kept in the draft until saved (US-R130); allowed components from `GET …/schema`.
- User feedback: new component selected at once; errors inline.
- Activity: none until saved.
- Telemetry and errors: `editor.component_added` (component name only).
- Background work: no.
- PR: resotone 6.

### US-R116 - Move, duplicate or delete a component
As an editor, I want to reorder, copy and remove components, so that I can shape the page.
- **Move up** moves the component one place up in its list; at the top it is disabled (E2E).
- **Duplicate** adds a copy right after it, with all values, and selects the copy (E2E).
- **Delete** removes it from the document; a mistake is undone with Undo (E2E).
- A change that would break a field's **Fewest** or **Most** limit is stopped in the editor and says why (Unit, E2E).
- **Move down** moves it one place down; at the bottom it is disabled. Components are moved with the two buttons, not dragged (E2E).
- Deleting a component that has nested components removes them too; the person sees "Deleted hero and 2 components inside it" with **Undo** (E2E).

```gherkin
Scenario: Duplicate
  Given the card "Concerts" is selected
  When I press "Duplicate"
  Then a second card "Concerts" is right after it and selected

Scenario: Delete and undo
  Given the hero is selected
  When I press "Delete" and then Undo
  Then the hero is back in its place

Scenario: Fewest limit
  Given the field "Items" needs at least 1 and has 1
  When I press "Delete" on that card
  Then I see "At least 1 component is needed" and the card stays
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: kept in the draft until saved (US-R130).
- User feedback: result shows at once; blocked changes show a message under the buttons.
- Activity: none until saved.
- Telemetry and errors: `editor.component_moved`, `editor.component_duplicated`, `editor.component_deleted` (component name only).
- Background work: no.
- PR: resotone 6.

### US-R117 - Edit nested components
As an editor, I want to dive into components inside components, so that I can edit a grid of cards one level at a time.
- A Components field (for example **Items** on a grid) lists its components, for example "card · Concerts" (E2E).
- A click on one selects it (US-R112) and the path at the top of the panel shows where I am, for example "Home / grid / card" (E2E).
- **Add component** under the list adds one inside the field (US-R115) (E2E).
- Going back up is by clicking a part of the path, the parent on the page or in Layers (E2E).
- A single-component field shows its one component the same way, or an empty slot with an add button (E2E).

```gherkin
Scenario: Dive into a card
  Given the grid "Items" lists "card · Concerts"
  When I click "card · Concerts"
  Then the path reads "Home / grid / card"
  And the panel shows the card's fields
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: none (draft in the editor).
- User feedback: none needed.
- Activity: none.
- Telemetry and errors: `editor.component_selected`.
- Background work: no.
- PR: resotone 6.

### US-R118 - Write rich text
As an editor, I want to format text in a rich text field, so that the page reads well.
- The field has a toolbar: **Bold**, **Italic**, **Link**, **Heading**, **List**, and **Quote** and **Image** when the field allows them (E2E).
- Only the formatting allowed by the field's settings is shown (Unit, E2E).
- The text is stored as Portable Text, as the JSON view shows (API).
- Quotes and images can be used only when the field allows them. A component inside a text is kept and shown as a box; putting one in comes later, so the setting is not offered to a field that does not have it (Unit).
- A **Link** asks for an address or a page; a page link is stored by id (E2E).
- Pasted formatted text is cleaned down to the allowed formatting (E2E).
- Keyboard shortcuts for bold and italic work in the field (E2E).
- A Viewer sees the text without the toolbar (E2E).

```gherkin
Scenario: Bold text
  Given a rich text field that allows bold
  When I select "Midnat Havn" and press "Bold"
  Then the JSON view shows a strong mark on "Midnat Havn"

Scenario: Heading not allowed
  Given a rich text field that does not allow headings
  Then the toolbar has no "Heading"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: stored with the draft (US-R130) as Portable Text; 422 when a value has formatting the field does not allow.
- User feedback: toolbar state shows at once.
- Activity: none until saved.
- Telemetry and errors: none of its own (no content).
- Background work: no.
- PR: resotone 6.

### US-R119 - Choose a file for an asset field
As an editor, I want to pick a file from the media library for an asset field, so that I can use images and documents.
- The field shows the current file's thumbnail, name and alt text (Unit).
- **Change** opens the media library in a picking mode: the person picks a file and returns to the field with the file set, and the editor and the selected component are unchanged (E2E). [CLARIFY: the prototype opens the Media overlay and replaces the editor's panel; there is no "pick and return". The picker is not designed. C3]
- Media is reached from the menu bar; the picker is the same library in a picking mode (E2E).
- The library shows only the kinds the field allows, and says which they are (E2E).
- When alt text is required (field rule or project rule) and the file has none and is not marked "No alt text needed", Studio asks for it before the file is used (Unit). The rule is the one Media uses: the field's own setting, or the project's.
- A gallery field ("Several files") lets the person pick several in one visit, and put them in order (E2E).
- Removing the file leaves the field empty (E2E).
- Same behaviour in Global settings (US-R150) (E2E).
- **Change** on cards and in SEO defaults has no action in the prototype; it is built in this story (E2E).

```gherkin
Scenario: Pick an image
  Given the hero has an image field that allows images
  When I press "Change" and pick "cover.jpg"
  Then I am back on the hero and the field shows "cover.jpg"

Scenario: File kind not allowed
  Given the field allows images only
  When the library opens from "Change"
  Then "contract.pdf" is not listed
  And I read "This field takes images only."
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: media list `GET …/media?kind=` (see media stories); the choice is a reference stored with the draft.
- User feedback: library loading, empty ("No files yet. Upload one.") and error states as in the media stories.
- Activity: none until saved.
- Telemetry and errors: `editor.asset_picked`.
- Background work: no.
- PR: resotone 6 with resotone 9.

### US-R120 - Switch the content language
As an editor, I want to switch the language I edit, so that I can write every translation.
- The document bar's language menu appears only when the project has more than one language (E2E).
- Picking a language makes translated fields show and save that language's value; fields that are not translated keep one value (E2E, API).
- The JSON view follows the language (US-R138) (E2E).
- A field with no translation is empty in the panel; the site falls back to the default language only if the project allows it (project settings) (E2E).
- The live preview follows the language being edited (E2E).
- Switching with unsaved changes keeps them (E2E).
- A language that is removed from the project no longer shows (E2E).

```gherkin
Scenario: Edit the Danish headline
  Given the project has "da" and "en" and "Headline" is translated
  When I choose "da" and change "Headline" to "Velkommen"
  And I choose "en"
  Then "Headline" still shows the English value
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to write; Viewer to read.
- API: `GET …/documents/{id}?locale=da`; save with `locale`; 422 unknown locale.
- User feedback: field values swap at once; none needed.
- Activity: none.
- Telemetry and errors: `editor.language_switched` (locale code).
- Background work: no.
- PR: resotone 6.

### US-R121 - Check the page at another screen size
As an editor, I want to see the page at tablet and mobile width, so that I know how it looks on those devices.
- Above the site, at the left: **Desktop**, **Tablet** and **Mobile** as three icons with their names; the current one is marked. The generic preview has none, as it does not follow the width (E2E).
- **Tablet** narrows the site window to 768 pixels and **Mobile** to 390; the site lays out for that width (E2E).
- The choice stays while the person switches pages in the same project (E2E).
- Available to every project role (E2E).
- If the window is narrower than the chosen width the site window scales down and keeps its layout width (E2E).
- A Viewer sees the draft of the page too, not only its fields (E2E).

```gherkin
Scenario: Mobile view
  When I press "Mobile"
  Then the site window is 390 pixels wide
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer.
- API: none.
- User feedback: none.
- Activity: none.
- Telemetry and errors: `editor.breakpoint_changed`.
- Background work: no.
- PR: resotone 6.

### US-R122 - Undo and redo
As an editor, I want to undo and redo my changes, so that mistakes cost nothing.
- **Undo** and **Redo**, two icons with their names in the document bar, and ⌘Z, ⌘⇧Z revert and bring back the last change in this document (E2E).
- With nothing to undo or redo the button is disabled (E2E).
- A new change after an undo drops the redo stack (Unit).
- Undo covers field edits, adding, moving, duplicating and deleting components (E2E).
- Older states come from History (US-R137), not from Undo (E2E).
- Undo reaches back through this visit to the document, also past a save; leaving the document empties it (E2E).
- Redo has no action in the prototype; it is built in this story (E2E).
- Undo works with text typed in the page (US-R114) as one step per typing pause (Unit).
- ⌘Z inside a text field undoes the typing of that field first (E2E).

```gherkin
Scenario: Undo and redo a headline
  Given I changed "Headline" from "A" to "B"
  When I press Undo
  Then "Headline" is "A"
  When I press Redo
  Then "Headline" is "B"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: none (in the editor).
- User feedback: change shows at once.
- Activity: none.
- Telemetry and errors: `editor.undo`, `editor.redo`.
- Background work: no.
- PR: resotone 6.

### US-R123 - See and change document info
As an editor, I want to see and edit a document's slug and status, so that its address is right.
- Right rail › **Info** shows **Folder** and **Slug** (editable), **Type** (read-only, a link to the pages of that type), **Status** with its lamp, and the document id (E2E).
- Changing the slug is saved with the draft (E2E).
- A slug with characters outside a to z, 0 to 9, dash and underscore is refused when the project does not allow special characters (project settings) (Unit, API).
- A slug already used by another document is refused with "That slug is used by <title>" (API).
- A slug is a path with "/" for folders (for example `releases/midnat-havn`). The part before the last "/" is always the address of the document's folder: Info shows it, and only the last part can be typed. An API call may send the whole slug when the folder exists, which puts the document in it; when it does not, the call is refused and no folder is made (Unit, API).
- Links and menus that point at the document by id keep working after the slug changes (Integration).
- Publish later is not here; it is in the publish menu (US-R133) (E2E).
- Info shows the tags and the folder, and both can be changed there; see US-R127 and US-R126 (Unit).
- The document id can be copied (E2E).
- A published document whose slug changes, also because it moved or its folder was renamed, gets the new slug live on the next publish. From then on the old address redirects to the newest one, however many times it changed. A document that has the old address now always wins, and a document that is not published any more has no redirect (E2E, Integration).

```gherkin
Scenario: Change the slug
  Given "Midnat Havn" has the slug "releases/midnat-havn"
  When I change the last part to "midnat-havn-2026"
  Then the draft has the slug "releases/midnat-havn-2026"

Scenario: Slug already in use
  Given another document has the slug "about"
  When I change this slug to "about"
  Then I see "That slug is used by About"

Scenario: Special characters not allowed
  Given the project does not allow special characters in slugs
  When I enter the slug "café"
  Then I see an error about allowed characters
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to change; Viewer reads.
- API: `PATCH …/documents/{id}` {slug} (saved with the draft); 409 slug in use; 422 characters not allowed.
- User feedback: inline error under the field; saved with the next Save.
- Activity: `document.slug_changed` (written when saved).
- Telemetry and errors: `document.slug_changed`.
- Background work: no.
- PR: resotone 6.

### US-R124 - Comment on a component
As a project member, I want to leave a comment on a component, so that the team can discuss the page.
- Right rail › **Comments** lists comments, each with the author's initials, the component it is about (for example `hero`), when, and the text (E2E).
- The box "Comment on <selected component>" and the **Comment** button add a comment on the selected component (E2E, API).
- An empty comment cannot be sent; the button is disabled (E2E).
- A new comment appears at once for the author and for others when they reload (E2E).
- Comments are stored on the component (E2E). They appear in the Activity feed (US-R340).
- Viewers may comment (API).
- A comment is plain text; links are not clickable and HTML is shown as text (Unit).
- Mentions, replies and resolving: see US-R128.
- Editing and deleting a comment: see US-R128.
- A comment on a component that is deleted later stays in the list marked "component deleted" (E2E).

```gherkin
Scenario: Comment on the hero
  Given the hero of "Home" is selected
  When I type "Is this the right photo?" and press "Comment"
  Then the list shows my initials, "hero", "just now" and the text

Scenario: Empty comment
  Given the comment box is empty
  Then "Comment" is disabled
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer and up.
- API: `POST …/documents/{id}/comments` {componentKey, text}; `GET …/documents/{id}/comments`; 201; 400 empty text; 403 no access; 404.
- User feedback: the button shows a spinner; error "Could not send the comment, try again" keeps the text.
- Activity: `comment.created`.
- Telemetry and errors: `comment.created` (no text). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6 (comments) with resotone 11 (feed).

### US-R125 - Move a document to the Bin and restore it
As an editor, I want to delete a document and be able to get it back, so that a mistake is not final.
- **Bin** at the bottom of the page tree and in Content opens the same window: what was deleted, newest first, with the title, the type and when. A Viewer has neither (Unit).
- **Move to Bin** is in the document's menu, which is the same on its row in the page tree and in the document bar; the document moves to the **Bin** and is no longer in the tree or the delivery API (E2E, API).
- Deleting a published document needs a Publisher or Admin; an Editor may delete drafts only (API). The status counts as it is when the document is moved, so an Editor's delete is refused if someone published the document a moment before (API, Integration).
- Deleting asks for confirmation naming the document: "Move Midnat Havn to the Bin?" with **Cancel** and **Move to Bin**. It says when the page leaves the site and when unsaved changes are lost (E2E).
- In the Bin each document has **Restore** (always as a draft, with any unpublished changes; a planned publish is dropped; an Editor may) and **Delete for good** (E2E, API).
- **Delete for good** asks "Delete Midnat Havn for good? This cannot be undone." and needs a Publisher or Admin. The document goes with its versions, draft, schedule and comments (E2E, API, Integration).
- Restoring puts it back; if its slug is now taken Studio asks for a new one and suggests a free one (Unit, API).
- An empty Bin says "The Bin is empty" (E2E).
- Webhooks with the event "Deleted" are called when a published document goes to the Bin, and not again when it is deleted for good (Integration).
- The Bin keeps documents for 30 days, or as long as the server's `RESONANS_BIN_RETENTION_DAYS` says, and says so (Unit, Integration).
- Menu items that link to a binned page: see US-R152 (E2E).
- A double-click on **Move to Bin** in the confirmation moves this page only: the second click does not reach what lies under the dialog, such as another page in the list (E2E).

```gherkin
Scenario: Delete and restore
  Given I am a Publisher and "Midnat Havn" is published
  When I choose "Move to Bin" in the menu of "Midnat Havn" and confirm
  Then "Midnat Havn" is not in the tree and the delivery API no longer returns it
  When I open the Bin and press "Restore"
  Then "Midnat Havn" is back in the tree as a draft

Scenario: Editor cannot delete a published page
  Given I am an Editor and "Midnat Havn" is published
  Then I cannot delete "Midnat Havn"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor for drafts and Restore; Publisher for published documents and Delete for good.
- API: `DELETE …/documents/{id}` (to the Bin), `POST …/documents/{id}/restore`, `DELETE …/documents/{id}/permanent` (for good); 403, 404, 409 slug taken on restore, with a free one.
- User feedback: confirmation first; toast "Moved to the Bin" with **Undo**; empty Bin line.
- Activity: `document.deleted`, `document.restored`, `document.purged`.
- Telemetry and errors: same names, no titles.
- Background work: the "Deleted" webhook call goes through the webhook queue (resotone 10). The server empties the Bin of what is older than the retention period, once an hour.
- PR: resotone 6.

### US-R126 - Duplicate, rename and move documents and make folders
As an editor, I want to organise pages in folders and copy or rename them, so that the tree matches how the site is built.
- A folder belongs to one project and has a name and an address made from the name. Folders go in folders, at most three levels deep. A folder cannot be moved. Global settings are never in a folder (Unit, API).
- A folder can be created in the tree, renamed, and deleted when empty. A new name changes the address of every page in it at the next publish of each; the dialog says how many published pages keep their old address until then. When another page has one of the new addresses, nothing is renamed and the page is named (E2E).
- A document can be moved with **Move to folder** in its menu, or with **Folder** in Info. The tree shows it there at once. Its address follows the folder: that is a change to its draft, and visitors get it when the document is published (E2E).
- **Duplicate** in a document's menu makes a draft with the title "<title> copy", a free slug and the same fields and tags, and opens it. Unsaved edits of the open document are saved as a draft first, so the copy has them (Unit, API).
- **Rename** in a document's menu changes its title and not its slug. Where a field of the document is its title, that field is changed. On a published document it is an unpublished change (Unit, API).
- In the tree folders come first, then documents, each by name. There is no order of one's own (Unit).
- A folder that holds documents or folders cannot be deleted, and the dialog says how many it holds. Documents in the Bin do not count: they come back at the top level (Unit, API).
- The role needed is Editor, also for a published document and for a folder that holds some: none of it changes what visitors see (API).

```gherkin
Scenario: Duplicate a page
  Given "Midnat Havn" is open
  When I choose "Duplicate" from its menu
  Then the draft "Midnat Havn copy" is open, with a different slug

Scenario: Move a published page
  Given "Midnat Havn" is published at "midnat-havn"
  When I move it to the folder "Releases"
  Then visitors still find it at "midnat-havn"
  When I publish it
  Then "midnat-havn" redirects to "releases/midnat-havn"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: `POST …/documents/{id}/duplicate` {title?}, `POST …/documents/{id}/rename` {title, baseVersion?}, `PUT …/documents/{id}/draft` {folderId}, `POST …/document-folders` {name, parentId?}, `PATCH …/document-folders/{id}` {name}, `DELETE …/document-folders/{id}`; 409 someone saved since, an address is taken or the folder is not empty; 422 the title is a field without free text, or a fourth level of folders.
- User feedback: result shows at once with a toast; errors inline.
- Activity: `document.duplicated`, `document.moved`, `document.renamed`, `folder.created`, `folder.renamed`, `folder.deleted`.
- Telemetry and errors: same names, no titles.
- Background work: no.
- PR: resotone 6.

### US-R127 - Tag a document and filter by tag
As an editor, I want to put tags on a document and filter the tree by tag, so that I can find related pages.
- Tags are put on a document in Info. They are live at once, also on a published document, and Info says so (Unit).
- In Info the editor adds and removes tags from the project's tags (E2E).
- The page tree gets a tag filter next to the type filter (E2E). Several tags find the pages that have all of them (US-R262).
- The delivery API returns a document's tags and can filter by them (API).
- A tag that is deleted in Tags disappears from documents, and one that gets another technical name is renamed on them (Integration). Decided, see US-R260.
- A document with no tags shows nothing extra (E2E).
- A Viewer sees the tags but cannot change them (E2E).

```gherkin
Scenario: Filter by tag
  Given "Midnat Havn" has the tag "concerts"
  When I choose the tag "concerts" in the page tree
  Then I see "Midnat Havn" and not pages without that tag
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor for drafts; Publisher for a published document, since tags are live at once.
- API: tags in `PATCH …/documents/{id}` {tags}; filter `GET /api/v1/documents/tree?tag=`; delivery `GET /delivery/v1/{type}?tag=`; 422 unknown tag.
- User feedback: tag chips; empty tree filter "No pages with this tag".
- Activity: `document.tags_changed`.
- Telemetry and errors: `document.tags_changed` (counts only).
- Background work: no.
- PR: resotone 4 (tags) and resotone 6 (editor).

### US-R128 - Mention, reply to and resolve comments
As a project member, I want to mention people, reply in a thread and mark a comment as done, so that comments lead to action.
- Typing "@" in the comment box offers the project's active members by name; the arrows and Enter, or a click, choose one, and Esc closes the list. The chosen name becomes a mention (E2E). The list has no roles or addresses: only an Admin sees those (US-R048).
- A mention in a text is marked with the person's name. It is the stored id that makes it a mention, so a name that is only written is plain text; HTML is shown as text (Unit).
- A mentioned person sees the comment under Activity › Mentions and as "1 comment for you" in Waiting; both open the page with Comments open, the component selected and the comment in view, also when its thread is resolved (E2E, API).
- Only an active member of the project can be mentioned; anyone else is refused with 422, and the answer does not say who they are (API).
- A comment can be replied to; replies are shown under it, one level deep (E2E).
- An Editor and up, or the comment's author, marks a comment **Resolved** and reopens it. A resolved thread moves away with an **Undo**, behind "Show resolved" (E2E).
- The author can edit their own comment or reply, and nobody else can, an Admin included. Members are mentioned and checked as in a new comment (Unit, API).
- An edited comment says "edited" (Unit, API).
- The author can delete their own comment or reply, and an Admin any. Studio asks first (Unit, API).
- A deleted comment with replies leaves "Comment deleted", with no text and no name; one without replies goes away. The text, the name and the mentions leave the database (Unit, API).
- A mention leaves Waiting when the person has replied in the thread after it, or the comment is resolved or deleted. There are no read marks; Mentions keeps it until it is deleted (API).
- Comments on a page in the Bin are in neither Mentions nor Waiting, and are back when the page is restored. A page deleted for good takes its comments with it (API).
- A mention sends no mail (E2E).
- Someone who is removed from the project or erased has no name in the comments, and nothing of the project is in their Mentions (API).

```gherkin
Scenario: Mention a colleague
  Given Agnes Hedegaard is a member of the project
  When I write "@Agnes Hedegaard can you check this?" and press "Comment"
  Then Agnes sees the comment under Mentions in Activity

Scenario: Delete a comment that has replies
  Given I wrote a comment and Agnes replied
  When I choose "Delete" in the comment's menu and answer "Delete"
  Then the thread says "Comment deleted" and still has the reply from Agnes
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer to comment, reply, and edit or delete their own; Editor to resolve others'; Admin to delete others'. An API key has no person behind it and gets no mentions.
- API: `POST …/documents/{id}/comments` and `POST …/comments/{id}/replies` {text, mentions[]}, where the text has `@[person id]` at each mention; `PATCH` and `DELETE …/comments/{id}`; `POST …/comments/{id}/resolve` and `…/reopen`; `GET …/comments/mentions`; `GET …/activity/waiting`. 403, 404 (also for another project's), 422 unknown member.
- User feedback: mention list while typing; a resolved thread moves away with a toast; what could not be saved stays in the box with the error above.
- Activity: `comment.created`, `comment.replied`, `comment.resolved`, `comment.edited`, `comment.deleted`; the feed itself is US-R340.
- Telemetry and errors: same names, no text.
- Background work: no.
- PR: resotone 6 and resotone 11.

---

## Epic 7: Publishing and history

### US-R130 - Save a draft
As an editor, I want to save my changes as a draft, so that nothing is lost and nothing goes live.
- **Save** and ⌘S store the draft and say "Saved as draft" (E2E, API).
- A published document then shows the "Changed" lamp; a draft stays Draft (E2E).
- A draft with empty required fields can be saved (E2E, API).
- Webhooks that ask for the event "Draft saved" are called. It is off unless a webhook asks for it, and never sent for a save that publishes. It says which page, and nothing of what is in it (Integration). Decided. It waits 10 seconds, and is dropped when the page is published in that time (`docs/webhooks.md`).
- **Save** is disabled when nothing changed (E2E).
- Save fails (network or a conflict with someone else's edit): Studio says "Could not save, your changes are kept" and offers **Try again**; the person's changes stay on screen (E2E). Decided.
- Whether Studio also saves by itself is not stated. [CLARIFY: C6]
- Leaving the editor (closing the tab, switching project) with unsaved changes warns first (E2E). [CLARIFY: C6]
- A Viewer or a Reviewer has no **Save** (API 403) (E2E, API).
- Save keeps the document's earlier states in History (Integration).

```gherkin
Scenario: Save
  Given I changed the headline of the published page "Home"
  When I press "Save"
  Then I see "Saved as draft" and the lamp of "Home" is "Changed"

Scenario: Save fails
  Given the connection is lost
  When I press "Save"
  Then I see "Could not save, your changes are kept"
  And my change is still in the headline field
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: `PUT …/documents/{id}/draft`; 200; 403 role; 404; 409 changed by someone else since it was opened (see US-R141); 422 a value the type does not allow.
- User feedback: spinner on **Save**; "Saved as draft"; errors with retry.
- Activity: `document.draft_saved`.
- Telemetry and errors: `document.draft_saved`; Sentry only for unexpected errors; no content.
- Background work: yes for the "Draft saved" webhook, through the webhook queue (resotone 10).
- PR: resotone 6.

### US-R131 - Publish a document
As a Publisher, I want to publish a document, so that visitors see it.
- **Publish**, ⌘⇧P and ⌘K › **Publish this page** save and publish in one step and say "Published" (E2E, API).
- The lamp turns green (E2E).
- The delivery API returns the new version straight away (API).
- Webhooks with the event "Published" are called; publishes within one minute are bundled into one call for a build hook (US-R372) (Integration).
- No confirmation step (E2E).
- An Editor does not get **Publish**, but **Send for review** (US-R164) (E2E, API 403)
- A required field is empty: US-R132 (E2E).
- Publishing a document that is already up to date says "Already published" and does nothing (E2E, API).
- Publishing fails: the document stays as it was and Studio says so (E2E).
- A document linking to unpublished pages publishes anyway (E2E). Decided, for a menu see US-R152.
- Changing a published document directly through the API takes a Publisher; an Editor is refused and saves a draft (API 403).
- Where pages must be approved first, a page without an approval is not published: US-R166 (API).

```gherkin
Scenario: Publish
  Given I am a Publisher and "Midnat Havn" is a draft
  When I press "Publish"
  Then I see "Published" and the lamp is green
  And the delivery API returns "Midnat Havn"

Scenario: Editor has no Publish
  Given I am an Editor
  Then I cannot publish
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher.
- API: `POST …/documents/{id}/publish`; 200; 403 role; 404; 422 `required_field_empty` with the field path (US-R132); 409 changed by someone else (US-R141).
- User feedback: spinner; "Published"; error with retry and reference id for unexpected ones.
- Activity: `document.published`.
- Telemetry and errors: `document.published` (type name only). Sentry only for unexpected errors.
- Background work: yes: webhook bundling and delivery (resotone 10); cache invalidation for the delivery API.
- PR: resotone 6.

### US-R132 - Publishing is blocked by a required field
As a Publisher, I want to be told which field stops me publishing, so that I can fix it.
- With an empty **Required** field **Publish** does not publish; Studio selects the component, marks the field and says "<field> is required" (E2E, API).
- The rule text from field settings shows: "The document cannot be published while it is empty" (E2E).
- All empty required fields are listed, not only the first, with a click to jump to each (E2E, API). [CLARIFY: the use case names one field; confirm listing all. C41]
- Saving a draft with empty required fields is allowed (E2E, API).
- The same block applies from ⌘⇧P, ⌘K and Publish later (US-R133) (E2E).
- A required field inside a nested component that the page uses is checked too (Unit).
- A required field in a language other than the one being edited: all languages must be filled, or only the default? [CLARIFY: C42] (Unit)
- Fields with "Show only when" that are hidden are not required (Unit).
- A draft saved while **Publish** runs is checked against the rules before it goes live (API). The same goes for its approval (US-R166).
- The panel has come to rest when the field gets the cursor, also when the field is in another tab: nothing moves under a click that follows (Unit).
- A problem chosen while Publish waits for its answer keeps the cursor; the answer does not move it to the first one (Unit).

```gherkin
Scenario: Required headline empty
  Given the field "Headline" of the hero is required and empty
  When I press "Publish"
  Then the document is not published
  And the hero is selected and I see "Headline is required"

Scenario: Draft is allowed
  Given the same empty field
  When I press "Save"
  Then I see "Saved as draft"
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher.
- API: the publish endpoint answers 422 with `{code: "required_field_empty", fields: [{path, label}]}`.
- User feedback: field marked with text, not only colour; summary above the document: "2 fields need a value before publishing".
- Activity: none (nothing happened).
- Telemetry and errors: `document.publish_blocked` (count of fields only); an expected outcome, not Sentry.
- Background work: no.
- PR: resotone 6.

### US-R133 - Publish later
As a Publisher, I want to schedule a publish, so that a page goes live at a chosen time.
- The arrow next to **Publish** › **Publish later…** opens the dialog "Publish later" with "<title> goes live at the chosen time" and the date and the time (E2E). The cursor starts in the day.
- **Schedule** schedules it and says "Scheduled"; **Cancel** and Esc close without scheduling (Unit, API).
- A time in the past is refused with "Pick a time in the future" (Unit, API).
- At the time the document is published as in US-R131, with the draft as it is then, and webhooks are called (Integration).
- The time is on the clock of the project's time zone, or of the person's own when the project has none; the dialog says which. It is stored in UTC, and a planned page keeps its moment when the project's time zone changes (Unit, E2E). Decided.
- Until then it shows in Activity › Waiting as "1 page is scheduled" and in the feed as "scheduled" (Unit, API).
- A required field empty at the time of scheduling is blocked as in US-R132; one that becomes empty before the time makes the publish fail and the person is told in the document bar and by the lamp. It is not tried again by itself (Integration). Decided.
- Scheduling again replaces the earlier schedule (API). Decided. See US-R139 for seeing and cancelling.
- Only a Publisher or Admin sees the item (E2E).
- Where pages must be approved first, the approval is checked when the publish is planned and again when it runs: US-R166 (API).

```gherkin
Scenario: Schedule a page
  Given I am a Publisher and "Midnat Havn" is a draft
  When I choose "Publish later…", pick tomorrow 09:00 and press "Schedule"
  Then I see "Scheduled"

Scenario: Time in the past
  When I pick yesterday and press "Schedule"
  Then I see "Pick a time in the future" and nothing is scheduled
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher.
- API: `POST …/documents/{id}/schedule` {publishAt}; 201; 403; 404; 422 past time or required field empty.
- User feedback: spinner on **Schedule**; "Scheduled" with the time; errors inline.
- Activity: `document.scheduled`, then `document.published` with "by schedule" when it runs.
- Telemetry and errors: `document.scheduled`, `document.schedule_ran`, `document.schedule_failed` (no titles). Sentry for an unexpected failure of the job.
- Background work: yes. A scheduled-publish job that survives restarts and runs once (resotone 6).
- PR: resotone 6.

### US-R134 - Unpublish a document
As a Publisher, I want to take a page off the live site, so that visitors no longer see it.
- Publish arrow › **Unpublish** is shown only for a published document (E2E).
- Studio says "Unpublished"; the lamp shows Draft; the delivery API no longer returns the page (E2E, API).
- Webhooks with the event "Unpublished" are called (Integration).
- Studio asks first: "Unpublish Midnat Havn?", says that visitors can no longer see it and that the draft stays, and has **Cancel** and **Unpublish** (E2E). Decided.
- Menus that link to the page: the item is left out of what the site gets and flagged in Global settings (US-R152) (E2E). Decided.
- A scheduled publish of the same document is not cancelled by Unpublish; it still runs (Integration). Decided.
- A Viewer, Reviewer or Editor does not see the item (API 403) (E2E, API).
- A double-click on **Unpublish** in the confirmation unpublishes once, and the second click selects nothing on the page under the dialog (E2E).
- It needs no approval, also where publishing does (US-R166) (API).

```gherkin
Scenario: Unpublish
  Given I am a Publisher and "Midnat Havn" is published
  When I choose "Unpublish" and confirm
  Then I see "Unpublished" and the lamp is "Draft"
  And the delivery API does not return "Midnat Havn"
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher.
- API: `POST …/documents/{id}/unpublish`; 200; 403; 404; 409 not published.
- User feedback: confirm dialog, spinner, "Unpublished".
- Activity: `document.unpublished`.
- Telemetry and errors: `document.unpublished`.
- Background work: yes: webhook call and cache invalidation.
- PR: resotone 6.

### US-R135 - Discard changes
As an editor, I want to throw away my unpublished changes, so that the draft is the published version again.
- Publish arrow › **Discard changes** is always there for those who may edit, and enabled only when the document is published and has changes, saved or not (E2E). Changes that are only on screen are taken back there, and nothing is stored. Decided.
- Studio says "Changes discarded"; the draft is the published version; the lamp turns green (E2E, API).
- Studio asks first: "Discard changes to Midnat Havn?" with **Cancel** and **Discard changes**, and says that saved changes stay in History and the others do not (E2E). Decided.
- The discarded changes stay in History and can be restored (US-R137) (E2E). Decided.
- A disabled item says why in words: "Never published", "Not published" for a page that was taken off the site, or "No changes" (E2E). Decided.
- Webhooks are not called (nothing public changed) (Integration). Decided.
- Editor and above may discard (use case); a Viewer may not (API).

```gherkin
Scenario: Discard
  Given "Home" is published and I changed the headline
  When I choose "Discard changes" and confirm
  Then I see "Changes discarded" and the lamp is green
  And the headline has the published value

Scenario: Never published
  Given "New page" was never published
  Then "Discard changes" is disabled
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: `POST …/documents/{id}/discard`; 200; 403; 404; 409 no changes or never published.
- User feedback: confirm dialog, "Changes discarded".
- Activity: `document.changes_discarded`.
- Telemetry and errors: `document.changes_discarded`.
- Background work: no.
- PR: resotone 6.

### US-R136 - Read a document's status
As a project member, I want to see at a glance what visitors see, so that I know what is live.
- The status lamp shows green Published, empty Draft, coral Changed in the page tree, the document bar, ⌘K, Activity rows and Info (Unit).
- The status word is shown next to the lamp wherever there is room, so that colour is not the only cue (Unit).
- The site window's title shows the page's address and "draft": the site's domain when the project has a site, and always the slug. It never shows the preview's own URL, which has a token (Unit).
- The legend under the tree explains them (Unit).
- The lamp has states of its own for Scheduled and for a scheduled publish that failed; the document bar says when (US-R139) (Unit, Integration). Decided.
- The lamp updates when the status changes without reloading, in the same browser (E2E).
- All project roles see it (Unit).

```gherkin
Scenario: Lamp after a change
  Given "Home" is published
  When I change a headline and save
  Then the lamp in the tree, the document bar and ⌘K is coral and says "Changed"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer.
- API: the status is part of the document list and document responses (`status`: `draft`, `published`, `changed`).
- User feedback: none needed.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 6.

### US-R137 - See history and restore a version
As an editor, I want to see a document's versions and bring one back, so that I can undo older mistakes.
- Right rail › **History** lists versions, newest first: what happened (Published, Edited, Created), who and when (E2E, API). What was edited is seen with **Compare**. Decided.
- The newest shows its status; the others have **Restore** (E2E).
- **Restore** makes the old content the new draft, says "Restored as a new draft", and publishes nothing (E2E, API).
- The restore is itself a new entry in History (E2E).
- History is also reached from an Activity row about the page (activity stories) and opens the right rail, with the version the row is about marked (E2E, with US-R343).
- **Compare** on an older version shows what changed since it (US-R168) (Unit).
- History opens with a loading state and an empty state ("No history yet") (Unit).
- A Viewer sees History but has no **Restore** (E2E, API 403).
- A long history loads in pages ("Show older") (API).
- Restoring a version that has a slug now used elsewhere keeps the document's current slug, and the page that has the old one keeps that (Integration). Decided.

```gherkin
Scenario: Restore
  Given "Home" has the versions "Published", "Edited", "Created"
  When I press "Restore" on "Created"
  Then I see "Restored as a new draft"
  And the draft has the content of "Created"
  And the published version is unchanged
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to restore; Viewer reads and compares.
- API: `GET …/documents/{id}/versions` (paged), `GET …/documents/{id}/versions/{version}` (one with its content), `POST …/documents/{id}/versions/{version}/restore`; 403; 404; 409 changed by someone else.
- User feedback: skeleton while loading; "No history yet"; "Restored as a new draft".
- Activity: `document.version_restored`.
- Telemetry and errors: `document.version_restored`.
- Background work: no.
- PR: resotone 6.

### US-R138 - See the page as JSON
As a developer, I want to see a document exactly as the delivery API returns it, so that I can build the site against it.
- Right rail › **JSON** shows id, type, slug, locale, status, updatedAt and the fields with nested components (`_type`, `_key`) (E2E, API).
- **Draft** and **Published** switch the view; the JSON follows the language picked in the document bar (E2E).
- **Published** on a never-published document says "Not published yet" (E2E). Decided.
- **Copy** copies the JSON; a short "Copied" is shown (E2E).
- **Download** saves `<slug>.<locale>.<draft|published>.json`; slashes in the slug become dashes (Unit, E2E).
- A note says it is the same JSON the delivery API returns for `/<slug>` in that locale (E2E). For **Draft** that takes a key that may read drafts, or a preview token. The view puts id, type, slug, locale, status and updatedAt first; the API has the same fields in its own order. Decided.
- The JSON is the real data of the document, not sample data (API). Note: the prototype's JSON is fixed sample data.
- Long JSON scrolls in a box of its own and keeps its indentation (E2E). Decided.
- All project roles may see it; draft JSON needs project read access (API).

```gherkin
Scenario: Download the published JSON
  Given "releases/midnat-havn" is published and the language is "da"
  When I choose "Published" and press "Download"
  Then a file "releases-midnat-havn.da.published.json" is saved

Scenario: Not published
  Given "Draft page" was never published
  When I choose "Published"
  Then I see "Not published yet"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer.
- API: `GET …/documents/{id}/json?state=draft|published&locale=`; the same shape as `GET /delivery/v1/documents/{slug}`; 404 for a state that does not exist.
- User feedback: skeleton while loading; "Not published yet"; error with retry.
- Activity: none.
- Telemetry and errors: `document.json_viewed`, `document.json_downloaded` (the state only).
- Background work: no.
- PR: resotone 6.

### US-R139 - See and cancel a schedule
As a Publisher, I want to see when a page is scheduled and cancel it, so that I am not surprised.
- The document bar shows "Publishes <date and time>" for a scheduled document, and its lamp says Scheduled (Unit). Decided.
- The publish menu has **Cancel schedule** while one exists (E2E, API).
- A schedule can be changed by scheduling again (US-R133) (API).
- The lamp in the page tree says Scheduled too (Unit). Decided.
- A schedule disappears when it has run or when it is cancelled (Integration).
- Waiting in Activity shows the same schedules (Unit, API).

```gherkin
Scenario: Cancel a schedule
  Given "Midnat Havn" is scheduled for tomorrow 09:00
  When I choose "Cancel schedule"
  Then "Midnat Havn" shows no schedule and stays a draft
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher.
- API: `GET …/documents/{id}/schedule`, `DELETE …/documents/{id}/schedule`; 404 none.
- User feedback: "Schedule cancelled"; error inline.
- Activity: `document.schedule_cancelled`.
- Telemetry and errors: `document.schedule_cancelled`.
- Background work: yes: the job from US-R133 must skip a cancelled schedule.
- PR: resotone 6.

### US-R140 - Confirmations for risky document actions
As an editor, I want a pause before something is hard to take back, so that I do not unpublish or discard by mistake.
- Unpublish, Discard changes, Cancel schedule, Move to Bin and Delete for good each open a dialog that names the document and says what will happen (E2E). Decided.
- The dialog's main button names the action, not "OK"; **Cancel** is the first choice for Esc (E2E).
- Publish does not confirm (decided in the prototype) (E2E).
- ⌘K › Publish this page does not confirm either; Unpublish and Discard from ⌘K, if offered, would confirm (E2E). Decided.
- A confirmation dialog traps focus and reads aloud what it will do (E2E).

```gherkin
Scenario: Cancel the confirmation
  Given I chose "Unpublish" on "Midnat Havn"
  When I press "Cancel"
  Then "Midnat Havn" is still published
```

**Operations** (rules in `platform-standards.md`)
- Role: as the action behind it.
- API: none of its own.
- User feedback: the dialog, then the action's own message.
- Activity: none until confirmed.
- Telemetry and errors: `confirm.shown`, `confirm.accepted`, `confirm.cancelled` (action name), counted in one place for every question in Studio.
- Background work: no.
- PR: resotone 6.

### US-R141 - Two people editing one document
As an editor, I want to know when someone else changes the same document, so that we do not overwrite each other.
- When I save and someone else has saved since I opened the document, Studio does not overwrite: it says "<name> saved a newer version" and offers **Reload** and **Keep mine** (E2E, API 409). A question, no lock and no merge. Decided.
- My unsaved changes are never discarded without my choice (E2E).
- Studio does not show who else has the document open. Decided.
- The same check applies to Publish, Unpublish, Restore and Discard (API).
- Global settings has the same problem (US-R155) (API).

```gherkin
Scenario: A newer version exists
  Given Agnes saved "Home" after I opened it
  When I press "Save"
  Then I see "Agnes Hedegaard saved a newer version"
  And my changes are still on screen
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: writes carry the version they were based on (`If-Match` or `baseVersion`); 409 `version_conflict` with the newer version's author and time.
- User feedback: dialog with the two choices; no data lost.
- Activity: none.
- Telemetry and errors: `document.save_conflict` (expected outcome, not Sentry).
- Background work: no.
- PR: resotone 6.

---

## Epic 8: Global settings and navigation

### US-R150 - Edit the site's general settings
As an editor, I want to edit the settings that belong to the whole site, so that the site name, logo and contacts are in one place.
- Menu bar › **Global settings** (and ⌘K › Go to) opens the overlay with the tab **General** (E2E). Decided: the tabs are the first global component that is no navigation, then the navigations, then the rest, each by age.
- The tab shows the fields of the project's general settings component, for example **Site name**, **Logo** (asset with **Change**), **Contact email**, **Address**, **Footer text** (E2E).
- The fields are defined by the project in Components (kind Global); none is built in (API).
- Each global component of the project gets a tab; a new global component gets a tab at once (E2E).
- **Change** on an asset opens the picker (US-R119) (E2E).
- Field rules, help text and required marks work as in US-R113 (E2E).
- A project with no global components shows "No global components yet" and, for an Admin, a link to Components (E2E).
- Translated fields follow a language menu in the overlay (E2E). Decided: the menu is in the panel, and is there when the tab has a translated field.
- An Editor edits; a Viewer reads (E2E, API).
- The prototype's sample data has one global component only; the tab rule applies to however many the project has (E2E).

```gherkin
Scenario: Change the site name
  Given the project has a global component "General" with the field "Site name"
  When I open "Global settings", change "Site name" to "Kobber Natbus" and press "Save"
  Then I see "Saved as draft"

Scenario: A new global component
  Given an Admin has added the global component "Cookie banner"
  When I open "Global settings"
  Then I see a tab "Cookie banner"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to edit; Viewer reads.
- API: `GET …/globals`, `GET …/globals/{component}`, `PUT …/globals/{component}/draft`; 403; 404; 422 a rule broken.
- User feedback: skeleton in the overlay; "Saved as draft"; inline field errors; empty "No global components yet".
- Activity: `global.draft_saved` (see US-R155).
- Telemetry and errors: `global.opened`, `global.draft_saved` (component name only).
- Background work: the "Draft saved" webhook as for documents.
- PR: resotone 7.

### US-R151 - Edit SEO defaults
As an editor, I want default SEO values, so that pages without their own still have a title, description and share image.
- Tab **SEO defaults** shows **Title pattern** (for example `{page} · <site name>`), **Default description** ("Used when a page has no description of its own") and **Default share image** with **Change** (E2E).
- **Save** and **Publish** store them as in US-R155 (E2E).
- Resotone only stores the values; the site applies them through the delivery API (API). Decided.
- The title pattern's placeholders are documented in the field's help text; an unknown placeholder is left as text (Unit, API). Decided.
- **Change** on the share image has no action in the prototype; it uses the picker (US-R119) (E2E).
- The tab exists only if the project has an SEO defaults global component (E2E). Decided: it is Global, not Universal.

```gherkin
Scenario: Set the default description
  Given the project has the global component "SEO defaults"
  When I open the tab "SEO defaults", type a default description and press "Save"
  Then I see "Saved as draft"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: as US-R150 for the SEO component; 422 when the title pattern breaks its rule.
- User feedback: as US-R150.
- Activity: `global.draft_saved`.
- Telemetry and errors: as US-R150.
- Background work: as US-R150.
- PR: resotone 7.

### US-R152 - Edit a navigation's items
As an editor, I want to edit the items of a menu, so that the site's navigation is right.
- A navigation tab (for example **Header**) shows its name and the word "navigation", **Rename** (US-R154), and a table of items: grip, **Label**, **Links to** and **More** (E2E).
- **Links to** shows a page with its slug, or an external address marked "external" (E2E).
- Dragging an item by its grip reorders it; the order is kept with the draft (E2E). Also possible with the keyboard (move up and down) (E2E).
- **Add item** adds an item: a label, and a page (found with the search a link field has) or an address, opened in a new tab or not (E2E, Unit).
- **More** on an item: **Edit** and **Remove** (E2E). Decided: both are in the item's menu.
- Page links are stored by document id, so a renamed page keeps its place (API).
- A linked page that is unpublished or in the Bin: the item stays and is flagged, "page is not published" or "page is gone", and the site does not get it; it is back on the site with the page. Neither **Save** nor **Publish** is refused for it. A new link to a page that does not exist is refused, and the message names the item (E2E, API, Unit). Decided. A page that could not be read is not called gone (Unit).
- An external address must be a valid URL (Unit, API).
- The `navItem` component has `children`, so menus can nest. The table shows a flat list, and a nested item is refused (API). Decided: no nested menus in the first version.
- The prototype has no action for **Add item**, **More** or dragging; all are built in this story.
- An empty navigation says "No items yet" with **Add item** (E2E).

```gherkin
Scenario: Add a page to the header
  Given the tab "Header" lists "Home" and "About"
  When I press "Add item", enter the label "Releases", pick the page "Releases" and save
  Then the table lists "Releases" with its slug

Scenario: Reorder
  Given "About" is above "Releases"
  When I drag "Releases" above "About"
  Then "Releases" is first

Scenario: A linked page is unpublished
  Given the item "Midnat Havn" links to a page that was unpublished
  Then the item shows "page is not published"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: the navigation is a global component's draft: `PUT …/globals/{component}/draft`; 422 for a bad address or a new link to a document that does not exist.
- User feedback: result in the table; "Saved as draft"; empty "No items yet"; errors inline.
- Activity: `global.draft_saved`.
- Telemetry and errors: `navigation.item_added`, `navigation.item_removed`, `navigation.reordered` (counts only).
- Background work: no.
- PR: resotone 7.

### US-R153 - Add a navigation
As a developer, I want to add another navigation, so that the site can have a header, a footer and more menus.
- **Add navigation** under the tabs opens the dialog "Add navigation" asking for **Name** (with "Sidebar" as an example in the empty field) with the hint "A new navigation component. The site asks for it by name in the delivery API" (E2E).
- **Add** creates it and a new tab appears (E2E, API).
- **Cancel** and Esc close without creating (E2E).
- A name that is empty or already taken is refused with a message and the dialog stays open (Unit, API).
- Only Admin (and Developer role) sees **Add navigation** (Unit, API). Decided: a Developer and an Admin add, an Admin renames and removes.
- Each navigation is its own component (API). Decided.
- **Remove navigation** beside **Rename** removes the open navigation for good, with its draft, history and planned publish, also when its document lies in the Bin. Admin only, and navigations only. Studio asks first: the question names the navigation and says that a site that still asks for it gets nothing. The name is free again. Webhooks get `deleted` when it was published, and nothing when it was not. A navigation that a component's field can hold is not removed, and Studio names the field (E2E, API, Integration, Unit). Decided.
- The name may be used in a URL by the site, so letters, digits, dashes and underscores are allowed, a letter first (Unit, API).

```gherkin
Scenario: Add a sidebar navigation
  Given I am an Admin
  When I press "Add navigation", enter "Sidebar" and press "Add"
  Then the tabs include "Sidebar"

Scenario: Name taken
  Given a navigation "Header" exists
  When I enter "Header" in "Add navigation"
  Then I see an error that the name is taken and nothing is added

Scenario: Remove a navigation
  Given I am an Admin and the navigation "Sidebar" is published
  When I press "Remove navigation" and confirm
  Then the tab "Sidebar" is gone
  And the site gets 404 when it asks for "Sidebar"
```

**Operations** (rules in `platform-standards.md`)
- Role: Developer and Admin to add; Admin to remove.
- API: `POST …/globals` {name, kind: navigation}; 201; 403; 409 name taken; 422 name not allowed. `DELETE …/globals/{component}`; 204; 403; 404; 409 a field names it; 422 not a navigation.
- User feedback: spinner on **Add**; the new tab opens; errors inline.
- Activity: `global.navigation_created`, `global.navigation_removed`.
- Telemetry and errors: `global.navigation_created`, `global.navigation_removed`.
- Background work: the `deleted` webhook for a published navigation.
- PR: resotone 7.

### US-R154 - Rename a navigation
As a developer, I want to rename a navigation, so that its name matches what the site asks for.
- **Rename** on a navigation tab opens a dialog with the current name; the person types a new name and saves (E2E). Decided.
- Studio warns: "The site asks for this navigation by name. Change the site as well, or it will stop finding it." and needs a second click to continue (E2E).
- A name that is empty or taken is refused (Unit, API).
- The delivery API serves the navigation under the new name from the next publish; the old name no longer answers. Until then only the old name does, the tab shows "Changed" and says so, and the old name stays taken (API, Integration, Unit). Decided: the old name then gets 404, and does not redirect.
- Admin only (API 403). Decided. A global component that is no navigation can be renamed through the API, and is `global.renamed` in the activity log.
- The prototype's **Rename** has no action.

```gherkin
Scenario: Rename with a warning
  Given a navigation "Header"
  When I press "Rename" and enter "Top"
  Then I see the warning that the site asks for the navigation by name
  When I confirm
  Then the tab is called "Top"
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin.
- API: `PATCH …/globals/{component}` {name}; 200; 403; 404; 409 taken.
- User feedback: warning, then the new tab name; errors inline.
- Activity: `global.navigation_renamed`.
- Telemetry and errors: `global.navigation_renamed`.
- Background work: no.
- PR: resotone 7.

### US-R155 - Save and publish global settings
As an editor and a Publisher, I want to save and publish the global settings, so that the whole site uses the new values.
- **Save** (top right) says "Saved as draft" (E2E, API).
- **Publish** says "Published"; the delivery API returns the new values (E2E, API).
- Publishing is for Publisher and above; an Editor sees **Save** only (E2E, API 403). Decided.
- Required fields empty block **Publish** as in US-R132; **Save** is allowed (E2E, API).
- **Save** and **Publish** cover the open tab only (Unit). Decided.
- Status lamp, History and **Discard changes** are there from the first version: US-R156. Decided.
- Webhooks "Draft saved" and "Published" are called as for documents (Integration). Decided: the first save of a global component sends "Draft saved" once, and a save that publishes sends "Published" alone. **Publish** on one that was never saved saves it first (Unit, API).
- Two people editing the same global settings: as US-R141, with **Reload** and **Keep mine** (API, Unit).
- Closing the overlay with unsaved changes asks first (US-R101) (E2E).
- A failed save keeps the person's changes and says so (E2E).

```gherkin
Scenario: Publish global settings
  Given I am a Publisher and I changed "Site name" and saved
  When I press "Publish"
  Then I see "Published"
  And the delivery API returns the new "Site name"

Scenario: Editor cannot publish
  Given I am an Editor
  Then the overlay has "Save" and no "Publish"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to save; Publisher to publish.
- API: `PUT …/globals/{component}/draft`, `POST …/globals/{component}/publish`; 200; 403; 404; 409 changed by someone else; 422 required field empty.
- User feedback: spinner; "Saved as draft" or "Published"; errors inline.
- Activity: `global.draft_saved`, `global.published`.
- Telemetry and errors: same names, component name only.
- Background work: yes: webhooks, as US-R131.
- PR: resotone 7.

### US-R156 - Status, history and language in Global settings
As an editor, I want global settings to show their status and history and let me switch language, so that they behave like pages.
- The status lamp, History, the language menu and **Discard changes** work on the open tab, as they do on a page (E2E, Unit). Decided.
- A status lamp for each tab shows Published, Draft or Changed (E2E).
- A History list per global component with **Restore** as in US-R137 (E2E).
- A language menu in the overlay for translated fields (E2E).
- **Discard changes** is in the menu under the arrow of **Publish**, for everyone who may edit. It goes back to what is published, also from changes that are not saved. With nothing to discard it is off and says why (E2E, Unit). Decided.

```gherkin
Scenario: Lamp on a tab
  Given I saved a change in "General" that is not published
  Then the tab "General" shows the lamp "Changed"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor to see; Editor to restore and discard (as for documents).
- API: `GET …/globals/{component}/versions`, `…/restore`, `…/discard`.
- User feedback: as documents.
- Activity: `global.version_restored`, `global.changes_discarded`.
- Telemetry and errors: same names.
- Background work: no.
- PR: resotone 7.

---

## Epic 9: Help

### US-R160 - Read the documentation and what's new
As a signed-in person, I want to open the documentation and the changelog, so that I can learn and see what changed.
- Menu bar › **?** › **Documentation** opens Resotone's documentation; **What's new** opens the changelog (E2E).
- Both open in a new browser tab (Assumed in the use case) (E2E).
- The address of each is a setting of the installation with a default to the project's public pages; no address of a particular company is in the code. [CLARIFY: where the docs live is not stated. C66]
- The Help menu shows the same items outside a project, except those that need a project (E2E).
- If an installation has no address for an item it is hidden (E2E). [CLARIFY: C66]
- Both are toasts in the prototype; they become real links in this story.

```gherkin
Scenario: Open the documentation
  Given I am signed in
  When I open the Help menu and choose "Documentation"
  Then the documentation opens in a new tab
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person.
- API: `GET /api/v1/installation` returns the addresses and version (public parts only); 401 when signed out.
- User feedback: menu opens at once.
- Activity: none.
- Telemetry and errors: `help.link_opened` (item name).
- Background work: no.
- PR: resotone 5.

### US-R161 - See the API reference for the project
As a developer, I want the project's API address, id and an example call, so that I can make a first request.
- **?** › **API reference for <project>** shows only inside a project (E2E).
- The dialog "API reference" says "Delivery API for <project>. Read-only, with a key from Project settings" (E2E).
- It shows the **Project id** (read-only) with a **Copy** button (E2E). Note: the prototype has no Copy here; project settings has.
- It shows an example call for the home page: `curl <installation address>/delivery/v1/page/home?locale=da -H "Authorization: Bearer rk_pub_…"`, with the installation's real address and the project's default language (Unit).
- **Full reference** opens the full API reference; **Close** and Esc close (E2E).
- The example key is a placeholder; Studio never prints a real key here (E2E).
- The key names the project (US-R366), so the example call does not use the project id.
- If the project has no published page `home`, the example uses the type and slug of the page that was published first, and is headed by its title (Unit, API). With nothing published it shows `page/home` and says that it answers 404 until a page is published (Unit).

```gherkin
Scenario: Read the example call
  Given the project "Kobber Natbus" is open
  When I choose "API reference for Kobber Natbus" in the Help menu
  Then I see "Delivery API for Kobber Natbus"
  And I see the Project id and a curl example
  When I press "Copy" next to the Project id
  Then the id is on my clipboard
```

**Operations** (rules in `platform-standards.md`)
- Role: project Viewer. The dialog holds no secret, so a Viewer may see the project id (decided, C67).
- API: `GET /api/v1/example-page` gives the page and the default language; the address comes from `GET /api/v1/installation`.
- User feedback: opens at once; "Copied".
- Activity: none.
- Telemetry and errors: `help.api_reference_opened`.
- Background work: no.
- PR: resotone 5 (dialog) with resotone 3 (the delivery schema it links to).

### US-R162 - Report a problem or contact support
As a signed-in person, I want to reach the project or the operator, so that I can get help.
- **Report a problem** opens a new GitHub issue for Resotone in a new tab (E2E).
- **Contact support** opens an email to the installation's support address (E2E).
- When the installation has no support address **Contact support** is hidden (E2E). [CLARIFY: Assumed in the use case. C68]
- The support address is set by the operator of the installation; no address of a particular company is in code (E2E, Integration).
- The operator can point **Report a problem** elsewhere. [CLARIFY: C68 not stated]
- The issue and the mail start empty; Studio fills in nothing personal. It may fill in the version (the installed version) in the issue (E2E). [CLARIFY: C68]
- The prototype uses `support@example.com`; real data comes from the installation setting (US-R385).

```gherkin
Scenario: Contact support
  Given the installation has the support address "support@example.org"
  When I choose "Contact support"
  Then my mail program opens with a new mail to "support@example.org"

Scenario: No support address
  Given the installation has no support address
  Then the Help menu has no "Contact support"
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person.
- API: the address comes from `GET /api/v1/installation`.
- User feedback: none needed.
- Activity: none.
- Telemetry and errors: `help.report_opened`, `help.support_opened`.
- Background work: no.
- PR: resotone 5.

### US-R163 - See the installed version
As a signed-in person, I want to see which version is running, so that I can quote it in a report.
- The bottom of the Help menu shows the version and "self-hosted", for example "Resotone v3.10.0 · self-hosted" (E2E).
- The version comes from the running server, not from the Studio build (API). Note: the prototype's "v0.14.2" is example text.
- If the server and Studio versions differ the menu shows both: "Server v3.10.0, Studio v3.9.0 · self-hosted" (Unit). A build without a version of its own, such as `dev`, is not a difference. Decided, C69.
- The text can be selected and copied (E2E).
- The version is the same for every signed-in person (API).

```gherkin
Scenario: Version in the menu
  Given the server reports version "3.10.0"
  When I open the Help menu
  Then the last line says "Resotone v3.10.0 · self-hosted"
```

**Operations** (rules in `platform-standards.md`)
- Role: any signed-in person.
- API: `GET /api/v1/installation` {version}; 401 when signed out.
- User feedback: shows with the menu; if the call fails the line says "Version not available".
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 5.

## Epic 10: Review and approval

### US-R164 - Send a page for review
As an Editor, I want to ask someone to look at my page, so that it is read before it is published.
- An Editor and up has **Send for review**; a Publisher has it in the publishing menu. It is off when nothing differs from the published page (Unit, API).
- The dialog asks who should look at it: anyone who can approve, or one person. It lists names only (US-R048), only people who can approve, and not the person who sends (Unit, API).
- The page is saved first, and a message can be added. When the save is refused nothing is sent, and the message is kept (Unit).
- The page says "In review" beside its lamp, and above the page who sent it, the message, who is asked and, when the page is published, the way to what changed (US-R168) (Unit).
- Asking one person points the page out to them; anyone who can approve may answer. When the person can no longer approve, or left, the page waits for anyone (API).
- An approved page can be sent again. It is then in review, and the earlier approval is gone (API).
- A page in review can still be edited, and stays in review (API).

```gherkin
Scenario: Send a page for review
  Given I am an Editor and "Midnat Havn" is a draft
  When I press "Send for review", write a message and send it
  Then the page says "In review" and shows my message
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor. An API key with the role may send too.
- API: `POST …/documents/{id}/review` {baseVersion, asked, message}; `GET …/members?review=true`. 403, 404, 409 `version_conflict` or `nothing_to_review`, 422 `not_a_reviewer`.
- User feedback: spinner; "Sent for review"; errors with the reason.
- Activity: `review.sent`.
- Telemetry and errors: `review.sent` (one person or anyone; no names).
- Background work: no. No mail is sent.
- PR: resotone 6.

### US-R165 - Approve a page or send it back
As a Reviewer, I want to approve a page or say what should change, so that only pages someone has read go live.
- A Reviewer, Publisher, Developer and Admin can answer a review. A Viewer, an Editor and an API key cannot: an approval belongs to a person (Unit, API).
- **Send back** needs a message. The message is also a comment on the page (E2E, API).
- **Approve** makes the page "Approved", and it says by whom (E2E, Unit).
- A page that was sent back says who did it and why, until it is sent again, published, discarded or moved to the Bin (E2E, Unit).
- An approval is for exactly the version that was read. Any later change to the draft, by anyone and in any way, ends it, and the page says "Changed since it was approved" (API, Unit).
- When the page changed while it was read, the answer is refused, and Studio shows the page as it is now (API, Unit).
- Of two answers at once the first counts; the second is told that the page is not in review any more (API).
- Publishing the page, discarding its changes and moving it to the Bin end the review (API).
- A Reviewer reads what a Viewer reads, drafts too, and comments. A Reviewer cannot change or publish anything (API).
- The note on the page leads to what changed since it was published (US-R168) (E2E).

```gherkin
Scenario: Send a page back
  Given "Midnat Havn" is in review
  When I press "Send back" and write "The date is wrong"
  Then the page says "Sent back" with my message
  And the message is a comment on the page

Scenario: Approve
  Given "Midnat Havn" is in review
  When I press "Approve"
  Then the page says "Approved" with my name
```

**Operations** (rules in `platform-standards.md`)
- Role: Reviewer, Publisher, Developer or Admin; not Editor. Signed-in people only.
- API: `POST …/documents/{id}/review/approve` {revision}; `POST …/documents/{id}/review/send-back` {revision, message, mentions}. 403, 404, 409 `not_in_review`, `changed_since_read` or `own_change`, 400 without a message.
- User feedback: spinner; the page's state; a refused answer gives the reason.
- Activity: `review.approved`, `review.sent_back`.
- Telemetry and errors: `review.answered` (which answer; no names, no text).
- Background work: no. No mail is sent.
- PR: resotone 6.

### US-R166 - Require approval before publishing
As a project Admin, I want pages to be approved before they are published, so that nobody puts a page live alone.
- Project settings has "Pages must be approved before they are published". It is off from the start, and only an Admin can change it; others see it (Unit, API).
- When it is on, every way to publish a page is refused unless the current version is approved by someone other than the last person who changed it: **Publish**, the API, an API key, the MCP tools, a planned publish, and a direct change to a published page (API).
- A planned publish is checked when it is planned and again when it runs. If it fails then, the page says why (API).
- **Publish** is off while the approval is missing, and the page says so and offers **Send for review** (E2E, Unit).
- While it is on, nobody can approve a page they changed last (API).
- Unpublishing and moving to the Bin are not held back (API).
- Global settings are not pages and are published without approval. The setting says so (Unit, API).
- Turning it on or off is written to the log with who did it (API).

```gherkin
Scenario: Publish waits for an approval
  Given pages must be approved before they are published
  And I changed "Midnat Havn"
  Then I cannot publish it
  When someone else approves it
  Then I can publish it
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin to change it; Viewer to read it.
- API: `GET|PUT /api/v1/settings/approval` {required}. A refused publish is 409 `approval_required`.
- User feedback: the switch saves at once; "Saved"; an error puts it back.
- Activity: `project.approval_required_set`.
- Telemetry and errors: `project.approval_required_set` (on or off).
- Background work: the job that publishes planned pages checks the rule.
- PR: resotone 6.

### US-R167 - Find the pages that wait for review
As a Reviewer, I want to see which pages wait, so that nobody waits for me.
- The page tree says "In review", "Sent back" or "Approved" on each page that is so (Unit, API).
- The tree has the filter "Waiting for review" with the number of pages. It shows the page that has waited longest first (Unit, API).
- A Reviewer starts with the filter on (Unit).
- With nothing waiting it says so, and the filter can be cleared (Unit).
- Activity › Waiting has "2 pages to review" for those who can answer, and "1 page was sent back to you" for the one who sent it; both open the page that has waited longest (Unit, API).
- Waiting counts the pages asked of me or of anyone, not those I sent. No mail is sent (API).

```gherkin
Scenario: A Reviewer opens the project
  Given two pages are in review
  When I open the project as a Reviewer
  Then the tree shows those two, the oldest first
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer sees the states and the filter; the line in Waiting is for those who can answer.
- API: `review` and `sentAt` in the page tree; `reviews` and `sentBack` in `GET …/activity/waiting`.
- User feedback: "No pages are waiting for review".
- Activity: none.
- Telemetry and errors: `editor.tree_filtered` (by review), `activity.waiting.action` (kind).
- Background work: no.
- PR: resotone 6 and resotone 11.

### US-R168 - See what changed on a page
As someone who reviews or publishes, I want to see what changed since the page was published, so that I read only what is new.
- The editor has the view **Changes** beside **Form** and **Visual**, for everyone who can read the page (Unit).
- It compares the page as it is on screen, unsaved changes too, with the published page (Unit).
- The note on a page in review has "See what changed since it was published", which opens the view. It is not there when the page is not published (E2E, Unit).
- Changes are listed in page order, one group for each component: Changed, Added, Removed or Moved. Title, address and the page's other fields come first. An added or removed component does not make the others "moved" (Unit).
- A text shows what was removed, struck through, and what was added, underlined, word by word and never by colour alone. A screen reader says "removed" and "added". Formatting and links that changed are named in words (E2E, Unit).
- An image or a file shows before and now. Other fields show the old and the new value in words, not ids (Unit).
- A field in several languages says which language (Unit).
- **Show on the page** opens Visual with the component chosen. It is not on what was removed (Unit).
- **Compare** on a version in History compares with that version. "Compared with" has the published page and the versions (Unit, API).
- A page that was never published, a page with no changes and a version that cannot be loaded each say so (Unit).
- A component or a field that is no longer in the model is still shown, with the name it was stored with (Unit).
- It changes nothing: no save, no publish and no answer to a review (Unit).

```gherkin
Scenario: Read only what is new
  Given "Midnat Havn" is published, changed and in review
  When I press "See what changed since it was published"
  Then I see each change, with what was removed and what was added
  And I can press "Approve"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer.
- API: `GET …/documents/{id}/versions/{version}` for a version, `GET …/documents/{id}` for the published page. 404 for a version that does not exist and for a document of another project, with the same answer. The comparison is made in Studio.
- User feedback: "3 changes", "No changes", "This page has never been published"; a version that cannot be loaded says so, with **Try again**. A version from before addresses were kept says that its address is not known.
- Activity: none.
- Telemetry and errors: `editor.compared` (with the published page or a version; no names, no text).
- Background work: no.
- PR: resotone 6.
- Not in this story: global settings, comparing two old versions with each other, and bringing back a single field.

---

## Clarifications

Where the use cases or the redesign leave something open. Nothing here is decided.

- C1 Project settings is both an icon and a user-menu item (US-R100). Which stays? Decided: the icon.
- C2 Closing an overlay with unsaved changes: warn? (US-R101)
- C3 Picker that returns a file to the field (US-R119).
- C4 Import from Storyblok in the New menu or not (US-R102).
- C5 ⌘S inside an overlay saves that overlay (US-R106).
- C6 Autosave, and a warning when leaving with unsaved changes (US-R110, US-R130).
- C27 Answered in US-R140: Unpublish, Discard changes, Cancel schedule, Move to Bin and Delete for good ask first; Publish never does.
- C34 Answered in US-R260: a new technical tag follows on every document, a deleted one is taken off.
- C38 Answered in US-R130: Studio says so, keeps the changes on screen and offers Try again.
- C39 Answered in US-R131 and US-R164: an Editor has Send for review where a Publisher has Publish.
- C40 Answered in US-R152: the item stays and is flagged, and the site does not get it.
- C41 List all empty required fields or only the first (US-R132).
- C42 Required fields in other languages (US-R132).
- C43 Answered in US-R133: the project's time zone, else the person's own.
- C44 Answered in US-R133: the document bar and the lamp say so, and it is not tried again by itself.
- C45 Answered in US-R133 and US-R134: scheduling again replaces the schedule, and Unpublish keeps it.
- C46 Answered in US-R135: they stay in History, and no webhook is called.
- C47 Answered in US-R136 and US-R139: the lamp says Scheduled, and the document bar says when.
- C48 Answered in US-R137: it does.
- C49 Answered in US-R168: a version is compared with the page as it is on screen. Two old versions are not compared with each other.
- C50 Answered in US-R137: the document keeps the slug it has now.
- C51 Answered in US-R138: "Not published yet".
- C52 Answered in US-R141: a question with Reload and Keep mine.
- C53 Answered in US-R141: no.
- C54 Answered in US-R150: a menu in the panel, when the tab has a translated field.
- C55 Answered in US-R151: stored only; an unknown placeholder stays as text and the site applies them.
- C56 Answered in US-R151: it is Global.
- C57 Answered in US-R152: both are in the item's menu.
- C58 Answered in US-R152: a flat list; a nested item is refused.
- C59 Answered in US-R153: a Developer and an Admin add, an Admin renames and removes.
- C60 Answered in US-R153: its own component.
- C61 Answered in US-R153: an Admin removes it, for good.
- C62 Answered in US-R154: the old name answers until the next publish, then 404. No redirect.
- C63 Answered in US-R155: a Publisher and up.
- C64 Answered in US-R155: the open tab only.
- C65 Answered in US-R156: all three.
- C66 Where the documentation and changelog live (US-R160).
- C67 Who may see the project id in the API dialog (US-R161). Decided: every role, a Viewer too.
- C68 Support address missing; "Report a problem" pointing elsewhere; what the issue is filled with (US-R162).
- C69 Show a version mismatch between server and Studio (US-R163). Decided: yes, both versions.

