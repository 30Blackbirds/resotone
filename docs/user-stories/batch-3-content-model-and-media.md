# User stories, batch 3: content model and media (Resotone Studio)

Status: Draft, 2026-12-18.

Conventions
- Test layer per criterion: Unit, Integration, API, E2E.
- Scenarios use visible text and roles, not selectors.
- Labels are the English labels of the Studio prototype.
- Shared rules (roles, status codes, feedback, audit, telemetry, errors) live in `platform-standards.md`. Operations blocks only say what differs. Endpoint paths are indicative, for example `/api/v1/projects/{project}/components`; the platform standards fix the final shape. Delivery endpoints live under `/delivery/v1/`.
- Status codes used below: 400 malformed request, 403 role too low, 404 not found, 409 conflict (name taken, in use), 413 too large, 415 type not allowed, 422 a rule is violated.
- `[CLARIFY: ...]` marks something the use cases leave open. All are collected at the end.
- Example data (release, hero, genre, Musikskolen Gasolin', Kobber Natbus) is data only. Resotone ships no components, lists or content types and has no special case for any site.

Decisions applied
- Components are stored per project in the database and edited in Studio; documents are validated against the project's components at runtime. A schema change needs no new release of Resotone.
- Four component kinds: Content type, Global, Nestable, Universal.
- Admin changes components, lists, tags and project settings; Editor edits media.
- "Datasources" are called Lists; "blocks" are called components.
- Media is one library per project, reached only from the menu bar; a field's **Change** opens the same library.
- Resotone is open source: nothing in these stories names a customer as behaviour.

---

## Epic 10: Components

### US-R200 - Browse the project's components
As a developer, I want to see all of the project's components grouped by kind, so that I understand the project's schema.
- Menu bar › **Components** opens an overlay; it is also reachable from ⌘K, Activity › This project and Getting started (E2E).
- The left list groups components under **Content type**, **Global**, **Nestable** and **Universal**, each with an icon; an empty group is not shown (E2E).
- Selecting a component shows its name, kind, **Rename** and **Save**, then its fields (name and type) and the settings of the selected field (E2E).
- The note "Drag to change the order editors see. A change takes effect at once, with no new release" is shown; for a Global component the note "A global component is edited in Global settings, not as a page" is shown too (E2E).
- The list is loaded from the project's components only; components of another project are never returned (API, Integration).

```gherkin
Scenario: Components are grouped by kind
  Given the project has the components "page" (content type), "navigation" (global), "hero" (nestable) and "seo" (universal)
  When I open Components from the menu bar
  Then I see the groups "Content type", "Global", "Nestable" and "Universal"
  And "hero" is listed under "Nestable"

Scenario: A global component explains where it is edited
  Given I have opened Components
  When I select "navigation"
  Then I see "A global component is edited in Global settings, not as a page"
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin may edit; read access for other roles is in US-R201.
- API: `GET /api/v1/projects/{project}/components` (200; 403 not a member; 404 unknown project).
- User feedback: skeleton rows while loading; error line with **Try again** on failure; empty state in US-R201.
- Activity: none (read).
- Telemetry and errors: `components.viewed`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 3 (data and API), resotone 8 (screen).

### US-R201 - Empty project and read-only access
As a developer in a new project, I want a clear starting point, and as a non-admin I want to read the schema without changing it, so that nobody breaks it by accident.
- A project with no components shows an empty state with **New component** (E2E). Assumed.
- A Viewer, Reviewer, Editor or Publisher can open Components but sees no **New component**, **Rename**, **Save**, **Add field**, **Duplicate** or **Delete field**; fields are not draggable (E2E). Assumed read-only. `[CLARIFY: may roles below Admin open Components at all, or is it hidden for them?]`
- Every write call from a non-admin is refused with 403 even if the screen is bypassed (API).

```gherkin
Scenario: New project has no components
  Given a project without components
  When I open Components
  Then I see an empty state with the button "New component"

Scenario: An editor cannot change components
  Given I am an Editor in the project
  When I open Components and select "hero"
  Then I can read its fields
  And I do not see "Rename", "Add field" or "Save"
```

**Operations**
- Role: Admin to change; the read rule is a CLARIFY.
- API: the same endpoints; writes return 403 for lower roles.
- User feedback: empty state text "No components yet. Create the first one."
- Activity: none.
- Telemetry and errors: `components.write_denied` (OTel event, expected outcome, not Sentry).
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R202 - Create a component
As a developer, I want to create a component with a technical name and a kind, so that editors can use a new shape of content.
- **New component** (also **New** › **Component or content type**) opens the dialog "New component" with **Technical name** and **Kind** (E2E).
- Kind options read "Nestable, goes inside other components", "Content type, can be a document", "Global, edited in Global settings", "Universal, both" (E2E).
- **Create** adds the component to its group with no fields; **Cancel** closes the dialog and creates nothing (E2E).
- A name already used, or not a valid technical name, is refused with a plain message and the dialog stays open (API 409/422, E2E). Name rules are in US-R210.
- A new Global component gets a tab in Global settings; a new Content type shows in the page tree's type filter and in New document (Integration). Both are checked in the stories of those screens; here only that the kind is stored and delivered.
- No label, icon or group is asked for (E2E).

```gherkin
Scenario: Create a nestable component
  Given I am an Admin and Components is open
  When I press "New component", type "quote", choose "Nestable, goes inside other components" and press "Create"
  Then "quote" appears under "Nestable" with no fields

Scenario: Name already taken
  Given the component "hero" exists
  When I create a component named "hero"
  Then I see that the name is already used
  And no second component is created
```

**Operations**
- Role: Admin.
- API: `POST /api/v1/projects/{project}/components` (201; 409 name taken; 422 invalid name or kind; 403).
- User feedback: button shows a spinner while creating; success selects the new component; errors inline under **Technical name**.
- Activity: `component.created` ("created the component quote").
- Telemetry and errors: `component.created`; no component names in telemetry.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R203 - Rename a component
As a developer, I want to rename a component, so that its name stays accurate.
- **Rename** asks for a new technical name (E2E). Assumed.
- The same name rules apply as on create (US-R210) (API).
- Stored documents, component fields' allowed lists, and "Component: <name>" fields follow the new name; after the rename no document refers to the old name (Integration). Assumed: "Stored documents are updated to the new name."
- The delivery schema and delivered JSON show the new name from then on; the person is warned before confirming that the site's code reading the old name will break (E2E). `[CLARIFY: is a rename allowed at all once documents use the component, and is the warning a blocking confirmation? Rename has no action in the prototype.]`
- Rename is atomic: either every reference changes or none does (Integration).

```gherkin
Scenario: Rename with a warning
  Given the component "quote" is used by 3 documents
  When I press "Rename", enter "pullquote" and confirm the warning
  Then "pullquote" is listed under "Nestable"
  And the 3 documents now use "pullquote"
```

**Operations**
- Role: Admin.
- API: `PATCH /api/v1/projects/{project}/components/{name}` with the new name (200; 409 name taken; 422 invalid; 404).
- User feedback: confirmation dialog with the count of documents affected; spinner; success toast "Renamed".
- Activity: `component.renamed` ("renamed quote to pullquote").
- Telemetry and errors: `component.renamed`; Sentry if the transaction fails unexpectedly.
- Background work: `[CLARIFY: for a project with many documents, is the update done in the request or as a job?]` Default: in one transaction, no job.
- PR: resotone 3, resotone 8.

### US-R204 - Delete a component
As a developer, I want to delete a component I no longer need, so that the schema does not fill with dead shapes.
- There is a **Delete** action for a selected component (not in the prototype) (E2E). `[CLARIFY: the use case says there is no way to delete a component. Confirm that delete is wanted.]`
- Studio first shows where the component is used (documents, fields that allow it) (E2E, API).
- `[CLARIFY: what happens to documents that use a deleted component: refuse delete while used, delete anyway and flag the documents, or remove the data?]` Until decided the safe rule is: refuse with 409 while any document or field uses the component.
- A component that is not used is deleted after the person confirms; **Cancel** keeps it (E2E).

```gherkin
Scenario: Delete an unused component
  Given the component "quote" is used nowhere
  When I choose "Delete" and confirm
  Then "quote" is no longer listed

Scenario: Delete a component in use is refused
  Given the component "hero" is used by 2 documents
  When I choose "Delete"
  Then I am told "hero" is used by 2 documents and it is not deleted
```

**Operations**
- Role: Admin.
- API: `DELETE /api/v1/projects/{project}/components/{name}` (204; 409 in use; 404; 403).
- User feedback: confirm dialog naming the component and the count of uses; error inline.
- Activity: `component.deleted`.
- Telemetry and errors: `component.deleted`, `component.delete_refused`.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R205 - Change a component's kind
As a developer, I want to change a component from one kind to another, so that I can fix a wrong choice without rebuilding it.
- The kind never changes; a new component is made instead, because a change could leave pages without a content type (Unit). Decided.
- The kind is shown as text next to the name, and the API refuses a change with 422 (Unit, API).

```gherkin
Scenario: Kind is fixed after create
  Given the component "hero" is Nestable
  When I look at its header
  Then the kind is shown but cannot be edited
```

**Operations**
- Role: Admin.
- API: `PATCH ...components/{name}` with `kind` returns 422 until decided.
- User feedback: none.
- Activity: none, since the kind cannot be changed.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3.

### US-R206 - See where a component is used
As a developer, I want to see where a component is used, so that I know what a change affects.
- The selected component shows "Used by" with the content types and components whose fields allow or contain it, and how many documents contain it (E2E, API). The prototype shows none (gap).
- A name in "Used by" opens that component with the field selected (E2E). Assumed, as for Lists.
- A component used nowhere shows "Not used" (E2E).
- Components that contain themselves (`navItem.children`) show themselves once, not forever (Unit).

```gherkin
Scenario: Where a component is used
  Given "card" is allowed in the field "page.sections" and used in 4 documents
  When I select "card" in Components
  Then I see "Used by page.sections" and "4 documents"

Scenario: Not used
  Given "quote" is allowed in no field
  When I select "quote"
  Then I see "Not used"
```

**Operations**
- Role: Admin (Editor may read, see US-R201).
- API: `GET .../components/{name}/usage` (200 with fields and a document count; 404).
- User feedback: counts load after the component; a failed count shows "Could not count, try again".
- Activity: none.
- Telemetry and errors: `component.usage_viewed`.
- Background work: no. If counting is slow on big projects it may be cached `[CLARIFY: how fresh must the count be?]`.
- PR: resotone 3 (count), resotone 8 (screen).

### US-R207 - Flag unused components
As a developer, I want unused components marked, so that I can clean up drift.
- A component that no field allows and no document contains shows a quiet "Unused" mark in the list (E2E).
- A filter in the list shows only unused components (E2E). Decided: both the mark and the filter.
- A Content type or Global component with no documents is not "unused" only because it is empty; it is flagged when no document and no field refers to it and it is not a Global component with stored values (Unit). Decided: this is the definition for every kind; a Global component with stored values counts as used.
- The mark is information only; nothing is deleted or blocked (E2E).

```gherkin
Scenario: Unused component is marked
  Given the nestable component "quote" is allowed in no field and used in no document
  When I open Components
  Then "quote" shows "Unused"
```

**Operations**
- Role: Admin.
- API: same usage endpoint as US-R206; the list endpoint may include `unused: true`.
- User feedback: as US-R206.
- Activity: none.
- Telemetry and errors: `components.unused_listed`.
- Background work: no.
- PR: resotone 8.

### US-R208 - Save component changes
As a developer, I want my component changes saved and live, so that editors and the delivery API see the new schema at once.
- **Save** shows "Saved" and the change is stored (E2E).
- The delivery API's `/delivery/v1/schema` shows the change straight after (API).
- Documents are validated against the project's components at runtime; no new release of Resotone is needed (Integration).
- Editors with the editor open see the changed fields after the next reload `[CLARIFY: is a live update of open editors wanted too?]` (E2E).
- A failed save keeps the unsaved changes on screen and says what failed (E2E).
- `[CLARIFY: the note says "A change takes effect at once" yet there is a Save button. Is saving per component, or does every change save at once? Until decided: Save writes all pending changes of the selected component in one step; an unsaved component shows a mark and a warning on close.]`
- Two admins saving the same component: the later save is refused with 409 and asked to reload (API). Assumed; not in the use cases.

```gherkin
Scenario: Save makes the schema live
  Given I added the field "subtitle" to "hero" and have not saved
  When I press "Save"
  Then I see "Saved"
  And the delivery schema for "hero" contains "subtitle"

Scenario: Unsaved changes are warned about
  Given I changed a field's label
  When I close the Components overlay
  Then I am asked whether to save or discard the change
```

**Operations**
- Role: Admin.
- API: `PUT /api/v1/projects/{project}/components/{name}` (200; 409 stale version; 422 invalid; 403); schema read `GET /delivery/v1/schema` (200).
- User feedback: spinner on **Save**; "Saved"; errors list the invalid field and rule.
- Activity: one entry for each field that is added, renamed, given another type or removed ("added the field genre to release"), and one `component.updated` for all the other changes of a save, see US-R212, US-R243.
- Telemetry and errors: `component.saved`; Sentry only if the save fails unexpectedly.
- Background work: no. Schema caches for the delivery API are invalidated at once (Integration).
- PR: resotone 3 (API), resotone 8 (screen).

### US-R209 - Documents that no longer fit are flagged
As a developer, I want documents that break a new rule flagged and not broken, so that a schema change never destroys content.
- After a change that makes documents invalid (a new required field, a removed component, a tighter rule), the documents stay readable and savable; they are flagged in the page tree, and opening one shows what is wrong (E2E, Integration). Assumed.
- Documents that are published stay published and are served as they were (API).
- A flagged document cannot be published until it is valid again (E2E, API).
- The editor shows which field is wrong, using the same wording as the required-field block (E2E).
- **Save** does not say first how many documents a new rule affects; they are flagged in the page tree right after. Decided.

```gherkin
Scenario: New required field
  Given 5 documents of type "release" lack a "genre" value
  When I mark "genre" required and save
  Then the 5 documents can still be opened and saved as drafts
  And publishing any of them says "genre" is required
```

**Operations**
- Role: Admin makes the change; Editor sees the flag.
- API: document validation endpoint and the publish call return 422 with the field list.
- User feedback: flag icon in the page tree; message names the field.
- Activity: none extra; the schema change is logged by US-R208.
- Telemetry and errors: `document.invalid_after_schema_change` (counts only).
- Background work: no; the flags are worked out when the page tree is read.
- PR: resotone 3, resotone 6.

### US-R210 - Valid technical names
As a developer, I want clear rules for technical names, so that names work in the API and in code.
- Each kind of name has one rule, checked by the API and shown in Studio, which refuses a name that is empty, already used in its scope, or not valid, and says which (Unit, API). A component and a field: letters, digits and `_`, a letter first, at most 64 (`navItem`, `nav_item`); the name of a Global component may also have `-` (`main-menu`). A list: the same in lower case, at most 63 (`genres`). A tag: lower case letters, digits, `-` and `_`, a letter or a digit first, at most 63 (`post-punk`, `2026`). A value in a list is free text.
- Uniqueness scope: component names are unique in the project; field names in the component; list names in the project; values in the list; tags in the project (Integration).
- A component cannot be called `schema`, `preview`, `singleton` or `documents`: the delivery API has those addresses. A field can (Unit). Decided.
- Component names ignore case: `Hero` is taken when `hero` exists (Unit, Integration). Field names do not: `title` and `Title` are two fields. List names are lower case only (Unit). Decided.

```gherkin
Scenario Outline: Names are checked
  Given the New component dialog is open
  When I enter "<name>" and press "Create"
  Then I see "<message>"
  Examples:
    | name | message                   |
    |      | A name is required        |
    | hero | The name is already used  |
```

**Operations**
- Role: the role of the screen it is used in.
- API: 409 name taken, 422 not valid.
- User feedback: inline under the name field.
- Activity: none.
- Telemetry and errors: `name.rejected` with reason only.
- Background work: no.
- PR: resotone 3.

### US-R211 - A list of X in one step
As a developer, I want to make "a list of cards" without creating a wrapper component and an item component, so that the schema stays small.
- The redesign asks for this; the use case states it is "not designed in Studio" (only in the importer).
- A **Components** field with an allowed component already covers it (US-R232). Decided: no shortcut. This story is closed by US-R232, and a test proves its scenario.

```gherkin
Scenario: A list of cards without a wrapper
  Given the nestable component "card" exists
  When I add a Components field "cards" to "page" that allows "card"
  Then editors can add several cards to "page" and no wrapper component is needed
```

**Operations**
- Role: Admin.
- API: as US-R212.
- User feedback: as US-R212.
- Activity: `field.added`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 8.

---

## Epic 11: Fields and their rules

### US-R212 - Add a field
As a developer, I want to add a field with a name and a type, so that editors can fill in the new value.
- **Add field** under the list opens the dialog "Add field" with **Name** (technical, for example `subtitle`) and **Type** (E2E).
- Check boxes **Required** (off) and **Translated** (on) are in the dialog (E2E). `[CLARIFY: Translated defaults: see US-R213.]`
- **Add** puts the field at the end of the list and selects it; **Cancel** closes without a change (E2E).
- A name already used in the component, or not valid, is refused with a message (API 409/422, E2E). Rules in US-R210.
- Editors see the new field at once after the component is saved (US-R208) (E2E).
- An unsaved add is not visible to editors or the delivery API (API).

```gherkin
Scenario: Add a text field
  Given I have selected "release" in Components
  When I press "Add field", enter "subtitle", choose "Text" and press "Add"
  Then "subtitle" is last in the field list

Scenario: Name taken
  Given "release" has a field "title"
  When I add another field named "title"
  Then I see that the name is already used
```

**Operations**
- Role: Admin.
- API: `POST .../components/{name}/fields` (201; 409; 422; 403) or part of `PUT` in US-R208.
- User feedback: inline name error; the new field is highlighted.
- Activity: `field.added` ("added the field genre to release").
- Telemetry and errors: `field.added` with the type only.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R213 - Add field and field settings agree on the types
As a developer, I want one list of field types everywhere, so that I can create every type I can later configure.
- The type list in **Add field** and the type in field settings come from the same list (Unit).
- The list contains: Text, Textarea, Rich text, Number, Yes or no, Date, Asset, Option, Link, Reference to a document, Components, **Component: <name>** (one component), Media embed (E2E). Table is US-R214.
- **Component: <name>** is offered in Add field and asks which component (US-R233); none is chosen by itself (Unit). Closes the gap in the use case.
- "Option" and "Options" are one type **Option**; several choices is the setting **Allow several choices** (US-R230) (E2E). `[CLARIFY: confirm that the separate "Options" entry is dropped from Add field.]`
- Text, Textarea and Rich text can be **Translated**, and are by default; no other type can (Unit). Decided.
- A field type that has no settings case never exists: Reference gets its settings in US-R236 (Unit).

```gherkin
Scenario: One component as a field type
  Given I am adding a field to "page"
  When I open the type list
  Then I see "Component" among the types
  And choosing it asks which component to use
```

**Operations**
- Role: Admin.
- API: the types are listed in `GET /api/v1/field-types` or in the schema endpoint so Studio and API agree (200).
- User feedback: none beyond the dialog.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3 (types), resotone 8 (dialog).

### US-R214 - A table field
As a developer, I want a table field type, so that editors can enter rows and columns such as a price list.
- The redesign asks for **table**; neither the Add field list nor the settings have it, and the importer turns tables into a Components field of rows (gap).
- There is no Table type: a table is a Components field of rows. Decided.
- The importer maps a table to that (US-R353).

```gherkin
Scenario: No table type yet
  Given I add a field to a component
  When I open the type list
  Then "Table" is not offered
```

**Operations**
- Role: Admin.
- API: none until decided.
- User feedback: none.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: undecided (resotone 3 if wanted).

### US-R215 - Reorder fields
As a developer, I want to drag fields into the order editors should see, so that the form follows the content.
- Each row has a grip; dragging moves the field and the new order is kept when saved (E2E).
- Editors see the fields in that order in the right panel, also within a group (US-R238) (E2E).
- A keyboard way exists: with the grip focused, arrow keys move the field up or down (E2E). Accessibility; the use case does not name it.
- Dragging with one field only has no effect (E2E).
- The delivery API returns fields in the saved order in the schema (API).
- **More** on a row has **Move up** and **Move down**, for who cannot drag. The focus stays on the row's menu, and a screen reader is told the field's new place (Unit).

```gherkin
Scenario: Reorder
  Given "release" has the fields "title", "cover", "genre"
  When I drag "genre" above "cover" and press "Save"
  Then editors see "title", "genre", "cover" in that order
```

**Operations**
- Role: Admin.
- API: order is part of `PUT .../components/{name}` (position list) (200; 422 unknown field).
- User feedback: the row follows the pointer and the others make room for it; "Saved".
- Activity: `component.updated`.
- Telemetry and errors: `field.reordered`.
- Background work: no.
- PR: resotone 8 (the prototype does not build dragging).

### US-R216 - Open a field's settings
As a developer, I want a field's settings in three tabs, so that I find a rule where I expect it.
- Clicking a field opens its settings beside the list in three tabs: **General**, **Rules**, **Display** (E2E).
- The header shows the field's name and type, **Duplicate** and **Delete field** (E2E).
- Types with no type-specific rules show "This type has no further rules" under Required and Default value (E2E).
- Switching to another field with unsaved changes keeps the changes in the draft of the component (E2E).

```gherkin
Scenario: Settings in three tabs
  Given "release" has the field "genre"
  When I click "genre"
  Then I see the tabs "General", "Rules" and "Display"
  And the header shows "genre", its type, "Duplicate" and "Delete field"
```

**Operations**
- Role: Admin; others read-only (US-R201).
- API: field data is part of the component read (200).
- User feedback: none.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8.

### US-R217 - Label and help text of a field
As a developer, I want a field to have a label and a help text, so that editors know what to enter.
- **Label** is what editors see; if empty it defaults to the technical name with spaces and a capital ("cover_image" shows as "Cover image") (Unit, E2E).
- **Help text** shows under the field in the editor and is optional (E2E).
- Label and help text are in one language and are not translated. Decided.
- The delivery schema carries label and help text for coding agents (API).

```gherkin
Scenario: Default label
  Given a field "cover_image" has no label
  When an editor opens a document
  Then the field is shown as "Cover image"
```

**Operations**
- Role: Admin.
- API: part of `PUT .../components/{name}`.
- User feedback: live preview of the label under the field.
- Activity: `component.updated`.
- Telemetry and errors: `field.updated` with the changed property names only.
- Background work: no.
- PR: resotone 8.

### US-R218 - Rename a field's technical name
As a developer, I want to rename a field's technical name and have stored values follow, so that I do not lose content.
- **Technical name** says "Used in the API. Changing it renames stored values" (Unit).
- After a rename, stored values of every document of the component sit under the new name, drafts, published versions and history alike (Unit, Integration). Decided: the versions in History are rewritten too.
- Studio warns before saving that a site that reads the old name stops finding the values (Unit). Decided.
- A name already used in the component is refused (409) (API).
- Rename plus other changes in one save is one atomic change (Integration).

```gherkin
Scenario: Rename moves stored values
  Given "release.genre" holds values in 12 documents
  When I rename "genre" to "style" and save after the warning
  Then the 12 documents show their values in "style"
  And the delivery schema has "style" and no "genre"
```

**Operations**
- Role: Admin.
- API: part of `PUT .../components/{name}` with the old and new name (200; 409; 422).
- User feedback: warning dialog with the old and the new name; spinner during save.
- Activity: `field.renamed`.
- Telemetry and errors: `field.renamed`.
- Background work: no, the values are renamed in the request. Decided.
- PR: resotone 3, resotone 8.

### US-R219 - Change a field's type
As a developer, I want to change a field's type and see first what would be lost, so that I never lose content by surprise.
- The **Type** control says "Changing the type converts values where it can, and shows you first what is lost" (Unit).
- At **Save**, Studio shows a dialog with how many values fit and how many are removed, which ones, from where and which are live. The person confirms or presses **Cancel** (Unit, API, E2E). Only exactly what was shown is removed; if a document was saved in the meantime it asks again (Unit, Integration).
- **Cancel** leaves type and values unchanged (Unit, E2E).
- A type change with no stored values needs no warning (Unit). When rules are dropped, the dialog still says which.
- Values follow by one table that the preview and the save share (Unit, Integration, API). Decided: text, textarea and rich text to each other; number, date, choice and address to text; text to a number, date, choice, link or embed where it reads as one; one component and a list of components to each other. Every other pair loses the values. Published content, drafts, planned publishes and the bin change at once; History keeps its versions, and restoring one converts it. A write checked against the old field is refused (Integration).
- Rules of the old type that do not apply to the new type are dropped and shown in the dialog (Unit).

```gherkin
Scenario: Type change shows what is lost
  Given "release.year" is a Text field with values in 10 documents, 2 of which are not numbers
  When I change its type to "Number"
  And I press "Save"
  Then Studio shows that 8 of 10 values fit and that 2 are removed
  And nothing changes until I press "Remove 2 values and save"
```

**Operations**
- Role: Admin.
- API: `POST .../components/{id}/fields/{field}/type-preview` returns counts and values (200); then `PUT` applies it (200; 409 `confirm_dropped`; 422).
- User feedback: counts in a dialog; spinner during conversion; error with the reason.
- Activity: `field.type_changed`.
- Telemetry and errors: `field.type_changed` with old and new type only.
- Background work: none. Decided: in the save, in one transaction.
- PR: resotone 3, resotone 8.

### US-R220 - Translated or one value for all languages
As a developer, I want to say whether a field is translated, so that each language gets its own value only where it should.
- **Translated** says "Each language gets its own value. Off: one value for all languages" (Unit).
- A translated field shows a value per project language in the editor, the language switch applies (E2E).
- A non-translated field shows one value in every language (Unit).
- Turned off with values in it, each document keeps the value in the main language, or the first language with one when that is empty; the others are removed after the dialog of US-R219 says which (Unit, Integration). Turned on, the value becomes the main language's and nothing is lost, which is said under the box (Unit, Integration). Decided.

```gherkin
Scenario: One value for all languages
  Given "release.catalogNumber" is not translated
  When an editor switches the content language from "en" to "da"
  Then the field shows the same value
```

**Operations**
- Role: Admin.
- API: part of `PUT`; a preview call like US-R219 if values exist.
- User feedback: dialog as US-R219.
- Activity: `component.updated`.
- Telemetry and errors: `field.translated_changed`.
- Background work: as US-R219.
- PR: resotone 3, resotone 8.

### US-R221 - A required field
As a developer, I want to mark a field as required, so that a document cannot be published without it.
- **Required** says "The document cannot be published while it is empty" (E2E, API). The block itself is US-R132.
- A draft can be saved with the field empty (API).
- Making a field required when documents already lack it: those documents can be saved but not published until filled (Integration). Assumed. See US-R209.
- The rule applies to every document of the component, including components nested in other documents (Integration).
- For a translated field, required applies per language `[CLARIFY: required in every project language, or only the default?]`.

```gherkin
Scenario: Required blocks publishing only
  Given "release.title" is required
  When an editor saves a draft with an empty title
  Then the draft is saved
  And publishing it is blocked with "title is required"
```

**Operations**
- Role: Admin.
- API: publish call returns 422 with the field list when a required field is empty.
- User feedback: required marker (asterisk) on the field in the editor.
- Activity: `component.updated`.
- Telemetry and errors: `publish.blocked_required` (OTel event, expected).
- Background work: no.
- PR: resotone 3, resotone 6.

### US-R222 - A default value
As a developer, I want a default value filled in on new documents, so that editors start with sensible content.
- **Default value** says "Filled in on new documents" (Unit).
- The default is applied when a document or a nested component is created, at every depth, not to existing documents. A value that was sent is kept, also an empty one, and a later save fills in nothing (Unit, API).
- The control for the default matches the field's type (a choice for Yes or no and for Option, a date picker for Date, with a time when the field has one) (Unit).
- A default that breaks the field's own rules is refused when saving the component, also one that is not in the list the field takes its choices from (API 422, Unit). A stored default that breaks a rule because its list changed later is refused only when the default or the list of the field is changed (Unit, API).
- For a translated field the one default is copied to every language (Unit). Decided: no default per language.

```gherkin
Scenario: Default on a new document
  Given "release.published" is a Yes or no field with default "Yes"
  When an editor creates a new release
  Then "published" is already "Yes"
```

**Operations**
- Role: Admin.
- API: part of `PUT`.
- User feedback: inline error if the default breaks a rule.
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R223 - Rules for Text and Textarea
As a developer, I want length and pattern rules on text, so that editors enter well-formed values.
- **Shortest** (placeholder 0) and **Longest** in characters; Text suggests 80, which is not saved by itself; Textarea shows "No limit" (Unit).
- **Pattern** is an optional regular expression the value must match (E2E).
- Shortest greater than Longest, a negative number, and an invalid regular expression are refused when saving the component with a message (Unit, API 422).
- Values outside the rules are saved in a draft and named while they are typed, and cannot be published (Unit, API). Decided.
- Length is counted in characters (code points), not bytes (Unit).
- The editor shows the allowed length and the current count under a field with a limit. What is too long is said in words and never cut, and the count is read aloud when typing pauses (Unit). Decided.
- Only the server reads the pattern, as Go's RE2; the browser asks it when typing pauses, so the two cannot differ (Unit). Decided.

```gherkin
Scenario: Pattern is checked
  Given "release.catalogNumber" has the pattern "^[A-Z]{3}-\d{3}$"
  When an editor enters "abc"
  Then the field shows that the value does not match the pattern
  And the document cannot be published
```

**Operations**
- Role: Admin.
- API: publish returns 422 with field and rule; component save returns 422 for a bad pattern.
- User feedback: inline under the field in the editor and in settings.
- Activity: `component.updated`.
- Telemetry and errors: `field.rule_violated` (counts by rule kind, no values). Pattern evaluation is time-limited to avoid runaway expressions (Unit).
- Background work: no.
- PR: resotone 3, resotone 6.

### US-R224 - Rules for Rich text
As a developer, I want to choose which formatting rich text allows, so that editors keep to the design.
- **Allowed formatting**: Headings, Bold and italic, Links, Lists (on by default), Quotes, Images, Components inside text (off by default) (E2E).
- The editor toolbar offers only the allowed formatting (E2E).
- Removing a formatting that documents already use: existing text keeps it, and the next publish says that it is not allowed; a button in the field removes it (Unit). Decided.
- Pasted text that carries a disallowed formatting is stripped of it (E2E). Assumed.
- Later, not in M3: which components may go inside text is settled before the import from Storyblok (M13). Until then **Components inside text** is offered only to a field that already has it (Unit). Decided.

```gherkin
Scenario: Toolbar follows the rules
  Given "release.body" allows only "Bold and italic" and "Links"
  When an editor opens the field
  Then the toolbar has bold, italic and link and no heading or quote button
```

**Operations**
- Role: Admin.
- API: part of `PUT`; document validation rejects disallowed node kinds on publish (422).
- User feedback: toolbar changes on next load.
- Activity: `component.updated`.
- Telemetry and errors: `field.updated`.
- Background work: no.
- PR: resotone 3, resotone 8, resotone 6 (toolbar).

### US-R225 - Number rules
As a developer, I want limits on a number, so that a price or a year cannot be nonsense.
- The use case says a number has only Required and Default value ("This type has no further rules") and calls that thin; the redesign lists no rules for Number (gap).
- Number has **Smallest**, **Largest** and **Whole numbers only**, and no Step (Unit). Decided.
- Smallest greater than Largest is refused when saving the component (Unit, API 422); a value outside the range is saved in a draft and cannot be published (API); the arrows of the editor's input stay within the range and, for whole numbers, on them (Unit).
- A number is a floating point number, exact to about 15 digits: a price keeps its value. Decided.

```gherkin
Scenario: Number within range
  Given "release.year" is a Number with smallest 1900 and largest 2100
  When an editor enters 1850
  Then the field shows the value is below 1900
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; publish returns 422.
- User feedback: inline errors.
- Activity: `component.updated`.
- Telemetry and errors: `field.rule_violated` (kind only).
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R226 - Yes or no
As a developer, I want a Yes or no field, so that editors can switch an option on or off.
- Only Required and Default value apply; the tab says "This type has no further rules" (E2E).
- With Required off, the editor shows one box to tick. With Required on, it shows **Yes** and **No** with neither chosen until somebody chooses, wherever the field is shown (Unit). Turning Required on or off changes no stored value (Unit). Decided.
- Required on a Yes or no field means "must be answered", not "must be Yes": No can be published, no answer cannot (Unit, E2E). Decided.
- The delivery API returns `true` or `false`, and leaves the field out while nobody has answered (API). Decided.
- The default value is None, Yes or No; None leaves the field unanswered (Unit). Decided.

```gherkin
Scenario: No further rules
  Given I select a Yes or no field and open "Rules"
  Then I see "Required" and "Default value"
  And I see "This type has no further rules"
```

**Operations**
- Role: Admin.
- API: as US-R212.
- User feedback: none.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R227 - Rules for Date
As a developer, I want a date field with an optional time and range, so that editors pick valid dates.
- **Include time** is off by default; on, editors pick a date and a time (E2E).
- **Earliest** and **Latest** are an optional range; editors can only pick within it (E2E).
- Earliest after Latest is refused when saving the component with a message (Unit, API 422). Assumed.
- A date is stored as ISO 8601; one with a time as an instant, with its offset. Editors see and type it on the clock of the project's time zone, which is named under the field; a project with none shows each person their own, named too (Unit, E2E). Decided. The zone is a setting of the project (US-R041), and a stored time never changes because the zone does (E2E).
- A stored date outside a later-tightened range is flagged, not changed (Integration). See US-R209.
- The delivery API returns ISO 8601: a date as `YYYY-MM-DD`, and a date with time with its offset (API).
- For a date with a time, Earliest and Latest are whole days in the project's time zone, or in UTC when it has none (Unit, API). Decided.
- An hour that clocks skip in spring is taken as the same time after the change; an hour that comes twice in autumn is the first of the two (Unit). Decided.

```gherkin
Scenario: Range is enforced
  Given "concert.date" has Earliest "2027-01-01"
  When an editor picks "2026-12-31"
  Then the picker does not allow it
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; 422 on a bad range.
- User feedback: inline error.
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R228 - Rules for Asset
As a developer, I want to say which files an asset field takes, so that editors pick the right kind of file.
- **Allowed files**: Images (on by default), Videos, Audio, Documents; at least one is on (E2E, Unit).
- **Require alt text** is on by default (E2E). Precedence with the project rule: US-R229.
- **Several files** "Turns the field into a gallery" (E2E). The delivered value is then a list (API).
- The media picker (US-R290) shows only allowed kinds (E2E).
- **Fewest** and **Most** limit the number of files, only while **Several files** is on; empty is no limit (Unit). A fewest above the most, a negative number and a limit on a field for one file are refused with 422 (Unit, API). A draft is saved whatever the number. Publishing, a planned publish and a change to a live page wait until it fits, and say how many files are missing or too many (Unit, API, E2E). What is published stays up. Decided.
- Changing the allowed kinds does not change files already chosen; those are flagged on publish if they no longer match (Integration). Assumed.
- Switching a single-file field to Several files keeps the existing file as the first item; the reverse keeps the first and shows what is dropped (Unit, Integration, API, E2E). Nothing is dropped before it is confirmed, also through the API. It covers published content, drafts, planned publishes and the bin; History keeps what a version had, and restoring one converts it. The files stay in Media.

```gherkin
Scenario: Only images offered
  Given "hero.image" allows Images only
  When an editor presses "Change" on the field
  Then the Media library offers images only
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; setting an asset of a wrong kind returns 422.
- User feedback: picker shows a note "Only images are allowed here".
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 8, resotone 9.

### US-R229 - Alt text: project rule and field rule
As a developer, I want one clear rule for which alt text requirement wins, so that editors are not asked inconsistently.
- Project settings › Media has **Require alt text on images**; an asset field has **Require alt text**. The use cases do not say which wins.
- The project rule is a floor and the field can only add. That is: alt text is required if the project rule is on **or** the field rule is on (Unit).
- If the project rule is on, the field's check box is shown on and cannot be turned off, with the hint "Required by the project" (E2E).
- Alt text lives on the file (US-R282); "required" means the file must have alt text before it can be used in a field that requires it (API).
- Decided: when a project switches the rule on later, existing images without alt text are flagged but do not block publishing. The project setting itself is US-R314.

```gherkin
Scenario: Project rule is a floor
  Given the project requires alt text on images
  And the field "hero.image" has "Require alt text" off
  When an editor chooses an image with no alt text for "hero.image"
  Then Studio asks for alt text before the image can be used
```

**Operations**
- Role: Admin sets both rules; the project rule is US-R314.
- API: file selection returns 422 `alt_required` when a file without alt text is chosen under a rule.
- API: the same holds for a direct create, replace or patch of a document. An image the document already holds, shown or hidden by a condition, is not newly chosen.
- User feedback: alt text prompt in the picker.
- Activity: none extra.
- Telemetry and errors: `media.alt_required`.
- Background work: no.
- PR: resotone 8, resotone 9, resotone 10.

### US-R230 - Rules for Option from a list
As a developer, I want an option field to take its choices from a shared list, so that values are the same everywhere.
- **Choices come from** offers a list (for example "The list genres"), **Choices typed here**, or **Documents of a type** (E2E). Hint: "Lists are shared between fields and edited under Lists".
- Choosing a list stores a link to the list, so new entries appear in the field at once (Integration).
- **Allow several choices** turns the field into a multi-select; the delivered value is then a list (E2E, API).
- **Show as**: Dropdown, Radio buttons, Checkboxes (E2E). `[CLARIFY: which are valid together; Radio buttons with several choices makes no sense. Proposal: several choices offers Dropdown or Checkboxes; one choice offers Dropdown or Radio buttons.]`
- Using a list that is later deleted is prevented (US-R252) (API).
- The editor shows the name in the editor's language and the value is what the API returns (API). See US-R253.

```gherkin
Scenario: Choices come from a list
  Given the list "genres" has the entries "rock" and "jazz"
  And "release.genre" takes its choices from "genres"
  When an editor opens a release
  Then the field offers "Rock" and "Jazz"
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; 422 if the chosen list does not exist.
- User feedback: list name links to Lists.
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 4, resotone 8.

### US-R231 - Option with typed choices
As a developer, I want to type a short fixed set of choices, so that I do not need a list for everything.
- **Choices typed here** is a row per choice with its value and its name in each of the project's languages. Rows can be added, removed and put in order (Unit, E2E). Decided.
- Documents of a type are no source of choices: that is Reference to a document (US-R236). Decided.
- Names are optional. Editors see the name in the language of Studio, else in the project's main language, else the value, in the field, in Changes and in the generic preview (Unit). Decided.
- Documents store the value and the site gets the value; the names are not in the delivery API (API). Decided.
- Typed choices are unique in value; a duplicate is refused (Unit).
- The value of a choice that documents use cannot be changed in Studio, only removed (Unit). Decided.
- Removing a typed choice that documents use asks first, with the number of documents and how many are live; then it can be done. The server refuses a save that is not confirmed, and what is confirmed is what is removed: other documents by then are asked about again (Unit, API, Integration, E2E). Decided.
- The value stays in those documents. The editor shows it as no longer a choice, and it stops their next publish (Unit, E2E). Decided.

```gherkin
Scenario: Typed choices
  Given "teaser.layout" takes "Choices typed here" with "big" and "small"
  When an editor opens the field
  Then the field offers "big" and "small"
```

**Operations**
- Role: Admin.
- API: rules in `PUT` (422 duplicate value, or a name for no choice); 409 for a removed choice that documents use.
- User feedback: inline.
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R232 - Rules for Components
As a developer, I want to choose which components a Components field accepts and how many, so that editors build only valid layouts.
- **Allowed components** is a check box per Nestable and Universal component; Content types and Global components are not offered (E2E, Unit). Hint: "Editors only see these under Add component".
- **Fewest** and **Most** limit how many are in the field (E2E). Fewest greater than Most, or a negative number, is refused (Unit, API 422).
- No component ticked: Studio says at least one is needed (E2E). Assumed.
- "Add component" in the editor offers only the ticked components (E2E); a document holding a component that is not allowed is flagged (Integration).
- A component may allow itself (`navItem.children`), as in the sample data (Integration).
- Deleting an allowed component is handled by US-R204 (409 while used).

```gherkin
Scenario: Only ticked components are offered
  Given "page.sections" allows "hero" and "card"
  When an editor presses "Add component" in "sections"
  Then the list offers "hero" and "card" only

Scenario: At least one component
  Given I am setting the rules of a Components field
  When I untick every component and press "Save"
  Then I see that at least one component must be allowed
```

**Operations**
- Role: Admin.
- API: rules in `PUT` (422 none allowed, bad range).
- User feedback: inline.
- Activity: `component.updated`.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R233 - Rules for a single component
As a developer, I want a field that always holds exactly one component, so that something like SEO data is always there.
- Field type **Component: <name>** (for example `page.seo`); the Rules tab has **Component** to choose which, with the hint "Always exactly one, filled in on every document" (E2E).
- Every document has exactly one, created with its defaults when the document or parent is created (Unit, Integration). A component that would hold itself, directly or through others, is left out (Unit).
- The choice is limited to Nestable and Universal components (Unit). Decided.
- Adding this field to a component with existing documents gives each document one with its defaults, in the same save (Integration, API). Studio says first how many get it, how many are live, and which required fields in it have no default (Unit).
- The type exists in Add field (US-R213).

```gherkin
Scenario: One seo component in every page
  Given "page" has the field "seo" of type Component "seo"
  When an editor creates a new page
  Then the page already has a "seo" component to fill in
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; 409 `confirm_filled` when documents get a component; 422 for an unknown component.
- User feedback: none.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: none. Decided: existing documents are filled in by the save.
- PR: resotone 3, resotone 8.

### US-R234 - Rules for Link
As a developer, I want to say which kinds of link a field accepts, so that editors link only to what makes sense.
- **Can link to**: Pages in this project, Web addresses (both on by default), Email, Files from Media (E2E). At least one must be on (Unit).
- **Allow opening in a new tab** is on in a new field; a field that exists keeps what it has (Unit). Decided.
- A link to a page is stored by the document's id and follows renames and moves of that page (Integration, API).
- A link to a page that is later deleted is flagged in the editor when the page with the link is opened (US-R235), and stops that page from being published (Unit). Decided. A site does not get it: a link to a page that is not published, is in the bin or is gone, or to a file that is gone, is left out, as in a rich text and a menu (Integration, API). Decided.
- A web address must be a valid URL, an email a valid address (Unit).
- A link to a file from Media follows the file if it is replaced (US-R288) (Integration).
- The delivery API returns the link with its kind, target and the new-tab flag, and where it leads: `href` for a web address, an email and a file, `page` with id, type and current slug for a page; the same as a link in a rich text, at every depth (Unit, API). Decided.

```gherkin
Scenario: Link to a page follows a rename
  Given "hero.link" points to the page "Midnat Havn"
  When an editor renames the page's slug
  And publishes the page
  Then the link still opens "Midnat Havn" and is delivered with the new slug
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; document validation 422 for a wrong kind.
- User feedback: editor shows the allowed kinds as tabs in the link picker (US-R235).
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R235 - A link picker in the editor
As an editor, I want to pick a link target rather than type an address, so that links stay valid.
- A link that is chosen is a row with the page's lamp, title, address and type, a **Change** button and a cross that clears it. **Open in a new tab** is under it when the field allows it (Unit, E2E). Decided.
- **Change**, or **Choose a link** when there is none, opens the picker in the row's place, with a tab for each kind the field allows: Page, Web address, Email, File. With one kind there are no tabs (Unit). Decided.
- A page is found by its title or address, on the server. Pages are shown before anything is typed. That it looks, found nothing or failed is said in words, and a late answer never replaces a newer one (Unit). Decided.
- A web address or an email is part of the page while it is written, so **Save** takes it along. **Use address** and Enter close the picker. **Cancel**, Escape, an emptied box and another tab put back what was there when the picker opened; Undo takes back the typing. A file is taken from Media (Unit). Decided.
- It is worked with the keys: arrows, Home and End move in the results, Enter chooses, Escape leaves. The cursor goes back to the button it was opened from, or the one in its place (Unit, E2E). Decided.
- When a document is opened, a link to a page or a file that is in the bin or gone is said to be deleted, and one to a page that is not published says that the site leaves it out until it is. Nothing is claimed while that is read, or when it could not be (Unit, E2E). Decided.
- A Viewer sees the row and cannot change it (Unit). Decided.
- A link in a rich text (US-R118) is chosen with the same picker (Unit). Decided.

```gherkin
Scenario: Only allowed kinds are offered
  Given "hero.link" can link to "Pages in this project" only
  When an editor opens the link picker
  Then only a page search is offered
```

**Operations**
- Role: Editor.
- API: `GET /api/v1/documents/tree` with `q`, `type` and `limit` for the search and `id` for what a document points to (200); a bad `limit` or `id` is a 400.
- User feedback: search results with lamp; empty result line; the count is read out.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 6.

### US-R236 - Reference to a document
As a developer, I want a field that points to another document, so that content such as an author or a release is reused rather than copied.
- The type **Reference to a document** is in Add field and exists in Resotone (`reference`); the prototype's field settings has no case for it (gap).
- Assumed: the Rules tab says which content types may be referenced (one or several) (E2E). `[CLARIFY: the use case is "not designed". Confirm rules: allowed content types; allow several; show as.]`
- The stored value is the document's id, or a list of ids in the editor's order; the editor shows each by title and lamp, chosen with the picker of a link (US-R235) among the allowed types only. In a field that takes several a document is not added twice, and each can be moved, changed and removed (Unit). Decided.
- A reference to a deleted document is flagged in the editor when the document with the reference is opened (Unit). Decided. The delivery API leaves it out (Integration, API). Decided.
- A reference to an unpublished document is not delivered: the field is left out, and in a field that takes several only that entry (Integration, API). A preview leaves it out too. Decided.
- A delivered reference has the document's id, its real type and its current slug, also when the field takes several types; `expand` adds the document (API). Decided.
- An Option field does not take its choices from documents; this type does that (US-R231). Decided.

```gherkin
Scenario: Reference limited to one type
  Given "release.artist" is a reference that allows only the type "artist"
  When an editor opens the field
  Then only "artist" documents are offered
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; 422 for a document of a wrong type.
- User feedback: search with lamp.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R237 - Rules for Media embed
As a developer, I want to limit a media embed to certain sites, so that editors embed only trusted video and audio.
- **Allowed sites** is a comma-separated list of hosts, for example `youtube.com, vimeo.com, soundcloud.com, bandcamp.com` (E2E).
- A URL from another site is refused in the editor with a message (E2E, API 422). Assumed.
- Matching is by host; subdomains of an allowed site match (`www.youtube.com`), and an empty list allows every site Resotone can embed (Unit). Decided.
- Spaces around entries are ignored; an entry that is not a host, or that Resotone cannot embed from, is refused when saving the component, with the sites that can be used (Unit). A stored list with such an entry is refused only when the list is changed (Unit, API).
- The delivery API returns the URL and the site (API). Embedding is the site's job.

```gherkin
Scenario: Other site is refused
  Given "release.video" allows "youtube.com, vimeo.com"
  When an editor pastes "https://example.org/clip"
  Then the field says that site is not allowed
```

**Operations**
- Role: Admin.
- API: rules in `PUT`; 422 on a disallowed URL in a document.
- User feedback: inline.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 3, resotone 8.

### US-R238 - Group a field in the editor
As a developer, I want to put fields into groups, so that editors find them in tabs.
- **Group in the editor** offers Content, SEO, Settings or **New group…** (E2E). "Groups become tabs in the editor's right sidebar".
- **New group…** asks for a name; the group exists as long as a field uses it (E2E). Decided: groups belong to the component and are not translated.
- A group with no fields shows no tab (E2E).
- The order of tabs follows the first field that uses each group (Unit). Assumed.

```gherkin
Scenario: Group becomes a tab
  Given the field "metaTitle" is in the group "SEO"
  When an editor opens the right panel
  Then there is a tab "SEO" holding "metaTitle"
```

**Operations**
- Role: Admin.
- API: part of `PUT`.
- User feedback: none.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8, resotone 6.

### US-R239 - Width of a field
As a developer, I want fields to be full or half width, so that short fields sit side by side.
- **Width**: Full or Half (E2E). Default Full. Decided.
- Two half fields in a row sit side by side in the right panel; a lone half field takes half the width (E2E).
- In a narrow panel half fields stack (E2E). Assumed.

```gherkin
Scenario: Two half-width fields
  Given "firstName" and "lastName" are both Half width
  When an editor opens the right panel
  Then they sit on one row
```

**Operations**
- Role: Admin.
- API: part of `PUT`.
- User feedback: none.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8.

### US-R240 - Use a field as the title
As a developer, I want to say which field names a component in lists and layers, so that editors can tell items apart.
- **Use as the title in lists and layers** is on for the first field by default (E2E).
- Only one field per component is the title: turning it on for a field turns it off for the previous one, with a note (E2E, Unit). Assumed.
- Layers, the page tree and Activity use the title field's value as the label; an empty title shows the component name (E2E).
- Only text-like types can be the title: Text, Textarea, Number, Date and Option. Decided.
- This is Storyblok's `preview_field`.

```gherkin
Scenario: Title field names the item
  Given "card.heading" is the title field
  When an editor opens Layers with a card whose heading is "Midnat Havn"
  Then the layer is named "Midnat Havn"
```

**Operations**
- Role: Admin.
- API: part of `PUT` (422 two title fields).
- User feedback: note "Replaces heading as the title".
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8, resotone 6.

### US-R241 - Show a field only when another is filled in
As a developer, I want a field to appear only when another field has a value, so that forms stay short.
- **Show only when**: Always, or "<other field> is filled in" (E2E). The other field is one of the same component (Unit). Decided: only fields of the same component. Conditions on values are not designed.
- Hidden fields keep their stored values, and a hidden required field does not block publishing (Integration). Decided.
- A condition that points at a field later deleted or itself is refused (Unit, API 422). A cycle (a depends on b, b on a) is refused.
- The editor shows the field as soon as the other is filled in, without saving (E2E).

```gherkin
Scenario: Conditional field
  Given "release.videoUrl" is shown only when "release.hasVideo" is filled in
  When an editor fills in "hasVideo"
  Then "videoUrl" appears in the right panel
```

**Operations**
- Role: Admin.
- API: part of `PUT`.
- User feedback: none.
- Activity: `component.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8, resotone 6.

### US-R242 - Duplicate a field
As a developer, I want to duplicate a field, so that I can make a similar one quickly.
- **Duplicate** adds a copy right after the original and asks for a new name (E2E). Assumed.
- The copy has the same type, rules and display settings; "use as title" is off on the copy (Unit).
- A name already used is refused (API 409).
- No values are copied; the copy is empty in existing documents (Integration).

```gherkin
Scenario: Duplicate a field
  Given "release" has the field "coverFront"
  When I press "Duplicate" and name the copy "coverBack"
  Then "coverBack" is listed after "coverFront" with the same rules
```

**Operations**
- Role: Admin.
- API: client-side copy followed by save (see US-R208) or `POST .../fields` with a source.
- User feedback: copy selected.
- Activity: `field.added`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 8.

### US-R243 - Delete a field
As a developer, I want to delete a field and see what it costs, so that I never delete content by accident.
- **Delete field** asks for confirmation (E2E). Assumed.
- If documents hold values for the field, the dialog says how many documents lose data (E2E, API). Assumed.
- **Cancel** keeps the field (E2E).
- After a delete, the field is gone from editors and from the delivery schema (API).
- `[CLARIFY: are stored values removed at once, kept hidden for a while so the delete can be undone, or kept in history only? The use case: "Result: not designed."]`
- The field used as another field's "Show only when" condition cannot be deleted before that is changed (409) (Unit).

```gherkin
Scenario: Delete shows the cost
  Given "release.oldCover" holds values in 7 documents
  When I press "Delete field"
  Then I am told 7 documents will lose data
  And the field stays until I confirm
```

**Operations**
- Role: Admin.
- API: `DELETE .../components/{name}/fields/{field}` (204; 409 in use as a condition; 404).
- User feedback: confirm dialog with the count.
- Activity: `field.deleted`.
- Telemetry and errors: `field.deleted`.
- Background work: `[CLARIFY: large clean-up of values as a job?]`
- PR: resotone 3, resotone 8.

### US-R244 - When rules apply: save, publish, or both
As a developer, I want one clear moment when a field rule is enforced, so that editors are not surprised.
- The use case leaves open whether values outside a rule block save or publish; it does say that required blocks publish.
- All rules block **publish** only; drafts can always be saved, and the editor shows the problem as it is typed (E2E, API). Decided.
- Two things that are not field rules do stop a draft: a newly placed image without alt text (US-R229), and a value that cannot be read as its type (API). Decided.
- The same rule check runs on the server for every write; the browser check is for comfort only (API).
- The error response lists every broken field and rule at once, not one at a time (API).
- A Publisher's direct edit of a published document passes the same check as publish, with the same error, and is recorded in History as a publication (API).

```gherkin
Scenario: Draft is saved, publish is blocked
  Given "release.title" has Longest 10
  When an editor saves a draft with a title of 20 characters
  Then the draft is saved
  And publishing is blocked and the message names "title"
```

**Operations**
- Role: Editor saves; Publisher publishes.
- API: publish returns 422 `{ field, rule }[]`.
- User feedback: list of problems on the publish attempt.
- Activity: none.
- Telemetry and errors: `publish.blocked_rules`.
- Background work: no.
- PR: resotone 3, resotone 6.

---

## Epic 12: Lists and tags

### US-R250 - Browse the project's lists
As a developer, I want to see all the project's lists and their entries, so that I know what editors can pick.
- Menu bar › **Lists** opens an overlay; it is also reachable from ⌘K (Unit). From Activity it comes with Activity (M11).
- The left side shows each list's label with its number of values (Unit).
- Selecting one shows its label and technical name, **Import CSV** and **Export CSV**, and a table with **Value** and **Name (<language>)** for each language of the project (Unit). A missing name says "No name". Names in a language the project no longer has are kept and not shown. Decided.
- Under the table: **Add value** and "Used by" with a line for each field (US-R258) (Unit).
- A project with no lists shows "No lists yet" with **New list** in the middle, and only there (Unit). Decided.
- A list holds at most 5,000 values. They are read 100 at a time, and a search looks in values and names (Unit, API). Decided.

```gherkin
Scenario: Browse a list
  Given the list "genres" has 2 entries and the project has the languages "da" and "en"
  When I open Lists and select "genres"
  Then I see the columns "Value", "Name, da" and "Name, en"
  And I see 2 rows

Scenario: No lists yet
  Given a project without lists
  When I open Lists
  Then I see an empty state with "New list"
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin changes; every member reads (US-R264).
- API: `GET /api/v1/lists`, `GET /api/v1/lists/{list}/entries?search=&limit=&offset=` (200; 404).
- User feedback: skeleton; error with **Try again**; empty state text.
- Activity: none.
- Telemetry and errors: `lists.viewed`.
- Background work: no.
- PR: resotone 4 (data and API), resotone 8 (screen).

### US-R251 - Create a list
As a developer, I want to create a list with a label and a technical name, so that option fields can share its choices.
- **New list** opens a dialog for label and technical name (Unit).
- **Save** opens the new list, empty (Unit); **Cancel** creates nothing (Unit).
- A name already used or not valid is refused with a message on the field (API 409/422, Unit). Rules in US-R210.
- The label may be empty; the list is then called by its technical name (Unit). Decided.

```gherkin
Scenario: Create a list
  Given I am an Admin and Lists is open
  When I press "New list", enter label "Venues" and name "venues" and press "Save"
  Then "Venues" is listed with 0 entries
```

**Operations**
- Role: Admin.
- API: `POST /api/v1/lists` (201; 409; 422; 403).
- User feedback: spinner; the new list is selected.
- Activity: `list.created`.
- Telemetry and errors: `list.created`.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R252 - Rename or delete a list
As a developer, I want to rename or delete a list, so that lists can be kept tidy.
- The label can always be changed. A list that gets another technical name is followed by every field that uses it, also fields inside other components, in a "List of objects" and deleted fields that can be restored; no page changes (Integration, Unit). The dialog names the fields, and says that a site that reads the name in the schema has to know the new one (Unit). Decided.
- A list used by no field can be deleted after confirmation; its values go with it. A list that a field uses cannot (409); a deleted field does not count, and Studio names the fields (Integration, Unit). Decided.
- Deleting a list never changes stored values in documents (Integration). A deleted field whose list is gone cannot be restored; the message names the list (Unit, API). Decided.

```gherkin
Scenario: A list in use cannot be deleted
  Given the list "genres" is used by "release.genre"
  When I try to delete "genres"
  Then I am told it is used by "release.genre" and nothing is deleted
```

**Operations**
- Role: Admin.
- API: `PATCH`/`DELETE /api/v1/lists/{list}` (200/204; 409 `list_in_use` with the fields).
- User feedback: confirm dialog.
- Activity: `list.renamed`, `list.deleted`. A save that changes nothing writes none.
- Telemetry and errors: same names.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R253 - Add and edit list entries
As a developer, I want to add entries with a value and a name per language, so that editors see names in their language.
- **Add value** opens a dialog for the **Value** and a name per language of the project; editors choose the new value by its name (E2E).
- A value already in the list is refused (API 409, Unit).
- A missing name in a language falls back to the main language's name, else the value (Unit). No name is required. Decided.
- Values are in the order the person gives them, and can be moved (Unit). Decided.
- Changed values are available to option fields at once (Integration).
- Adding several values in one go logs one entry in Activity ("added 2 entries to the list venues") (Integration).
- A value that documents use, or that is a field's default, cannot be changed, only its names; one that nothing uses can. The dialog says why, and what to do instead: add the right one, choose it in the documents, delete the old one (API 409, Unit). Decided.
- In a field whose list has more than 500 values, the editor searches for the value by its name (Unit). Decided.

```gherkin
Scenario: Add an entry
  Given the list "venues" is open and the project has "da" and "en"
  When I press "Add value" and enter value "rav-klub", name da "Rav Klub", name en "Rav Klub"
  Then a row "rav-klub" appears
  And the field "concert.venue" offers "Rav Klub"
```

**Operations**
- Role: Admin.
- API: `POST /api/v1/lists/{list}/entries` (201; 409; 422), `PATCH /api/v1/lists/{list}/entries/{value}` (409 `value_in_use`).
- User feedback: the dialog closes and the row is there; errors in the dialog.
- Activity: `list.entries_added` with the number, `list.entry_updated`.
- Telemetry and errors: `list.entries_added` (count only).
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R254 - Row actions: move and delete entries
As a developer, I want a menu on each row, so that I can edit, move and delete entries.
- **More** (…) on a row offers edit, move and delete (Unit).
- **Move up**, **Move down**, **Move to top** and **Move to end** change the order; a move that is not possible is greyed out and says why (Unit). Decided.
- Delete asks for confirmation; deleting a value that documents use is US-R255 (Unit).
- The row menu is reachable with the keyboard (Unit). Accessibility.

```gherkin
Scenario: Delete an unused entry
  Given the entry "rav-klub" in "venues" is used by no document
  When I choose "Delete" from its More menu and confirm
  Then the row is gone
```

**Operations**
- Role: Admin.
- API: `POST /api/v1/lists/{list}/entries/{value}/move` {position} (200), `DELETE /api/v1/lists/{list}/entries/{value}` (204; 409 `value_in_use`).
- User feedback: confirm dialog; row removed.
- Activity: `list.entry_moved`, `list.entry_deleted`. A move to the same place writes none.
- Telemetry and errors: `list.entry_deleted`.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R255 - Delete a value that documents use
As a developer, I want a warning with the count before I delete a value in use, so that I do not silently break content.
- Studio asks first, with the number of documents that hold the value, how many of them are live, and the fields (E2E, API). Drafts, published content and the Bin are counted. Decided.
- After a yes the value is deleted. The documents keep it and stay up; their field says "no longer a choice", and they cannot be published again until another value is chosen (E2E, Integration). Decided.
- The fields are named, and the one that has the value as its default has a link. A default that is gone gives new documents no value, and the field's settings say so (Unit). Decided.
- The answer is held against what was asked: when more or other documents use the value by then, nothing is deleted and Studio asks again. A document that is saved meanwhile waits (API, Integration). Decided.

```gherkin
Scenario: Value in use
  Given the entry "rock" in "genres" is held by 12 documents
  When I try to delete "rock"
  Then I am asked first, and told that 12 documents use it
  When I confirm
  Then "rock" is gone from "genres", and the 12 documents still have it
```

**Operations**
- Role: Admin.
- API: `GET /api/v1/lists/{list}/entries/{value}/usage` (200 with `documents`, `live`, `fields`, `defaults` and `confirm`); `DELETE /api/v1/lists/{list}/entries/{value}?confirm=` (204; 409 `value_in_use` with the same report).
- User feedback: dialog with the counts and what happens; "Delete the value".
- Activity: `list.entry_deleted`.
- Telemetry and errors: `list.entry_deleted`, `list.entry_delete_refused` (counts only).
- Background work: no.
- PR: resotone 4.

### US-R256 - Import a list from CSV
As a developer, I want to import a list from a CSV file, so that I do not type hundreds of entries.
- **Import CSV** reads a file with a `value` column and a column per language (E2E). A name in a language the project does not have is refused.
- Choosing the file shows what it does, before anything is stored: the rows that change a name first, then the new ones, and how many are the same (E2E, API). Decided.
- One row that is refused stops the whole file. Every refused row is listed with its line and what is wrong; so is a file with a wrong column, another encoding than UTF-8 or a value twice (API 422, E2E). Decided.
- The import adds new values and updates the names of those that are there; it never deletes one. An empty cell keeps the name the value has, and the preview says so. Names in languages the file has no column for are kept (Unit, Integration). Decided.
- A file has at most 5,000 rows and 1 MB; a larger one is refused with 413 (API). A list takes no more than 5,000 values in all. Decided.
- The file is UTF-8, with or without a byte order mark, separated by commas or semicolons (Unit). A language with a region keeps its case, as `pt-BR` (Unit). Decided.
- The import is all or nothing, and is what the preview showed: when the list changed meanwhile, Studio shows the preview again and asks again (Integration, API). Decided.

```gherkin
Scenario: CSV with wrong columns
  Given the list "venues" is open
  When I import a file whose columns are "id" and "title"
  Then I am told the column "value" is missing
  And the list is unchanged
```

**Operations**
- Role: Admin.
- API: `POST /api/v1/lists/{list}/import?check=1` (200 with the preview; stores nothing), `POST /api/v1/lists/{list}/import?confirm=` (200 with counts; 409 `list_changed`; 413; 415; 422).
- User feedback: the preview, then "12 added, 3 updated"; errors list line numbers.
- Activity: `list.imported` with the number of entries. An import that changes nothing writes none.
- Telemetry and errors: `list.import_checked`, `list.imported` (counts only).
- Background work: no, also for the largest file. Decided.
- PR: resotone 4, resotone 8.

### US-R257 - Export a list as CSV
As a developer, I want to download a list as CSV, so that I can edit it in a spreadsheet or keep a copy.
- **Export CSV** downloads the list with a value column and a name column per language of the project (Unit, API). Names in other languages are left out. Decided.
- The file name is `<list>.csv` and it is UTF-8 with a byte order mark, so that a spreadsheet reads letters such as those of Danish (API). Decided.
- A cell that starts with `=`, `+`, `-` or `@` is escaped so a spreadsheet does not run it as a formula, and is read back as it was (Unit). Security.
- Export then Import gives the same list back (Unit, Integration).
- An empty list exports only the header row (API).

```gherkin
Scenario: Export
  Given the list "genres" has 2 entries
  When I press "Export CSV"
  Then I get "genres.csv" with a header and 2 rows
```

**Operations**
- Role: every member of the project, as they can read the list.
- API: `GET /api/v1/lists/{list}/export` (200 `text/csv`; 404).
- User feedback: the browser's download; failure toast.
- Activity: none.
- Telemetry and errors: `list.exported`.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R258 - See where a list is used
As a developer, I want to see which fields use a list, so that I know what a change affects.
- Under the table: "Used by", with one line per field: its component and its name (Unit, API).
- A line links to the field in Components (Unit). A field inside a "List of objects" opens the field it is in. Decided.
- A list used by no field says "No field uses this list yet." (Unit). Decided.
- The list updates when a field starts or stops using the list (Integration). A deleted field does not count. Decided.

```gherkin
Scenario: Used by a field
  Given "release.genre" takes its choices from "genres"
  When I select "genres" in Lists
  Then I see "Used by release.genre"

Scenario: No field uses the list
  Given no field uses "venues"
  When I select "venues"
  Then I see "No field uses this list yet."
```

**Operations**
- Role: every member of the project reads.
- API: `GET /api/v1/lists/{list}/usage` (200).
- User feedback: none.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R259 - Browse and create tags
As a developer, I want to see the project's tags and create new ones, so that documents can be labelled.
- Menu bar › **Tags** opens an overlay; also reachable from ⌘K (Unit).
- The table shows each **Tag** (technical), **Name** and the number of **Documents** and files with it (Unit, Integration). The Bin is not in the number. Decided.
- **New tag** opens a dialog asking for the tag and its name (Unit).
- A tag already used or not valid is refused (409/422, Unit). Rules in US-R210.
- A tag has one name, not one per language: only people in Studio see it (Unit). Decided.
- A project with no tags shows an empty state with **New tag**, and only there (Unit). Decided.

```gherkin
Scenario: Create a tag
  Given the Tags overlay is open
  When I press "New tag", enter tag "press" and name "Press" and press "Save"
  Then "press" is listed with 0 documents
```

**Operations**
- Role: Admin (US-R264); every member reads.
- API: `GET`/`POST /api/v1/tags` (200/201; 409; 422).
- User feedback: spinner; empty state text; errors inline.
- Activity: `tag.created`.
- Telemetry and errors: `tag.created`.
- Background work: no.
- PR: resotone 4, resotone 8.

### US-R260 - Rename or delete a tag
As a developer, I want to rename or delete a tag, so that the tag set stays tidy.
- The name can always be changed. A new technical tag renames it on every document and file at once, and a deleted tag is taken off them; Studio asks first, with the numbers (Unit, Integration). Decided.
- The dialog says that a site that asks for the old tag finds nothing from then on, that Resotone does not tell the site, and that it has to be rebuilt (Unit). No webhook is sent. Decided.
- Deleting a tag removes it from documents; it does not delete documents (Integration).

```gherkin
Scenario: Delete a tag with a count
  Given the tag "press" is on 3 documents
  When I delete "press" and confirm
  Then the 3 documents no longer have the tag
```

**Operations**
- Role: Admin.
- API: `PATCH`/`DELETE /api/v1/tags/{tag}` (200; 404).
- User feedback: confirm dialog with count.
- Activity: `tag.renamed`, `tag.deleted` with the number of pages and files that had it. A save that changes nothing writes none.
- Telemetry and errors: same.
- Background work: no (one transaction).
- PR: resotone 4, resotone 8.

### US-R261 - Tag a document
As an editor, I want to add tags to a document, so that I can group documents.
- In the editor's right panel, under Info, the editor adds and removes tags (E2E).
- Tags come from the project's tags; the editor cannot invent a new one (Unit). Decided.
- Tags count at once, also on a published page, where a Publisher sets them; Info says so (Unit, API). They do not wait for a publish. Decided.
- Tags appear on the document in the JSON view, draft and published (Unit).
- A tag is not part of Undo and Redo, because it is stored at once; it is taken off where it was put on (Unit). Decided.

```gherkin
Scenario: Tag a page
  Given the tag "press" exists
  When an editor opens a page, goes to Info and adds the tag "press"
  Then the page shows the tag "press"
```

**Operations**
- Role: Editor for drafts; Publisher for a published document.
- API: `PATCH /api/v1/documents/{id}` {tags} (200; 422 unknown tag).
- User feedback: tag chips; error if the tag was deleted meanwhile.
- Activity: `document.tags_changed`.
- Telemetry and errors: `document.tagged`.
- Background work: no.
- PR: resotone 6 (editor), resotone 4 (data).

### US-R262 - Filter the page tree by tag
As an editor, I want to filter the page tree by tag, so that I find a group of documents.
- The page tree can filter by tag besides type (E2E).
- Several tags can be chosen; a page must have all of them (E2E). Decided.
- The filter shows the number of pages; no match shows an empty-state line (E2E).
- **Clear the filters** is beside the number while a filter is on. Type, tags and review are remembered for the project in that browser; what was searched for is not (E2E, Unit). Decided.

```gherkin
Scenario: Filter by tag
  Given 3 pages have the tag "press" and 5 do not
  When I choose the tag "press" in the page tree filter
  Then I see the 3 pages
```

**Operations**
- Role: every member of the project.
- API: `GET /api/v1/documents/tree?tag=press&tag=tour` (200).
- User feedback: result count; empty line.
- Activity: none.
- Telemetry and errors: `editor.tree_filtered` (which filters, never what was chosen).
- Background work: no.
- PR: resotone 6.

### US-R263 - Tags in the delivery API
As a developer of a site, I want tags in the delivered documents and a filter by tag, so that the site can show "all press pages".
- The delivery API returns a document's tags (API). Storyblok's `tag_list` is the model.
- The list of a type can be filtered by tag: `GET /delivery/v1/{type}?tag=press`. More tags, `tag=press&tag=tour` or `tag=press,tour`, find the documents that have all of them (API). Decided.
- Tags count at once: published and preview answers have the same tags, those the document has now (API). Decided.
- An unknown tag returns an empty list, not an error; one that cannot be a tag name is a 400 (API). Decided.

```gherkin
Scenario: Filter published documents by tag
  Given 2 published pages have the tag "press"
  When a site requests published documents with the tag "press"
  Then it receives those 2 pages
```

**Operations**
- Role: API key (published or preview).
- API: `GET /delivery/v1/{type}?tag=press` (200; 400 not a tag name; 401 bad key).
- User feedback: none (machine call).
- Activity: none.
- Telemetry and errors: `delivery.request` with `tag_filter=true`.
- Background work: no.
- PR: resotone 4 (data), resotone 6.

### US-R264 - Who may change lists and tags
As an organisation, I want to know which roles may change lists and tags, so that choices are not edited by accident.
- Admin creates, changes and deletes lists, their values and tags; nobody else does (API 403, Unit). Decided.
- Editors and Publishers cannot add values or tags either (API). Decided.
- The controls are hidden, not disabled, for who may not use them (Unit). Decided.
- Viewers and Editors can always read lists and tags in the editor's option fields (API).

```gherkin
Scenario: Editor cannot rename a list
  Given I am an Editor
  When I open Lists
  Then I can read the lists
  And I cannot rename or delete one
```

**Operations**
- Role: Admin.
- API: writes return 403 for other roles.
- User feedback: controls hidden, not disabled.
- Activity: none.
- Telemetry and errors: `lists.write_denied`.
- Background work: no.
- PR: resotone 4, resotone 8.

---

## Epic 13: Media

### US-R270 - Browse the media library
As an editor, I want to see the project's files in one library, so that I can find and reuse them.
- Menu bar › **Media** opens an overlay; also ⌘K, **Change** on an asset field and Activity › This project (E2E).
- The header shows "Media" and the number of files (E2E).
- Left: folders, starting with **All media**. Middle: a grid of files with a preview, name and size (pixels, "vector", or pages) (E2E).
- Clicking a file marks it and shows its details on the right (US-R281) (E2E).
- A project with no files shows only the drop zone "Drop files to upload" (E2E). Assumed.
- Large libraries load in pages while scrolling `[CLARIFY: not stated]` (E2E).
- Files of another project are never listed (API).

```gherkin
Scenario: Browse
  Given the project has 12 files
  When I open Media from the menu bar
  Then the header shows "Media" and 12 files
  And I see a grid with previews, names and sizes

Scenario: No files yet
  Given a project without files
  When I open Media
  Then I see "Drop files to upload"
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor (Viewer reads, see US-R292).
- API: `GET /api/v1/projects/{project}/media?folder=&q=&kind=` (200; 403; 404).
- User feedback: skeleton tiles; error line with **Try again**.
- Activity: none.
- Telemetry and errors: `media.viewed`.
- Background work: no.
- PR: resotone 9.

### US-R271 - Search media
As an editor, I want to search by name, alt text or tag, so that I find a file quickly.
- **Search name, alt text or tag** filters the grid as the person types, after a short pause (E2E).
- Matching ignores case and accents (Unit). `[CLARIFY: exact matching rules]`
- No match shows an empty-state line "No files match" (E2E). Assumed.
- Search covers the open folder or all media `[CLARIFY: which?]`.
- Tag search works only if files can have tags (US-R285).

```gherkin
Scenario: Search by alt text
  Given a file has the alt text "Kobber Natbus on stage"
  When I type "stage" in "Search name, alt text or tag"
  Then the grid shows that file

Scenario: No match
  When I search for "zzzz"
  Then I see "No files match"
```

**Operations**
- Role: Editor.
- API: `GET .../media?q=` (200).
- User feedback: result count; empty line.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9.

### US-R272 - Filter media by kind and unused
As an editor, I want to filter files by kind, so that I only see what I need.
- Filters **All files**, **Images**, **Documents** and **Unused** (E2E).
- The filter has no Videos or Audio although asset fields allow them (gap). `[CLARIFY: add Videos and Audio filters? Proposal: yes, same kinds as the asset field rule.]`
- Filters combine with search and folder (E2E).
- **Unused** shows files used nowhere (US-R287).
- When opened from an asset field, the filter is set from the field's allowed kinds and cannot be widened (US-R290) (E2E).

```gherkin
Scenario: Filter images
  Given Media has 3 images and 2 documents
  When I choose "Images"
  Then I see 3 files
```

**Operations**
- Role: Editor.
- API: `GET .../media?kind=image|document|video|audio&unused=true` (200).
- User feedback: count in the header updates.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9.

### US-R273 - Upload files
As an editor, I want to upload files by dropping them or picking them, so that they are in the library.
- Files can be dropped on "Drop files to upload", or **Upload** opens a file picker (E2E).
- Several files upload at once with progress per file (E2E).
- Files go into the open folder, or the top level in **All media** (E2E).
- The delivery URL and file details exist after upload (API).
- A failed upload of one file does not stop the others and can be retried (E2E).
- An upload that is cancelled or fails leaves no half file (Integration).
- When a file's content is in the project's library already, whatever its name, Studio shows the file that is there and offers **Use the existing file** or **Upload anyway** (E2E, API). A file of another project is never mentioned (Integration).

```gherkin
Scenario: Drop two files
  Given Media is open in the folder "Press"
  When I drop "a.jpg" and "b.jpg" on the drop zone
  Then both files appear in "Press"
```

**Operations**
- Role: Editor.
- API: `POST .../media` multipart or presigned upload (201; 413 too large; 415 type not allowed; 422).
- User feedback: progress bar per file; success tile; error text per file.
- Activity: `media.uploaded` (one entry per file, with its kind and without its name).
- Telemetry and errors: `media.uploaded` (count, bytes, kind; no names). Sentry for unexpected storage failures.
- Background work: yes, image processing (US-R277).
- PR: resotone 9.

### US-R274 - Upload refused by the project's rules
As an editor, I want to be told why a file is refused, so that I can fix it.
- A file larger than the project's **Largest file**, or a type not in **Allowed file types**, is refused for that file only, with the reason (E2E, API 413/415). Assumed.
- The check runs in the browser first and again on the server (API).
- The type is decided from the file's content, not only its name `[CLARIFY: type sniffing]` (Unit). Security.
- A file with an allowed name but a different content type is refused (API).
- Other files in the same drop still upload (E2E).

```gherkin
Scenario: File too large
  Given the project's largest file is 10 MB
  When I drop a 25 MB file and a small image
  Then I see "photo.jpg is larger than 10 MB" for the large file
  And the small image is uploaded
```

**Operations**
- Role: Editor.
- API: 413 too large; 415 type not allowed.
- User feedback: per-file reason; no Sentry.
- Activity: none.
- Telemetry and errors: `media.upload_refused` with reason.
- Background work: no.
- PR: resotone 9.

### US-R275 - Alt text asked for after upload
As an editor, I want to be asked for alt text right after I upload an image, so that the rule is easy to follow.
- When alt text is required for images (project rule), Studio asks for it after the upload for each image without it (E2E). Assumed.
- Skipping leaves the image in the library with no alt text, flagged; it cannot be chosen in a field that requires it (US-R229) (E2E, API). `[CLARIFY: or must the alt text be given before the upload completes?]`
- An image can be marked **No alt text needed**. It then meets the alt text rule in the library and in fields, and is delivered with an empty `alt` and `decorative: true` (Unit, API).
- Alt text is saved on the file (US-R282).

```gherkin
Scenario: Alt text asked after upload
  Given the project requires alt text on images
  When I upload "stage.jpg"
  Then I am asked "Describe the image"
  And after I answer, the file shows my text as its alt text
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` with alt (200).
- User feedback: prompt with the image preview.
- Activity: none extra.
- Telemetry and errors: `media.alt_prompted`.
- Background work: no.
- PR: resotone 9.

### US-R276 - All upload entry points open the same upload
As an editor, I want **New** › **Upload media** and ⌘K › **Upload media** to start an upload, so that the shortcuts do what they say.
- In the prototype both only open the Media overlay and show a toast; they do not open a file picker (gap).
- Wanted: both open Media and then the file picker (E2E). `[CLARIFY: confirm that the picker opens, or that the overlay opens with the drop zone focused.]`
- The upload goes to the folder last open, or the top level (E2E).
- Pasting an image while Media is open uploads it to the open folder, as dropping it does; a paste in a text field stays a paste (Unit).

```gherkin
Scenario: Upload from the command palette
  Given I am in a project
  When I press ⌘K and choose "Upload media"
  Then the Media overlay opens and a file picker is shown
```

**Operations**
- Role: Editor.
- API: as US-R273.
- User feedback: as US-R273.
- Activity: `media.uploaded`.
- Telemetry and errors: `media.upload_started` with entry point.
- Background work: no.
- PR: resotone 5 (shell), resotone 9.

### US-R277 - Image versions are made automatically
As a site, I want WebP and AVIF versions of each uploaded image, so that pages load fast.
- After upload, WebP and AVIF versions are made without any action (Integration).
- The original is kept (API).
- The file shows as usable at once; the versions appear when ready, and a request for a version not yet ready falls back to the original (API). `[CLARIFY: confirm the fallback.]`
- A failed conversion is retried and, if it keeps failing, flagged on the file; the original still works (Integration).
- Vector and non-image files get no versions (Unit).
- Delivered JSON gives the URL of the file and how to ask for sizes `[CLARIFY: sizes and the URL form are not stated]`.

```gherkin
Scenario: Versions are made
  When I upload "stage.jpg"
  Then WebP and AVIF versions of "stage.jpg" exist after a short time
```

**Operations**
- Role: none (automatic).
- API: delivery of files `GET /delivery/v1/media/{id}?format=webp` `[CLARIFY: URL form]`.
- User feedback: a small "Processing" mark on the tile until ready.
- Activity: none.
- Telemetry and errors: `media.variant_made`, `media.variant_failed`; Sentry for repeated unexpected failures.
- Background work: yes, a job per image with retries.
- PR: resotone 9.

### US-R278 - Create a folder
As an editor, I want to create folders, so that I can organise files.
- **New folder** asks for a name (E2E). Assumed; the prototype has no action.
- The new folder appears in the folder list; a name already used in the same place is refused (409) (E2E, API).
- `[CLARIFY: can folders nest, or is there one level? The prototype shows a flat list.]`
- A folder name is plain text, with limits on length and characters `[CLARIFY]`.

```gherkin
Scenario: New folder
  Given Media is open
  When I press "New folder" and enter "Press"
  Then "Press" appears in the folder list
```

**Operations**
- Role: Editor.
- API: `POST .../media/folders` (201; 409; 422).
- User feedback: new folder selected.
- Activity: `media.folder_created`.
- Telemetry and errors: `media.folder_created`.
- Background work: no.
- PR: resotone 9.

### US-R279 - Browse a folder and move files into it
As an editor, I want to open a folder and move files into folders, so that the library stays tidy.
- Clicking a folder shows only its files; **All media** shows every file (E2E).
- A file can be moved to a folder by drag, or from its details (E2E). Assumed. A keyboard way exists (E2E).
- Moving a file changes nothing about where the file is used; links keep working (Integration).
- Several files can be selected, with Shift, Cmd or Ctrl or after **Select several**, and moved together (Unit).

```gherkin
Scenario: Move a file
  Given the file "stage.jpg" is in "All media" only
  When I drag it onto the folder "Press"
  Then "Press" contains "stage.jpg"
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` with `folder` (200; 404).
- User feedback: tile moves; undo toast `[CLARIFY]`.
- Activity: `media.moved`.
- Telemetry and errors: `media.moved`.
- Background work: no.
- PR: resotone 9.

### US-R280 - Rename and delete folders
As an editor, I want to rename and delete folders, so that the structure can change.
- The use case says moving, renaming and deleting folders are not designed (gap). `[CLARIFY: wanted? Proposal: rename always allowed; delete only when empty, otherwise refused with 409 and the file count.]`
- Renaming a folder does not change any file's URL (Integration).
- Deleting a folder never deletes its files `[CLARIFY: or moves them to All media?]`.

```gherkin
Scenario: Delete a non-empty folder
  Given the folder "Press" holds 4 files
  When I try to delete "Press"
  Then I am told it holds 4 files and it is not deleted
```

**Operations**
- Role: Editor `[CLARIFY: or Admin]`.
- API: `PATCH`/`DELETE .../media/folders/{id}` (200/204; 409).
- User feedback: confirm dialog.
- Activity: `media.folder_renamed`, `media.folder_deleted`.
- Telemetry and errors: same.
- Background work: no.
- PR: resotone 9.

### US-R281 - Edit a file's details
As an editor, I want to describe a file once, so that the description follows it everywhere it is used.
- The details panel shows a large preview, **File name**, **Alt text** ("Describe the image"), **Focus point** and **Copyright** ("Photo: name") (E2E).
- There is no Save button; changes save when the person leaves the field, with a small confirmation (E2E). Assumed.
- File name is the display name; changing it does not change the URL (Integration). `[CLARIFY: or does the stored URL change?]`
- Two editors editing one file: the last save wins per field `[CLARIFY: not stated]`.
- A failed save keeps the text on screen and says so (E2E).
- Details apply to the file, so every document that uses it shows the new alt text without being published again `[CLARIFY: or only after the next publish? Affects the delivery API]` (API).

```gherkin
Scenario: Alt text written once
  Given the file "stage.jpg" is used on "Home" and "Midnat Havn"
  When I write the alt text "Kobber Natbus on stage" in the details panel
  Then both pages deliver "Kobber Natbus on stage" as the alt text of that file
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` (200; 404; 422).
- User feedback: "Saved" under the field; error line.
- Activity: `media.updated` (one per save that changes something).
- Telemetry and errors: `media.updated` (property names only).
- Background work: no.
- PR: resotone 9.

### US-R282 - Alt text travels with the file in the delivery API
As a developer of a site, I want alt text in the delivered content without separate fields, so that images are accessible by default.
- Delivered asset values carry the file and its alt text: assumed `{ asset, alt }` as in the JSON view (API). `[CLARIFY: the full delivered shape: url, alt, title, focus point, copyright, width, height, kind.]`
- Alt text is written in one place, on the file: a new project's components have no field for it beside the image, and an asset field shows the file's (Unit). Alt text stored beside an image from before is kept, shown in the field and still delivered, until the person uses the file's instead (Unit, API).
- If alt text is empty, `alt` is an empty string, not missing (API). `[CLARIFY: or null?]`
- A file has one alt text for each content language of the project. A language without one gets the main language's text (Unit, API, Integration).

```gherkin
Scenario: Delivered image carries alt text
  Given "hero.image" holds "stage.jpg" with the alt text "Kobber Natbus on stage"
  When a site fetches the published page
  Then the "image" value contains the file's address and the alt text "Kobber Natbus on stage"
```

**Operations**
- Role: API key.
- API: `GET /delivery/v1/documents/{id}` (200).
- User feedback: none.
- Activity: none.
- Telemetry and errors: none extra.
- Background work: no.
- PR: resotone 9, resotone 3 (delivery shape).

### US-R283 - Set a focus point
As an editor, I want to click where an image's focus is, so that crops keep the important part.
- **Focus point** says "Click the image to set where crops keep focus" (E2E).
- A click places a marker; the point is stored as relative position (0 to 1) (Unit, API).
- The point is delivered with the file so a site or image service can crop around it (API).
- The marker can be moved or removed (E2E). Assumed.
- Only images have a focus point (Unit).
- Keyboard: the marker moves with arrow keys when focused (E2E). Accessibility.

```gherkin
Scenario: Set a focus point
  Given an image is selected in Media
  When I click the face in the preview
  Then a marker is shown at that place
  And the file's focus point is stored
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` with `focus: { x, y }` (200; 422 out of range).
- User feedback: marker and "Saved".
- Activity: none (part of `media.updated`).
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9.

### US-R284 - Copyright of a file
As an editor, I want to record the copyright of a file, so that sites can credit it.
- **Copyright** (placeholder "Photo: name") is free text on the file (E2E).
- It is delivered with the file (API).
- Empty is allowed (E2E). `[CLARIFY: required by a project rule? Not designed.]`

```gherkin
Scenario: Copyright is delivered
  Given the file "stage.jpg" has the copyright "Photo: Agnes Hedegaard"
  When a site fetches a page that uses it
  Then the delivered file includes "Photo: Agnes Hedegaard"
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` (200).
- User feedback: "Saved".
- Activity: part of `media.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9.

### US-R285 - Tag a file
As an editor, I want to tag files, so that "Search name, alt text or tag" finds them.
- The search box mentions tags, so files can have tags; tagging a file is not designed (gap).
- `[CLARIFY: do files share the project's Tags (Epic 12) or have their own? Where in the details panel? Is it wanted in the first version? If not, the search box should say "Search name or alt text".]`
- If shared with Tags: documents and files use the same tag list, and the Tags screen counts documents only `[CLARIFY: or files too?]`.

```gherkin
Scenario: Search finds a tag
  Given the file "stage.jpg" has the tag "press"
  When I search for "press"
  Then the file is in the result
```

**Operations**
- Role: Editor.
- API: `PATCH .../media/{id}` with tags (200).
- User feedback: chips.
- Activity: part of `media.updated`.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9 (if wanted).

### US-R286 - See where a file is used
As an editor, I want to see where a file is used, so that I know what a change or deletion affects.
- The bottom of the details panel says where the file is used, for example "Used on Home (hero) and Midnat Havn (cover)" (E2E).
- Each page name links to the page, opening it in the editor (E2E). Assumed.
- Uses in drafts and in published versions are both shown; a use only in an old history version is not counted `[CLARIFY: confirm]` (Integration).
- A file used nowhere says "Not used" (E2E).
- Uses in Global settings (navigation, SEO defaults) are shown too (Integration).
- Many uses are shortened with "and 12 more" (E2E).

```gherkin
Scenario: Used on two pages
  Given "stage.jpg" is the hero on "Home" and the cover on "Midnat Havn"
  When I select "stage.jpg" in Media
  Then the panel says "Used on Home (hero) and Midnat Havn (cover)"
```

**Operations**
- Role: Editor.
- API: `GET .../media/{id}/usage` (200).
- User feedback: list loads under the details; "Could not load uses" on failure.
- Activity: none.
- Telemetry and errors: none.
- Background work: no. Usage is read from the documents' references; a reference table kept up to date on save is an implementation choice `[CLARIFY]`.
- PR: resotone 9.

### US-R287 - Find unused files
As an editor, I want to list files that are used nowhere, so that I can clean up.
- The filter **Unused** shows files used nowhere (E2E).
- A file used only by a deleted document in the Bin counts as used until the document is emptied from the Bin `[CLARIFY]`.
- Unused is information; nothing is deleted automatically (E2E).

```gherkin
Scenario: Unused filter
  Given 2 of 12 files are used nowhere
  When I choose "Unused"
  Then I see those 2 files
```

**Operations**
- Role: Editor.
- API: `GET .../media?unused=true` (200).
- User feedback: result count.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9.

### US-R288 - Replace a file
As an editor, I want to replace a file with a new version, so that every place that uses it shows the new one.
- A **Replace** action in the details uploads a new version; every place that uses the file shows the new one (E2E, API). Assumed; the prototype has no action (gap).
- The file keeps its id, its alt text, focus point, copyright and folder (Integration). `[CLARIFY: or reset the focus point, since the picture changed?]`
- The new file must be of the same kind (an image replaces an image) and follow the project's rules (415/413) (API).
- Published pages show the new file without being published again `[CLARIFY: or only after the next publish, like text? Cache invalidation for the site]` (API).
- Image versions are made again (US-R277) (Integration).

```gherkin
Scenario: Replace
  Given "stage.jpg" is used on "Home"
  When I press "Replace" and choose "stage-v2.jpg"
  Then "Home" shows the new image
  And the file keeps its alt text
```

**Operations**
- Role: Editor.
- API: `PUT .../media/{id}/content` multipart (200; 413; 415; 404).
- User feedback: progress; the preview refreshes.
- Activity: `media.replaced`.
- Telemetry and errors: `media.replaced`.
- Background work: yes, image versions (US-R277); webhooks for published pages `[CLARIFY: does a replace trigger a build hook?]`.
- PR: resotone 9.

### US-R289 - Delete a file
As an editor, I want to delete a file and be warned if it is used, so that pages do not break by surprise.
- A **Delete** action asks for confirmation; if the file is used, the dialog lists where (E2E). Assumed; the prototype has none (gap).
- `[CLARIFY: delete a used file: refuse, delete and leave broken references flagged, or move to a bin? The use case says "not designed". Per the rule to prefer the least destructive option: until decided, a used file cannot be deleted (409), an unused one can.]`
- A deleted file is gone from the library and its delivery URL returns 404: the original and every image version, also to a revalidation (API). A copy a browser or a CDN already has is asked about again within an hour. With Bunny the CDN serves the bytes itself, until the file is deleted permanently.
- In the bin, **Delete permanently** asks for a confirmation that says it cannot be undone, then removes the file's record, its stored bytes and its image versions; cancelling keeps the file (E2E, API, Integration).
- Only an Admin is offered Delete permanently; other roles see Restore only, and the API refuses them with `403` (E2E, API).
- A file that has stayed in the bin longer than the retention period (`RESONANS_BIN_RETENTION_DAYS`, default 30 days) is removed for good, bytes included (Integration).
- Several files can be deleted together. They go to the bin; a file in use stays, and Studio names it (E2E).
- Restoring the file serves it again at the same address (API).
- The bin still shows the picture of each image, to people with a role in the project (API, unit).

```gherkin
Scenario: Delete an unused file
  Given "old.jpg" is used nowhere
  When I choose "Delete" and confirm
  Then "old.jpg" is not in Media

Scenario: Used file
  Given "stage.jpg" is used on "Home"
  When I choose "Delete"
  Then I am told it is used on "Home" and it is not deleted
```

**Operations**
- Role: Editor `[CLARIFY: or Publisher/Admin for used files]`.
- API: `DELETE .../media/{id}` (204; 409 in use; 404).
- User feedback: confirm dialog naming the file and its uses.
- Activity: `media.deleted`.
- Telemetry and errors: `media.deleted`, `media.delete_refused`.
- Background work: yes, removal from storage after the record is deleted.
- PR: resotone 9.

### US-R290 - Choose a file from Media for a field
As an editor, I want **Change** on an asset field to open the Media library and return the file I pick, so that I never type an id.
- **Change** on an asset field opens the same library in a choose mode with a **Choose** button, and **Cancel** (E2E).
- The library shows only the kinds the field allows (US-R228) and says which they are (E2E).
- Picking returns the file to the field and closes the library; the field shows its preview, name and alt text (E2E).
- A gallery field (Several files) allows picking several in one go and reordering after (E2E).
- If alt text is required and missing, the person is asked before the file is accepted (US-R229) (E2E).
- Upload works in this mode; the new file is picked straight away `[CLARIFY: confirm]`.
- The editor, and the document being edited, are intact after the library closes (E2E). `[CLARIFY: the overlay is on top of the editor, which is itself under overlays; how the person returns to the field. Owned by US-R119.]`
- For a Link field that allows **Files from Media**, the same picker returns a link to the file (E2E).

```gherkin
Scenario: Choose an image for a field
  Given "hero.image" allows Images only and I am editing "Home"
  When I press "Change" on "image", select "stage.jpg" and press "Choose"
  Then the Media library closes
  And "image" shows "stage.jpg"

Scenario: Cancel keeps the old file
  Given "hero.image" holds "old.jpg"
  When I press "Change" and then "Cancel"
  Then "image" still shows "old.jpg"
```

**Operations**
- Role: Editor.
- API: the library calls of US-R270; the field value stores the file id (200; 422 for a wrong kind).
- User feedback: the field updates at once.
- Activity: none (part of the document edit).
- Telemetry and errors: `media.picked`.
- Background work: no.
- PR: resotone 9 (library), resotone 6 (field).

### US-R291 - Download a file
As an editor, I want to download a file from the library, so that I can use it elsewhere.
- The use case notes the prototype has no download action (gap).
- `[CLARIFY: wanted? If yes: a **Download** action in the details panel gives the original file under its file name.]`
- **Copy address** in the details panel copies the file's delivery URL (Unit).

```gherkin
Scenario: Download the original
  Given "stage.jpg" is selected
  When I press "Download"
  Then I get the original file named "stage.jpg"
```

**Operations**
- Role: Editor.
- API: `GET .../media/{id}/original` (200; 404).
- User feedback: the browser's download.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 9 (if wanted).

### US-R292 - Who may use Media
As an organisation, I want clear roles for Media, so that files are handled by the right people.
- Editor, Publisher and Admin can browse, upload, organise, edit details, replace and delete (E2E, API). Role note: the Editor "edits global settings and media".
- A Viewer can browse and search but not change anything: no Upload, New folder, Replace, Delete and no editable details (E2E, API 403). Assumed.
- A Viewer sees, searches and downloads files in Media and changes nothing (Unit, API).
- Every write is checked on the server (API).

```gherkin
Scenario: Viewer reads only
  Given I am a Viewer
  When I open Media
  Then I can search and see details
  And I do not see "Upload", "New folder" or "Delete"
```

**Operations**
- Role: Editor to change; Viewer to read.
- API: writes return 403 for Viewers.
- User feedback: controls hidden.
- Activity: none.
- Telemetry and errors: `media.write_denied`.
- Background work: no.
- PR: resotone 9.

---

## Clarifications

Components
1. US-R201: may roles below Admin open Components at all?
2. US-R203: rename allowed once a component is used; blocking confirmation; in the request or as a job?
3. US-R204: is delete wanted; what happens to documents using a deleted component (until decided: refuse while used).
4. US-R205: change of kind wanted; which changes are allowed? Decided, see the story.
5. US-R206: freshness of the "used" counts.
6. US-R207: filter for unused; definition of "unused" for content types and Global components. Decided, see the story.
7. US-R208: save per component or every change at once; live update of open editors.
8. US-R209: what the delivery API returns for a published document that no longer fits; preview of affected documents before Save; flags computed on read or by a job. Decided, see the story.
9. US-R210: allowed characters, length, reserved words and case rules for technical names. Decided, see the story.
10. US-R211: is anything beyond a Components field needed for "a list of X"? Decided, see the story.

Fields
11. US-R213: drop "Options" from Add field; one Translated default rule. The Translated rule is decided, see the story.
12. US-R214: a native Table type, or Components field of rows. Decided, see the story.
13. US-R217: labels and help text single-language or per language. Decided, see the story.
14. US-R218: history versions on a field rename; job or request. Decided, see the story.
15. US-R219: conversion table between types. Decided, see the story.
16. US-R220: what happens to values when Translated is switched. Decided, see the story.
17. US-R221: required per language or default language only.
18. US-R222: default per language or copied. Decided, see the story.
19. US-R223: save or publish blocked; regex dialect. Decided, see the story.
20. US-R224: confirm existing text keeps removed formatting; allowed components inside text. Decided, see the story.
21. US-R225: Number rules (smallest, largest, step, whole numbers, decimal or float). Decided, see the story.
22. US-R226: Yes or no tri-state; meaning of Required. Decided, see the story.
23. US-R227: storage of date with time and time zone. Decided, see the story.
24. US-R228: maximum number of files in a gallery; kind changes. Decided, see the story.
25. US-R229: confirm the alt text floor rule; behaviour for existing images without alt text when the project rule is switched on. Decided, see the story.
26. US-R230: valid combinations of Show as and several choices.
27. US-R231: keep Documents of a type and Reference both, or merge. Decided, see the story.
28. US-R233: which components may be a single component; backfill of existing documents. Decided, see the story.
29. US-R234: flag or block a link to a deleted page on publish. Decided, see the story.
30. US-R235: the link picker design. Decided, see the story.
31. US-R236: rules for Reference. What a site gets, and that Option takes no documents, is decided, see the story.
32. US-R237: subdomain matching; meaning of an empty list. Decided, see the story.
33. US-R238: groups per component or project-wide; translated. Decided, see the story.
34. US-R239: default width. Decided, see the story.
35. US-R240: which types may be the title. Decided, see the story.
36. US-R241: condition scope; hidden required fields. Decided, see the story.
37. US-R243: what happens to stored values after Delete field; undo.
38. US-R244: confirm that rules never block drafts. Decided, see the story.

Lists and tags
39. US-R250: list size limits and search. Decided, see the story.
40. US-R251: default label. Decided, see the story.
41. US-R252: rename, delete and technical-name rename of lists. Decided, see the story.
42. US-R253: name fallback; entry order; renaming a value that is in use. Decided, see the story.
43. US-R255: result of deleting a value in use. Decided, see the story.
44. US-R256: import mode (add, replace, update), size limit, delimiter, job for large files. Decided, see the story.
45. US-R259: translated tag names. Decided, see the story.
46. US-R260: rename and delete of tags. Decided, see the story.
47. US-R261: Editors creating tags; tags in draft or immediate. Decided, see the story.
48. US-R262: several tags (all or any); remembering the filter. Decided, see the story.
49. US-R263: delivery filter parameter. Decided, see the story.
50. US-R264: which roles change lists and tags. Decided, see the story.

Media
51. US-R270: paging of large libraries.
52. US-R271: matching rules; search scope.
53. US-R272: Videos and Audio filters.
55. US-R274: type sniffing.
56. US-R275: alt text before or after upload completes.
57. US-R276: Upload media entry point behaviour.
58. US-R277: fallback while versions are made; sizes and URL form.
59. US-R278: nested folders; folder name rules.
60. US-R279: undo.
61. US-R280: rename and delete rules; who may; what happens to files.
62. US-R281: effect of a rename of the file name on the URL; concurrent edits; when detail changes reach published pages.
63. US-R282: the delivered shape of an asset; empty alt value.
64. US-R284: copyright required by a project rule.
65. US-R285: file tags shared with document tags; wanted in first version.
66. US-R286: what counts as a use (history, Bin); how it is tracked.
67. US-R288: what a replace keeps; immediate or on publish; build hook.
68. US-R289: delete of a used file; retention; role.
69. US-R290: nested overlays; upload within the picker.
70. US-R291: download wanted.
71. US-R292: Editor deleting used files, see US-R289. Viewer access to Media is decided, see the story.
