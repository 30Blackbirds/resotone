# User stories, batch 4: settings, activity, onboarding, import and delivery (Resotone)

Status: Draft, 2026-12-18.

Conventions
- Test layer per criterion: Unit, Integration, API, E2E. Scenarios use visible text and roles, not selectors.
- UI labels are written in English, as in the prototype.
- Resotone is open source: no customer-specific behaviour. Musikskolen Gasolin', Kobber Natbus and the like appear in Gherkin as example data only.
- Endpoint paths in the Operations blocks are proposals that show the shape of the call, not a decided API. Those of Epics 15 and 16 are as built. Management calls are written `/api/v1/projects/{project}/...`; delivery calls are `/delivery/v1/...` as in the use cases.
- Common rules (error format, rate limits, audit table, telemetry naming, Sentry policy, job runner) live in `platform-standards.md`. Operations blocks only say what differs.
- `[CLARIFY: ...]` marks something the use cases leave open. All of them are collected at the end.
- Stories in this batch do not depend on each other's numbers except where written.

Decisions applied
- Project settings is one overlay with a menu and one **Save** per page; its actors are the project's Developers and Admins.
- Webhooks come in three kinds: **Build hook** (plain POST), **Signed JSON** and **GitHub workflow**. Publishes within one minute are bundled into one build-hook call.
- API keys are read-only and have two accesses: **Published**, or **Drafts and published** (preview).
- Activity is project-wide, has two tabs (**What happened**, **Usage**) and is fed by an audit table written by every change; it is kept for 90 days on the installation.
- Import from Storyblok is generic, in four steps, and changes nothing in Storyblok. The access token is used once and never stored.
- Installation settings are configuration (environment or config file), not a Studio screen, unless a screen is designed later.
- Plans, quotas, AI and labs are left out on purpose. Workflows, maintenance mode and staging are later.

---

## Epic 14: Getting started

### US-R300 - Open Getting started and see progress
As a developer on a new project, I want Getting started to open by itself and show how far I am, so that I know what is left to connect my site.
- Getting started is a menu bar item on a new project, and opens as an overlay right after the project is created (E2E). A project from before Getting started existed has it too, until each person dismisses it; it opens by itself only when a project is created.
- The header reads "Connect a site to <project>" and "<n> of 8 done" (E2E).
- The view **Step by step** lists eight steps, each with a status lamp, a short text, a **Done** box and an action or code on the right (E2E).
- Step 1, "Create the project", is always done and its text names the project's languages (Unit, E2E).
- Ticking **Done** turns the lamp green and raises the count; unticking turns the lamp empty and lowers it (E2E).
- Done marks belong to the project and are shared by everyone in it; they are stored and survive a reload (Integration, E2E). Decided.
- Resotone does not tick steps itself; marks are set by hand (Unit). Decided.
- A copy of a project starts its own guide, and an export leaves it out (Integration).

```gherkin
Scenario: A new project opens Getting started
  Given I have just created the project "Kobber Natbus"
  Then Getting started opens over the editor
  And I see "Connect a site to Kobber Natbus" and "1 of 8 done"

Scenario: Tick and untick a step
  Given Getting started is open at "1 of 8 done"
  When I tick "Done" on "Write the first page"
  Then its lamp is green and I see "2 of 8 done"
  When I untick it
  Then its lamp is empty and I see "1 of 8 done"
```

**Operations** (rules in `platform-standards.md`)
- Role: every role reads it. An Editor or above ticks; a Viewer and a Reviewer see the boxes locked. Decided.
- API: `GET /api/v1/getting-started` and `PATCH` with `done` (a step and true or false), `source` or `framework`; the project is named by the `X-Resotone-Project` header. 400 for an unknown step, framework or source, 401 not signed in, 403 for a role that may not, 404 unknown project.
- User feedback: loading skeleton for the steps; a failed save of a tick reverts the box and says "Could not save, try again"; no empty state (the steps are fixed).
- Activity: none.
- Telemetry and errors: `getting_started.opened`, `getting_started.step_toggled` (step number only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R301 - Follow the eight steps with copyable code
As a developer, I want each step to show the exact action or code I need, so that I can connect my site without reading anything else.
- Step 2 "Define your first content type" has **Open Components**; step 3 "Write the first page" has **Open the editor** (E2E).
- Step 4 is "Create a <framework> app" for a new site and "Connect your <framework> site" for an existing site, with a Terminal block and a `.env` block holding `RESOTONE_URL`, `RESOTONE_PROJECT`, `RESOTONE_TOKEN`, `RESOTONE_PREVIEW_TOKEN` and `RESOTONE_STUDIO` (Unit, E2E). The Terminal block also installs our package for the framework. **Other** has only the `.env` block.
- `RESOTONE_URL` and `RESOTONE_PROJECT` are filled in with the real values of this installation and project; the two keys are placeholders that point to Project settings > API keys and are never real keys (Unit, E2E).
- Step 5 "Show content on the site" has the files that show a page at its address and answer 404 when there is none; for **Other** a call to the delivery API (E2E).
- Step 6 "Turn on the live preview" has the files of the preview page, which starts the bridge in draft mode, and **Set the preview URL**, which opens Project settings > Preview (E2E).
- Step 7 "Rebuild on publish" is marked optional and has **Add a webhook**, which opens Project settings > Webhooks with the Add webhook dialog (Unit). A Publisher, who may only look, has **Open Webhooks**; the roles below have no button.
- Step 8 "Invite your team" has **Invite people** for an Admin, which opens Project settings > Members and roles (Unit). Decided. The other roles read that an Admin invites.
- Every code block has a **Copy** button that copies exactly the shown text and says "Copied" (E2E).
- The `.env` block explains that the preview in step 6 needs a key with access **Drafts and published**, and that a **Published** key is for the live site; both stay on the server (Unit). Decided: two keys.
- Step 4 says, for every kind of site, to check that `.env` is in `.gitignore` before the keys go in, and that the server of the live site needs the same settings (Unit).
- Step 6 also shows the preview URL to enter, with its placeholders, to copy (Unit).
- The step actions open the right overlay without losing the Getting started state (E2E).

```gherkin
Scenario: Copy the environment block
  Given Getting started shows step 4 for a Nuxt site
  When I press "Copy" on the ".env" block
  Then I see "Copied"
  And the clipboard holds RESOTONE_URL and RESOTONE_PROJECT with this project's real values and a token placeholder

Scenario: Jump to the preview setting
  Given Getting started is open at step 6
  When I press "Set the preview URL"
  Then Project settings opens on "Preview"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer sees it; the actions open places that enforce their own roles.
- API: none new; reads the project and installation URL. The snippets are built in Studio.
- User feedback: "Copied" on copy; clipboard refused shows "Could not copy, select the text".
- Activity: none.
- Telemetry and errors: `getting_started.code_copied` (step number only, never the text). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R302 - Choose the kind of site and the framework
As a developer, I want to say whether the site is new, existing or coming from Storyblok, and which framework it uses, so that the steps and code fit my setup.
- The source menu offers **New site** and **Existing site** (Unit). **Moving from Storyblok** comes with M13.
- Framework buttons: **Nuxt**, **Next.js**, **Astro**, **SvelteKit**, **Other** (E2E).
- New site: step 4 starts with the framework's create command, for example `npm create nuxt@latest web` for Nuxt, as the framework's own documentation has it. Existing site: step 4 only installs the package and adds the settings (Unit).
- Nuxt installs `@resotone/nuxt`, names the content types the site shows and uses `useResotonePage(path)`, which also shows the drafts; Next.js, Astro and SvelteKit install `@resotone/client` (E2E). Only names that the packages export are shown (Unit).
- What each framework is shown gets a published page and, with a token, its draft from this installation (E2E, Integration). The files for Nuxt run in Nuxt only, so a built site proves them.
- **Other** needs no package: plain HTTP (`curl` with a bearer token) and a `<script>` tag for the bridge (E2E).
- The link "<framework> guide" opens the framework's own documentation, and "Guide to <package>" beside it our guide to the package, at the part about the framework (Unit). Decided: one page per package in `docs/`.
- (M13) **Moving from Storyblok** replaces the steps with the view in US-R305 (E2E).
- The choice belongs to the project, is kept for the next visit and is shared by the views Step by step and With an agent (Integration, Unit). Decided. A Viewer and a Reviewer can look at another framework, which is not saved.
- The packages `@resotone/client` and `@resotone/nuxt` are built in the same pull request as the snippets that use them (Integration). `@resotone/client` is built: packed and installed in a site, it reads a published page, a draft, a moved page, a page in a folder, another language and the global settings from the real server. `@resotone/nuxt` is built: packed and installed in a Nuxt site that is built for production, it shows the same pages but for the global settings, answers 404 and 503, and sends the visitor of a moved page on.
- A new site of each framework, made with the commands and files shown, is built for production and shows a page, a page in a folder and a draft; answers 404 for a missing page and an error when Resotone is down; sends the visitor of a moved page on for good, with the query; has no key in the browser; and follows Studio in the preview (Integration, every night: `starter-sites.yml`).

```gherkin
Scenario: Nuxt, new site
  Given Getting started is open
  When I choose "New site" and "Nuxt"
  Then step 4 shows "npm create nuxt@latest web" and "npm install @resotone/nuxt"
  And step 5 shows the files that get a page and draw it

Scenario: Other framework
  Given Getting started is open
  When I choose "Existing site" and "Other"
  Then step 4 shows no package to install
  And step 5 shows a curl call with a bearer token
  And step 6 shows a script tag for the bridge
```

**Operations** (rules in `platform-standards.md`)
- Role: any project member.
- API: part of the getting-started preferences (US-R300). Same errors.
- User feedback: the view switches at once; no loading state.
- Activity: none.
- Telemetry and errors: `getting_started.source_chosen`, `getting_started.framework_chosen` (the choice, no project data). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5; the packages in resotone 12, and the criterion marked (M13) in that.

### US-R303 - Set up the site with a coding agent
As a developer, I want a ready prompt for my coding agent, so that the agent builds the site from my project's real schema.
- The view **With an agent** shows "Paste this into your coding agent" and a prompt block with **Copy** (E2E).
- The prompt holds: the framework, the Resotone URL variable, the project name and id, the languages and the default language, the content types and components, and the schema URL `$RESOTONE_URL/delivery/v1/schema` (Unit, Integration).
- The prompt is built from the project's real data at the time it is opened (Unit), and includes the commands and the code of the chosen framework from Step by step. It names the package and our guide to it.
- The prompt tells the agent to create or use the app, read the schema, write one render component per Resotone component, render pages by slug with a 404 and a redirect of a page that has moved, add the preview bridge in draft mode only, read the keys from `RESOTONE_TOKEN` and `RESOTONE_PREVIEW_TOKEN` on the server only, and never commit them (Unit).
- The prompt never contains a real key (Unit, API).
- The button after the prompt is labelled with the steps it really marks, "Done, mark steps 4 to 6" (the app, the content and the preview), and marks exactly those (Unit). Decided.
- A project without content types shows a notice "Define a content type first" with **Open Components**, and the prompt says so (Unit). Decided.

```gherkin
Scenario: Prompt reflects the project
  Given project "Kobber Natbus" has languages da and en with da as default and a content type "release"
  When I open "With an agent" and choose "Nuxt"
  Then the prompt names "Kobber Natbus", its id, "da, en", "release" and the schema URL
  And it says the token is read from RESOTONE_TOKEN and never committed

Scenario: No content types yet
  Given the project has no content types
  When I open "With an agent"
  Then I see "Define a content type first" and a button "Open Components"
```

**Operations** (rules in `platform-standards.md`)
- Role: any project member sees it. The prompt contains no secret, so Viewer is enough.
- API: reads the schema through the management side of the same data as `/delivery/v1/schema` (US-R368). 401, 403, 404 as usual.
- User feedback: loading skeleton while the schema is read; failure shows "Could not read the project, try again" with a retry button.
- Activity: none.
- Telemetry and errors: `getting_started.prompt_copied`. No prompt text in telemetry. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R304 - Learn the basics as an editor
As an editor, I want a short guide with only three steps, so that I know how to write, add images and publish.
- The view **For editors** has no framework or source choices and shows three steps, each with a **Done** box (E2E).
- Step "Write the first page": pick a page in the tree, click on the site and type; it stays a draft until published; **Open the editor** (E2E).
- Step "Add images": drop images into Media; write the alt text once and it follows the image everywhere; **Open Media** (E2E).
- Step "Publish": the text says the site shows the page after publishing and, for static sites, after the build, instead of promising "within a minute" for all sites: "The site shows it when it next reads it, or after its build" (Unit). Decided.
- The three steps' marks are kept like the marks in US-R300 (Integration). "Write the first page" is one mark in both views.

```gherkin
Scenario: Editor opens Media from the guide
  Given I am an Editor and Getting started shows "For editors"
  When I press "Open Media" on "Add images"
  Then the Media overlay opens
```

**Operations** (rules in `platform-standards.md`)
- Role: any project member.
- API: same as US-R300.
- User feedback: as US-R300.
- Activity: none.
- Telemetry and errors: `getting_started.step_toggled` with view "editors". Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

### US-R305 - Start from Storyblok in Getting started
As a developer moving from Storyblok, I want Getting started to explain the import and start it, so that I bring my space over before I connect the site.
- With **Moving from Storyblok** chosen the view says "Bring a Storyblok space over" and lists what happens: components become content types and components, stories become drafts, assets are copied into Media, and a config story becomes Global settings (E2E).
- **Import from Storyblok** opens the import window on step 1 (E2E, see US-R350).
- When the import has finished, a person who comes back to Getting started finds the normal steps again for the chosen framework (E2E).

```gherkin
Scenario: Start the import from Getting started
  Given Getting started shows "Moving from Storyblok"
  When I press "Import from Storyblok"
  Then the window "Import from Storyblok" opens on "Connect"
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin (the import changes the project; see US-R350).
- API: none of its own.
- User feedback: none beyond the import window.
- Activity: none here; the import writes its own entries (US-R356).
- Telemetry and errors: `getting_started.import_opened`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 13.

### US-R306 - Dismiss Getting started and bring it back
As a project member, I want to dismiss Getting started and still find it, so that the menu bar is quiet but the guide is not lost.
- **Dismiss** closes the overlay, returns to the editor, removes **Getting started** from the menu bar, and shows "Getting started is in the Help menu" (E2E).
- Help > **Getting started** opens the overlay and puts the item back in the menu bar (E2E).
- The dismissed state belongs to the person in the project, is stored, and survives a reload and a new sign-in (Integration, E2E). Decided. Opening the guide in any way brings the item back.
- A new project shows Getting started again even when another project was dismissed (Integration).
- The resources at the bottom open real addresses (Unit). Decided: Documentation and Source code from the installation's settings, hidden without one, and Delivery API the reference of this installation.

```gherkin
Scenario: Dismiss and return
  Given Getting started is open
  When I press "Dismiss"
  Then I am in the editor and I see "Getting started is in the Help menu"
  And the menu bar has no "Getting started"
  When I open the Help menu and choose "Getting started"
  Then the overlay opens and the menu bar shows "Getting started" again
```

**Operations** (rules in `platform-standards.md`)
- Role: any project member.
- API: `PUT /api/v1/getting-started/dismissed` with `{dismissed}`, for every role. Errors as US-R300.
- User feedback: toast on dismiss; a failed save keeps the overlay open and says "Could not save, try again".
- Activity: none.
- Telemetry and errors: `getting_started.dismissed`, `getting_started.reopened`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 5.

---

## Epic 15: Project settings

### US-R310 - Change the project's basics
As a project Admin, I want to change the project's name and its content defaults, so that the project behaves as I want.
- Project settings > **Project** shows **Project name**, **Project id** (read-only, with **Copy**), **Default content type** and **Allow special characters in slugs** (Unit, E2E).
- **Copy** on the id says "Copied" (Unit).
- **Default content type** is chosen already in **New document**, and is the type of a document that the API is asked for without one (Unit, API). It can be **None**, and a type that can no longer be made counts as none.
- With **Allow special characters in slugs** off, new slugs accept only a-z, 0-9, dash and underscore; the editor rejects others with an explanation (Unit, API).
- Turning the option off while slugs already use special characters keeps the existing slugs and only restricts new and changed ones (Integration). Decided.
- An empty or whitespace-only name is refused with "Name is required" and nothing is saved (Unit, API).
- Two projects may have the same name; their addresses are unique, and a rename keeps the address (API). Decided.
- **Save** says "Saved"; the new name shows in the menu bar and the project list at once (E2E).
- The page also has what the project had before: the content types in use, the home page (US-R041), the time zone and **Require approval** (US-R166) (Unit). Decided.

```gherkin
Scenario: Rename the project
  Given I am Admin and Project settings is open on "Project"
  When I change "Project name" to "Kobber Natbus Live" and press "Save"
  Then I see "Saved"
  And the menu bar shows "Kobber Natbus Live"

Scenario: Empty name
  Given Project settings is open on "Project"
  When I clear "Project name" and press "Save"
  Then I see "Name is required" and nothing is saved
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin. The name and **Require approval** are for Admins only.
- API: `PATCH /api/v1/projects/{id}` with `If-Match` for the name; `GET` and `PUT /api/v1/settings/documents` for the default type and the slugs. 400, 401, 403, 404, 412 (changed by someone else), 422 (`invalid_default_type`).
- User feedback: Save button shows a spinner; "Saved" on success; field errors inline; a conflict from another person's save says "Someone else changed the settings, reload".
- Activity: `project.updated`.
- Telemetry and errors: `project.settings_saved` (the page only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 10.

### US-R311 - Set the preview addresses
As a developer, I want to list the addresses the editor can show my site from, so that editors see drafts on the real site.
- Project settings > **Preview** has a table with **Name** and **URL** and the text "The editor shows the site from one of these addresses. Pick one in the editor" (E2E).
- **Add preview URL** adds a row; each row can be edited and removed (E2E). Decided: rows are changed in place. Nothing is stored before **Save**, so removing one asks nothing, and leaving with a change that is not saved does. The first address is the one shown until a person picks another; it is not marked and rows are not reordered.
- A URL needs the placeholder `{path}` or `{slug}`; without both Studio warns "The address has no {path} or {slug}, so the editor cannot open a page" and still lets the person save (Unit). Decided. `{path}` is the path of the page on the site, such as `/releases/midnat-havn`, and `/` for the front page; `{type}`, `{slug}` and `{locale}` can be used too.
- A URL must be a valid https address with a fixed host; http is for `localhost` only. `{token}` must be in it, since the site shows the draft only with the token (Unit, API). Decided.
- A name is required, at most 60 characters, and unique within the project, upper and lower case being the same (Unit, API). A project has at most 20 addresses (API). Decided.
- Rows are saved with one **Save** for the page (E2E). The same page is reached from Getting started > **Set the preview URL**.
- Saved addresses are what the editor offers in US-R312 (E2E).
- With no preview address the editor says "No preview address is set" with a link to Project settings > Preview for a person who may change it, and says who can to one who may not, and a link to Getting started for both (Unit).

```gherkin
Scenario: Add a local preview address
  Given I am Admin and Project settings is open on "Preview"
  When I press "Add preview URL", enter "Local" and "http://localhost:3000/api/preview?path={path}&token={token}" and press "Save"
  Then I see "Saved"
  And "Local" is listed in the table

Scenario: Missing placeholder
  Given Project settings is open on "Preview"
  When I add the URL "https://example.test/preview?token={token}" without "{path}" and "{slug}"
  Then I see "The address has no {path} or {slug}, so the editor cannot open a page"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin (US-R051). Everyone with a role in the project can read the addresses.
- API: `GET` and `PUT /api/v1/settings/preview-addresses`. 400 (`name_required`, `name_too_long`, `name_taken`, `invalid_url` with the `index` of the address, or `too_many_addresses`), 401, 403, 404. The address a project had before is the first one, "Production". `GET` and `PUT /api/v1/settings/preview` read and change the first address only, for clients made before there could be several.
- User feedback: Save spinner and "Saved"; inline errors per row; empty state "No preview address yet. Add one so editors can see drafts on the site".
- Activity: `project.preview_addresses_set`, with the number of addresses and none of them.
- Telemetry and errors: `project.preview_addresses_saved` (row count only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6.

### US-R312 - Pick a preview address in the editor
As an editor, I want to pick which preview address the editor shows, so that I can switch between the production site and a local one.
- The editor shows a control with the names of the saved preview addresses; the first is used by default (E2E). Decided: it sits over the site, after the sizes. The choice is the person's own, kept per project in the browser.
- Choosing an address reloads the middle pane with that address and the open page's path in `{path}` (E2E).
- With one address the control is not shown (Unit). Decided.
- A page that fails to load shows "The site did not answer at <name>" and offers to pick another address (E2E). Decided: it is said when the bridge has not answered in 10 seconds and a request for the front page of the address fails too, so a site without the bridge is not taken for a silent one. That request has no token, no path and no cookies. The message offers **Reload** and can be hidden; it goes away when the site answers, and the panel works all the while. Studio cannot tell a silent site from one the browser stops: Safari shows no http site inside a Studio on https, and Chrome asks first. Nor from a site without the bridge whose front page sends `Cross-Origin-Resource-Policy: same-origin`.
- The choice does not change the project's settings for other people (Unit).

```gherkin
Scenario: Switch to the local site
  Given the project has the preview addresses "Production" and "Local"
  And I am editing the page "Home"
  When I choose "Local" in the preview address control
  Then the middle pane loads "http://localhost:3000/api/preview?path=/&token=..."

Scenario: Site does not answer
  Given I chose "Local" and no site runs on my machine
  Then I see "The site did not answer at Local" and I can choose "Production"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer (it is a view choice, no change to data).
- API: none; the choice is kept in the browser. Decided.
- User feedback: pane shows a spinner while loading; failure text as above; empty state links to Project settings > Preview.
- Activity: none.
- Telemetry and errors: `preview.address_picked`, `preview.load_failed` (no URL in telemetry, since it may be a private address). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6.

### US-R313 - Set the languages
As a project Admin, I want to say which languages the project has, so that the editor, lists and delivery API follow.
- Project settings > **Languages** has **Languages**, **Default language** and **Fall back to the default language when a translation is missing** (on by default) (Unit).
- The default language must be one of the listed languages (Unit, API).
- An unknown language code is refused with a message naming the code (Unit, API). Decided: a code is a BCP 47 tag whose parts are registered.
- Removing a language shows the warning "Values in <language> will be hidden" before saving. Its values are kept, but neither shown nor delivered, and are back when the language is added again (E2E, API). Decided.
- Adding a language shows it in the editor's language menu, the Lists name columns and the delivery API (Unit, API).
- With fall back on, a missing translation returns the default language's value from the delivery API; with it off, the field is empty (API).
- At least one language is required (Unit, API).
- A project that never chose its languages keeps the ones it was served in (API). Decided.

```gherkin
Scenario: Add English
  Given the project has the language "da"
  When I set Languages to "da, en", keep the default "da" and press "Save"
  Then the editor's language menu offers "da" and "en"

Scenario: Unknown code
  Given Project settings is open on "Languages"
  When I enter "da, xx-nope" and press "Save"
  Then I see "Unknown language code: xx-nope" and nothing is saved

Scenario: Remove a language with content
  Given the project has "da" and "en" and pages have English text
  When I set Languages to "da" and press "Save"
  Then I first see "Values in en will be hidden" and must confirm
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin. Everyone with a role in the project can read them.
- API: `GET` and `PUT /api/v1/settings/languages`. 401, 403, 404, 422 (`unknown_locale` with the `locale`, `invalid_default_locale`, `no_locale`, `invalid_locales`). `GET` and `PUT /api/v1/settings/locales` still read and change the list alone.
- User feedback: Save spinner and "Saved"; inline errors; confirmation dialog when a language is removed.
- Activity: `project.languages_changed`.
- Telemetry and errors: `project.settings_saved` (the page only). Sentry only for unexpected errors.
- Background work: no (hiding is a query rule, not a job).
- PR: resotone 10.

### US-R314 - Set media rules
As a project Admin, I want to limit what can be uploaded, so that Media stays within what the site can use.
- Project settings > **Media** has **Largest file** (for example 50 MB), **Allowed file types** (for example `jpg, png, webp, avif, pdf, mp3`) and **Require alt text on images** (Unit). Decided: svg is never taken, since it can hold a script.
- Uploads over the largest size or of another type are refused by the API and in Studio with a message naming the rule (API, E2E).
- With the alt text rule on, publishing warns about an image without alt text and does not stop. A field of a component with **Require alt text** stops it (Integration). Decided: both apply, and the field is the stricter.
- A value that is not a size or a list of known types is refused inline (Unit, API).
- Changing the rules does not touch files already in Media; they are flagged where they break the new rules (Unit). Decided.
- The installation has an upper bound that the project value cannot exceed, `RESONANS_MAX_UPLOAD_MB`, 50 MB by default (Unit, API). Decided.
- A new project takes files up to 50 MB and requires alt text. One from before keeps 25 MB and does not (Integration). Decided.

```gherkin
Scenario: File type not allowed
  Given Allowed file types are "jpg, png, pdf"
  When someone uploads "song.mp3" to Media
  Then the upload is refused with "mp3 is not an allowed file type"

Scenario: Change the largest file
  Given Project settings is open on "Media"
  When I set "Largest file" to "10 MB" and press "Save"
  Then I see "Saved" and a 12 MB upload is refused
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin.
- API: `GET` and `PUT /api/v1/settings/media`. 401, 403, 404, 422 (`invalid_media_rules`). Upload refusals are 413 (size) and 415 (type).
- User feedback: Save spinner and "Saved"; inline errors.
- Activity: `project.media_rules_changed`.
- Telemetry and errors: `project.settings_saved` (the page only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 10 (rules), resotone 9 (enforcement in Media).

### US-R315 - Set project members' roles
As a project Admin, I want to give each member a project role, so that people can do what they should and no more.
- Project settings > **Members and roles** has a table with **Name** and **Role** (Unit).
- The organisation owner shows as "Admin, owner of <organisation>" and cannot be changed here (Unit, API). An organisation admin shows as "Admin, through the organisation".
- For other members the role is picked from **Viewer**, **Reviewer**, **Editor**, **Publisher**, **Admin** and applied with **Save** (E2E). Someone who is a Developer keeps that role until another is picked.
- The page explains each role (Unit).
- The last person with the role Admin in the project can be given another (API). Decided: the owners of the organisation are always its Admins, so none is without one.
- A role change takes effect on the person's next request, not at next sign-in (API, Integration).
- Admins may lower their own role, for the same reason (API). Decided.
- The change is written to Activity as "changed the role of <person> to <role>" (Integration).
- A member of the organisation without a role in the project is listed with "No access" and can be given one (Unit, API). Decided: there is no default role.

```gherkin
Scenario: Make a member Editor
  Given Agnes Hedegaard is a Viewer in the project
  When I set her role to "Editor" and press "Save"
  Then I see "Saved"
  And Activity shows "changed the role of Agnes Hedegaard to Editor"

Scenario: The owner cannot be changed
  Given Søren Graham is owner of Musikskolen Gasolin'
  Then his row shows "Admin, owner of Musikskolen Gasolin'" and has no role menu
```

**Operations** (rules in `platform-standards.md`)
- Role: project Admin.
- API: `PUT /api/v1/projects/{id}/members/{person}` with the role. 400 (unknown role), 401, 403, 404. `GET /api/v1/projects/{id}/members?everyone=1` lists the organisation's members too, by name and without their addresses.
- User feedback: Save spinner and "Saved"; a refused change names the reason.
- Activity: `member.role_changed`.
- Telemetry and errors: `project.settings_saved` (the page only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 10 (screen), resotone 1 (membership tables).

### US-R316 - Remove a member from the project
As a project Admin, I want to remove someone from the project, so that a person who left loses access to it.
- Each row has **Remove from project**, except the owner's, an organisation admin's and the person's own (Unit).
- A confirmation says what the person loses and that their drafts and comments stay in the project (Unit, E2E). Decided.
- The person stays a member of the organisation and keeps their other projects (API).
- The owner cannot be removed (API).
- A removed person's open session loses access to this project at once (API).
- The removal is written to Activity (Integration).

```gherkin
Scenario: Remove a member
  Given Agnes Hedegaard is an Editor in the project
  When I press "Remove from project" on her row and confirm
  Then she is no longer listed
  And she cannot open the project, but still sees her other projects
```

**Operations** (rules in `platform-standards.md`)
- Role: project Admin.
- API: `DELETE /api/v1/projects/{id}/members/{person}`. 401, 403, 404, 409 (their access comes from the organisation).
- User feedback: confirmation dialog; "Member removed" toast; a failure keeps the row and says why.
- Activity: `member.removed`.
- Telemetry and errors: the answer to the confirmation only. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 10.

### US-R317 - Invite someone to the project
As a project Admin, I want to invite a person to the project with a role, so that they can start working without a second step.
- **Invite to project** opens a dialog asking for an email address and a role (Unit). Decided: it is the dialog of the organisation (US-R035) with this project chosen.
- The person receives an invitation mail; the page lists the invitation with its role (Unit, API).
- Accepting the invitation also makes the person a member of the organisation (API).
- An address that already belongs to a member is refused with "<address> is already a member" (Unit, API).
- An address with a pending invitation says so and offers to send it again (Unit, API).
- Without email sending on this installation the invitation is made all the same, and the Admin gets its link to send, shown once (Unit, API). Decided in US-R014.
- The invitation is accepted or declined as in the accounts stories.
- There is one invite function per level: this dialog for the project and the organisation page for the organisation (Unit). Decided: both stay, and are the same dialog.

```gherkin
Scenario: Invite an editor
  Given I am Admin and email sending is on
  When I press "Invite to project", enter "agnes.hedegaard@sangakademiet.example.test", choose "Editor" and send
  Then I see "Invitation sent"
  And "agnes.hedegaard@sangakademiet.example.test" is listed as invited with the role "Editor"

Scenario: Already a member
  Given Agnes Hedegaard is a member
  When I invite her address again
  Then I see "agnes.hedegaard@sangakademiet.example.test is already a member"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Admin.
- API: `POST /api/v1/organisations/{id}/invitations` with the project and the role in `grants`. 400 (bad address), 401, 403 (a role they may not give), 404, 409 (`already_member`, `already_invited`).
- User feedback: Send spinner; "Invitation sent"; mail failure says "We could not send the mail, try again" and keeps the invitation as pending.
- Activity: `member.invited`.
- Telemetry and errors: `invitation.sent`. No address in telemetry. Sentry for mail relay failures.
- Background work: yes, the mail goes through the mail queue so a relay outage does not lose it.
- PR: resotone 10, with resotone 2 (invitations, SMTP).

### US-R318 - Export the project
As a project Admin, I want to export everything in the project, so that I have my own copy.
- Project settings > Danger zone > **Export** says "All documents, components, lists and media as one archive" (Unit). Decided: seen and used by the Admins of the project only.
- Pressing **Export** says "Export started"; the work runs in the background, and a progress line shows it, also to the person who comes back later (Unit, Integration, E2E).
- When ready, the Admin gets a download of the archive in Studio, with its size and the day it is deleted (Unit, E2E). Decided: no mail is sent. The row in Activity opens this page, where the download is.
- The archive holds documents with their draft and all versions, components, lists, tags, folders, global settings, navigations, languages and media with their details and files (Integration). Decided: one zip of JSON files in a documented form with a version (`docs/project-export.md`). It cannot be imported yet; import is M13.
- The archive contains no API keys, webhooks, preview addresses, secrets or password data, and no comments, names, email addresses or ids of people (Unit, Integration). Decided: every field in it is chosen by name.
- A media file that the storage does not have is listed in the archive and does not stop the export (Integration). Decided.
- A second export while one runs is refused with "An export is already running" (API, Unit).
- A failed export says so and offers **Try again** (Unit). An export whose server died is taken up again, and fails after three attempts (Integration).
- The archive is private to the person who asked, is checked against their role at every download, and has no public address (API, Integration, E2E). Decided: it is deleted after seven days, and earlier when that person makes a new one or the project is purged.
- On a storage where every file is public (Bunny) there is no export, and the page says so (Unit, API). Decided.

```gherkin
Scenario: Export
  Given I am Admin and Project settings is open on the danger zone page
  When I press "Export"
  Then I see "Export started"
  And when it is ready I can download the archive

Scenario: Export already running
  Given an export is running
  When I press "Export"
  Then I see "An export is already running"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Admin.
- API: `POST /api/v1/exports` (202), `GET /api/v1/exports` for the status, `GET /api/v1/exports/{id}/download`, in the project of the `X-Resotone-Project` header as every other call. 401, 403, 404, 409 (already running), 410 (deleted), 501 (the storage is public). An API key gets 403.
- User feedback: "Export started"; a progress line while it runs; success shows a download button; error shows "Export failed" with **Try again**.
- Activity: `project.exported`.
- Telemetry and errors: `project.export.started`, `project.export.finished`, `project.export.failed` (size bucket, no content). Sentry for failed jobs.
- Background work: yes, a job.
- PR: resotone 10.

### US-R319 - Duplicate the project
As a project Admin, I want to copy a project, so that I can start a new one from a good setup.
- Project settings > Danger zone > **Duplicate** says "Copies components and lists, optionally the content" and opens a dialog with a name, an address and the choice **Copy the content too**, off from the start (Unit, E2E). Decided.
- It takes both the role Admin in the project and the right to create projects in its organisation; others do not see it, and an API key cannot do it (Unit, API). Decided.
- The new project is in the same organisation and the person who duplicates becomes its Admin (Integration).
- Components, lists, tags, global settings, languages and media rules are always copied (Integration, E2E). Decided: also the settings that shape content: the content types in use, the default type, the time zone, the rule for addresses and Require approval. Without the content, a global setting that points at a page or a file has that value emptied.
- With the content, pages and media are copied too, with their folders and the navigations, and every page arrives as a draft, so nothing goes live (Integration, E2E). Decided: a page is copied as the editor shows it now. Earlier versions, comments, approvals, planned publishing, the bin, redirects and Activity are not copied.
- Members, API keys, webhooks, preview addresses and every secret are never copied (Integration). Decided.
- Every link, reference and use of a file in the copy points at the copy, never at the first project (Unit, Integration). Decided.
- The name need not be unique; the address must be (API, Unit). Decided, as in US-R310.
- The copy runs in the background. The new project shows "Copying" with how far it is, and nothing in it can be opened, changed, published or fetched by a site until it is ready (Unit, API, E2E).
- A copy that fails leaves no project and no files. The danger zone of the first project says why, with **Try again** (Unit, Integration). One whose server died is taken up again, and fails after three attempts (Integration).
- A media file that the storage does not have is counted, said, and does not stop the copy (Unit, Integration). Decided.
- A project cannot be deleted while it is copied from or to, and one copy of a project runs at a time (API, Unit). Decided.
- No webhook, mail or notification is sent because of a copy (Integration). Decided.
- On a storage that cannot read its files back (Bunny) a project is duplicated without its content only, and the dialog says why (Unit, API). Decided.
- "Components from another project" in the New project dialog stays (E2E in US-R043). Decided: it copies components and the lists they use, from any project the person can open.

```gherkin
Scenario: Duplicate without content
  Given I am Admin of "Kobber Natbus" and may create projects in its organisation
  When I press "Duplicate", enter "Kobber Natbus Staging" and leave "Copy the content too" off
  Then a project "Kobber Natbus Staging" exists in the organisation with the same components and lists and no documents

Scenario: Duplicate with content
  Given "Kobber Natbus" has a published page
  When I press "Duplicate", enter "Kobber Natbus Staging" and choose "Copy the content too"
  Then "Kobber Natbus Staging" has the page as a draft
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin of the project, and owner or admin of its organisation.
- API: `POST /api/v1/projects/{projectId}/duplicates` (202 with the new project), `GET` the same for the person's last copy. 400, 401, 403, 404, 409 (`address_taken`, `project_duplicating`), 501 (`content_unavailable`). A project that is being copied answers 409 `project_copying`, and 404 to a site.
- User feedback: the dialog closes and the new project opens on "Copying"; a message says when it is ready.
- Activity: `project.duplicated` (in the source) and `project.created` (in the organisation).
- Telemetry and errors: `project.copy.started`, `project.copy.finished`, `project.copy.failed` (no content or names), `project.copy.file_missing`. Sentry for failed jobs.
- Background work: yes, a job, also without the content.
- PR: resotone 10.

### US-R320 - Delete the project
As an owner of the organisation, I want to delete a project safely, so that I do not remove one by mistake.
- Project settings > **Danger zone** has **Delete project** in red, with what it does (Unit).
- Pressing it opens a confirmation that asks the person to type the project's address; the confirm button is disabled until it matches (Unit, E2E). Decided in US-R045: the address, since two projects may have the same name.
- On confirm, the project and all it holds are hidden and Studio shows the projects overview (Unit, API). Decided in US-R045: nothing is removed until the installation's operator does it, or its days in the bin have passed.
- Keys of the deleted project stop working at once (401) and its webhooks stop firing (API, Integration).
- **Cancel** closes the dialog and changes nothing (Unit).
- Only an owner of the organisation may delete or move the project (API). Decided. Its other Admins see who the owners are.
- Media files go from storage when the project is removed for good (Integration). Decided in US-R045.
- A project in the middle of an export cannot be deleted until it ends, and the answer says so (Unit, API). An export whose server died does not hold it back. The same for an import waits for M13.
- The deletion is recorded in the log of the server, and as an entry of the organisation, which its owners and admins see (US-R348) (Integration).

```gherkin
Scenario: Delete needs the name
  Given I own the organisation of "Kobber Natbus" and I pressed "Delete project"
  Then the button "Delete project" is disabled
  When I type "kobber-natbus"
  Then the button is enabled
  And after I press it I see the projects overview without "Kobber Natbus"

Scenario: Cancel
  Given the delete confirmation is open
  When I press "Cancel"
  Then the project is unchanged
```

**Operations** (rules in `platform-standards.md`)
- Role: owner of the organisation (US-R045).
- API: `DELETE /api/v1/projects/{id}?confirm=<address>` with `If-Match`. 400 (the address does not match), 401, 403, 404, 412.
- User feedback: confirm button spinner; success lands on the projects overview with "Project deleted"; failure keeps the dialog.
- Activity: `project.deleted` (in the organisation's log).
- Telemetry and errors: `project.deleted`. Sentry for storage clean-up failures.
- Background work: yes, removal of media files and of rows beyond the first transaction.
- PR: resotone 10.

### US-R321 - Project settings are read by everybody, changed by Developers and Admins, and saved page by page
As a project member, I want Project settings to show what I may change and nothing I may not, so that I do not try things that fail.
- Each page has a lowest role that sees it and one that may change it. Everybody in the project sees **Project**, **Preview**, **Languages** and **Media**, a Publisher also **Webhooks** as in US-R333, a Developer also **API keys**, and an Admin also **Members and roles** and **Danger zone**. The menu has only the pages the person sees (Unit). Someone who sees a page and may not change it sees its values in place of the fields, no **Save**, and one line that says who can change it (Unit, E2E). Decided.
- Calls to change settings by a role that may not get 403 even when the UI is bypassed, and what everybody can read holds no secret (API).
- One **Save** at the top applies to all unsaved changes on the open page (Unit, E2E).
- Leaving a page with unsaved changes asks "Discard unsaved changes?" (Unit, E2E).
- A failed save keeps what the person typed and shows the error (Unit).
- Pages with their own action buttons (Webhooks, API keys, Danger zone) save at once and do not use Save (Unit).
- ⌘K and the menu bar open the overlay on the last used page (Unit). Each page has an address of its own, and the addresses from before lead to the right one. Decided.

```gherkin
Scenario: Editor opens settings
  Given I am an Editor
  When I open Project settings
  Then I see how the project is set up, and nothing I can change
  And the menu has no "API keys", "Members and roles" or "Danger zone"

Scenario: Unsaved changes
  Given I changed "Project name" and did not save
  When I click "Languages"
  Then I am asked "Discard unsaved changes?"
```

**Operations** (rules in `platform-standards.md`)
- Role: everybody in the project reads four pages; Developer or Admin to change them; Admin for the members and the danger zone.
- API: every call that changes a setting answers 403 to a role that may not.
- User feedback: a page that is only read says who can change it.
- Activity: none.
- Telemetry and errors: `project.settings_saved` (the page only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 10.

---

## Epic 16: Webhooks and API keys

### US-R330 - Add a webhook
As a project Admin or developer, I want to add a webhook, so that Resotone calls my build service or another system when content changes.
- Project settings > **Webhooks** explains "Resotone calls these addresses when content changes. Use a build hook to rebuild a static site" and lists webhooks with kind, events and **Last call** (Unit, E2E). Of the address only the host is shown, since the rest can be a secret.
- **Add webhook** opens a dialog with **Name** (for example "Vercel build"), **Kind**, **URL** and **When** (E2E).
- **Kind** is "Build hook: a plain POST, for Vercel, Netlify, Cloudflare Pages or Coolify", "Signed JSON: the change as JSON, signed with a secret" or "GitHub workflow: starts one with repository_dispatch" (Unit). Decided: GitHub was there before and stays.
- The URL field shows the hint "In Vercel: Project settings, Git, Deploy Hooks" for build hooks (Unit).
- **When** has the events Published, Unpublished, Deleted, Draft saved; the defaults are Published and Unpublished on, Deleted and Draft saved off (Unit). Decided.
- At least one event must be chosen (Unit, API).
- The URL must be https; http is refused (Unit, API). Decided. An installation for development can allow it.
- A URL that points to an address inside the server's own network (loopback, private ranges, link-local) is refused so that webhooks cannot be used to reach internal services (Unit, API). Decided.
- A name is required (Unit, API).
- **Add webhook** says "Webhook added" and the new row appears (E2E).
- **Cancel** closes without saving (Unit).
- Behind **Advanced** are the content types it hears about and one extra header. The header's value is not shown again, and must be typed again when the address moves to another server (Unit, API). Decided.

```gherkin
Scenario: Add a build hook
  Given I am Admin and Project settings is open on "Webhooks"
  When I press "Add webhook", enter "Vercel build", choose "Build hook", enter "https://api.vercel.com/v1/integrations/deploy/abc" and keep "Published" and "Unpublished" on
  And I press "Add webhook"
  Then I see "Webhook added"
  And "Vercel build" is listed as a Build hook

Scenario: No event chosen
  Given the "Add webhook" dialog is open
  When I switch off all events and press "Add webhook"
  Then I see "Choose at least one event" and nothing is added

Scenario: Not a web address
  Given the "Add webhook" dialog is open
  When I enter the URL "ftp://example.test/hook"
  Then I see "Use an https address"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin.
- API: `GET` and `POST /api/v1/webhooks`. 400 (URL, events, name), 401, 403, 404, 409 (20 webhooks, or no key for secrets on the server).
- User feedback: button spinner; "Webhook added"; inline field errors; empty state "No webhooks yet. Add one to rebuild a static site when content changes".
- Activity: `webhook.created` ("added the webhook").
- Telemetry and errors: `webhook.created` (kind only; no URL, since a URL can hold a secret). Sentry only for unexpected errors.
- Background work: no for adding; calls are US-R372 and US-R373.
- PR: resotone 10.

### US-R331 - Make and show the secret of a Signed JSON webhook
As a developer, I want the secret of a Signed JSON webhook to be made for me and shown once, so that my receiver can check the signature.
- For kind **Signed JSON** the dialog has no secret field; Resotone makes a random secret when the webhook is added (Unit, API). Decided. The API also takes one of the caller's own.
- After adding, a dialog shows the secret once with **Copy** and the text "You cannot see this again" (E2E).
- The secret is stored so that it cannot be shown again: encrypted with `RESONANS_WEBHOOK_KEY`, since signing needs it (Integration). Decided. Without that key only build hooks can be added.
- The list never shows the secret; the row says "Secret set" (E2E). One from before without a secret says "Not signed".
- A person can make a new secret for a webhook with **New secret**, which shows it once and stops the old one at once (Unit, API). Decided.
- The signature scheme is described in `docs/webhooks.md`, with the header name and the algorithm (Integration). Decided: HMAC-SHA256 over the timestamp and the body.
- Secrets never appear in logs, telemetry or error reports, nor in Activity (Unit, Integration).
- Build hooks have no secret (Unit).

```gherkin
Scenario: Secret shown once
  Given I add a webhook of kind "Signed JSON"
  Then I see its secret with a "Copy" button and "You cannot see this again"
  When I close the dialog and open the webhook again
  Then the secret is not shown and the row says "Secret set"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin.
- API: secret is returned only in the response of `POST /api/v1/webhooks` and `POST /api/v1/webhooks/{id}/secret`. 401, 403, 404, 409 (`not_signed`: another kind).
- User feedback: the secret dialog is modal and the Admin must press **Done**; copy failure says "Select and copy the text".
- Activity: `webhook.created`, `webhook.secret_renewed`.
- Telemetry and errors: `webhook.secret_renewed`. Never the secret.
- Background work: no.
- PR: resotone 10.

### US-R332 - Edit and delete a webhook
As a project Admin, I want to change or delete a webhook, so that I can fix an address or stop calls.
- Each row has a **More** menu with **Edit**, **Disable** or **Enable**, and **Delete**, and where it applies **Retry**, **Send a test**, **Show calls** and **New secret** (Unit). Decided.
- **Edit** opens the Add dialog filled in; the kind cannot be changed after the webhook is created (Unit). Decided.
- **Disable** keeps the webhook but sends no calls; the row shows "Off" (Unit, API). Decided.
- **Delete** asks for confirmation naming the webhook and says that calls stop at once; it removes the webhook (Unit, API).
- Calls already queued for a deleted or disabled webhook are dropped (Integration).
- The Last call of a deleted webhook is gone with it (Integration).
- Editing the URL of a webhook clears its last call until the next one (Integration).

```gherkin
Scenario: Delete a webhook
  Given the webhook "Vercel build" exists
  When I open "More" on its row, choose "Delete" and confirm
  Then "Vercel build" is no longer listed
  And Activity shows that I deleted the webhook

Scenario: Fix the address
  Given "Vercel build" failed because its URL was wrong
  When I choose "Edit", correct the URL and press "Save"
  Then the row shows the new address and "Run now" works
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer or Admin.
- API: `PUT` and `DELETE /api/v1/webhooks/{id}`. 400, 401, 403, 404.
- User feedback: "Webhook saved", "Webhook deleted"; failure keeps the dialog.
- Activity: `webhook.updated`, `webhook.deleted`.
- Telemetry and errors: `webhook.updated`, `webhook.deleted`. Sentry only for unexpected errors.
- Background work: no (queued calls are dropped when the job runs and finds no webhook).
- PR: resotone 10.

### US-R333 - Run a build now and see the last call
As an Admin, a developer or a publisher, I want to start a build by hand and see how the last call went, so that I know the site is rebuilt.
- Each webhook row shows **Last call**: a lamp, the HTTP status and when (for example "200 · 2 hours ago") (Unit, E2E).
- A row never called shows "No calls yet" (Unit, E2E).
- A successful call (2xx) has a green lamp; a failed call has a coral lamp (Unit).
- Build hook rows have **Run now**; Signed JSON rows do not (Unit, API). They have **Send a test**.
- **Run now** sends the plain POST at once and says "Build started" (E2E, Integration).
- **Run now** is allowed for Publisher, Developer and Admin. A Publisher sees of each webhook its name, when it was last called and whether that worked, and nothing else of it: no address, header, secret, error or call (Unit, API, E2E). An API key cannot run a build (API). Decided.
- **Run now** is not bundled with the one-minute window (Integration).
- Pressing **Run now** twice within ten seconds sends one call, also when two people press it (Integration). Decided.
- A failed **Run now** says "<name> answered 502" and the lamp turns coral (Unit, Integration).
- **Show calls** under **More** lists the last 50 calls, kept for 30 days (Unit). Decided: it was there before and stays.
- A call that is not answered in 10 seconds counts as failed (Unit, Integration). Decided.

```gherkin
Scenario: Run now
  Given the Build hook "Vercel build" last answered "200 · 2 hours ago"
  When I press "Run now" on its row
  Then I see "Build started"
  And the Last call shows "200 · just now"

Scenario: Service is down
  Given the build service answers 502
  When I press "Run now"
  Then the Last call shows 502 with a coral lamp
```

**Operations** (rules in `platform-standards.md`)
- Role: project Publisher, Developer or Admin.
- API: `GET /api/v1/webhook-status` for a Publisher, `POST /api/v1/webhooks/{id}/run` (202). 401, 403, 404, 409 (`not_build_hook`, `disabled`), 429 (`too_soon`: another call by hand was sent a moment ago).
- User feedback: button spinner; "Build started"; failure text with the status.
- Activity: `webhook.run` ("started a build").
- Telemetry and errors: `webhook.run`. Sentry only for unexpected errors, not for a failing receiver.
- Background work: yes, calls are sent from the queue in the database.
- PR: resotone 10.

### US-R334 - Handle a failed webhook
As an Admin or developer, I want to see a failed call and retry it, so that the site does not stay out of date unnoticed.
- A failed call (any non-2xx answer, timeout or connection error) writes an Activity row "Build hook <name> failed with <status> after publishing <page>" with a coral alert; a click opens Project settings > Webhooks (Unit, Integration). The row has the status for Developers and Admins, and the pages the call told of, at most 20, with how many there were.
- Activity > Waiting shows "Build hook failed" with service, status, time and **Retry** (Unit, Integration, and E2E with US-R344). **Retry** is also under **More** on the webhook.
- **Retry** sends the last call again, with the same id, and says "Build hook sent again" (Unit, API).
- A successful retry clears the item in Waiting and turns the Last call lamp green (Integration). **Run now**, disabling, deleting and a new address clear it too.
- A retry that fails again adds a new row to the feed, and the item, which is away while the call is tried, is back in Waiting (Integration).
- The Last call lamp is coral until a call succeeds (Unit).
- Nobody is sent an email about a failure (Integration). Decided.
- The Waiting item shows only the most recent failure per webhook, not one per failed call (Integration). A failed test does not wait.

```gherkin
Scenario: Retry a failed build hook
  Given "Vercel build" failed with 502 after publishing "Midnat Havn"
  Then Activity shows "Build hook Vercel build failed with 502 after publishing Midnat Havn"
  When I press "Retry" in Waiting
  Then I see "Build hook sent again"
  And the Waiting item is gone once the service answers 200
```

**Operations** (rules in `platform-standards.md`)
- Role: Publisher and up see the item. Developer and Admin have **Retry**; a Publisher has **Run now** instead (US-R333).
- API: `POST /api/v1/webhooks/{id}/retry` (202). 409 (`nothing_failed`, `disabled`), 429 (`too_soon`), and else as US-R333.
- User feedback: Retry spinner; "Build hook sent again"; the failure stays visible with its status.
- Activity: `webhook.failed`, `webhook.retried`.
- Telemetry and errors: `webhook.retried`. Sentry only if Resotone's own sender fails, never because the receiver answers an error.
- Background work: yes.
- PR: resotone 10, with resotone 11 for Activity.

### US-R335 - Resotone retries a failed call by itself
As an Admin, I want failed calls to be tried again automatically within limits, so that a short outage at the build service does not need me.
- A failed call is tried again a limited number of times with growing waits, then marked failed (Integration). Decided: 8 tries over about half an hour, whatever the status; Retry-After is not read.
- Only the final failure appears in Activity and Waiting; the tries in between do not (Integration). The entry is written on the last try only, and so is what Waiting shows.
- Several calls bundled into one are retried as one call (Integration).
- A manual **Run now** is not retried automatically (Integration). Decided.
- The retry limits are the same for all webhooks and are not set by the project (Unit, API, Integration). Decided.
- The Last call shows the result of the last attempt, how many tries were made, and "trying again" while more are to come (Unit, Integration). Decided.

```gherkin
Scenario: Short outage
  Given the build service answers 503 twice and then 200
  When a page is published
  Then the Last call shows 200
  And Activity shows no failure
```

**Operations** (rules in `platform-standards.md`)
- Role: not user-triggered.
- API: none; the webhook list reports `attempts` in the last call.
- User feedback: the Last call.
- Activity: `webhook.failed` on the final failure only.
- Telemetry and errors: the server's log, with the attempt and the status. Sentry only for unexpected errors.
- Background work: yes, retries live in the queue in the database.
- PR: resotone 10.

### US-R336 - Create an API key
As a project Admin or developer, I want to create a read-only key with a name and an access, so that a site can read content and nothing else.
- Project settings > **API keys** says "Read-only keys for the delivery API" and lists keys with **Name**, **Access**, the masked key (for example `rk_pub_••••3f9a`, `rk_prv_••••81c2`), **Last used** and **Expires** (E2E). The keys for scripts and agents (`rsk_`) follow on the same page under their own heading.
- **New key** opens a dialog asking for **Name**, **Access**: **Published**, or **Drafts and published** (preview), and an optional end date (E2E).
- After **Create** the dialog shows the full key once with **Copy** and "You cannot see this again" (E2E).
- A published key is prefixed `rk_pub_` and a preview key `rk_prv_` (Unit).
- The key is stored only as a hash (SHA-256 of its secret), with its last four characters for the list; Resotone cannot show it again (Integration, API).
- The name is required and unique among the project's delivery keys that are not revoked, whatever the case of its letters (Unit, API).
- A key is read-only: it cannot create, change or delete anything (API).
- A key is bound to one project and cannot read another's content (API).
- Keys have no expiry unless the person sets one; a key with an end date works to the end of that day (Unit, Integration).
- The key never appears in logs, traces, error reports or telemetry, nor in Activity (Unit, Integration).
- The answer to a preview key is never stored by a cache, and every delivery answer varies on the credential and the project (Unit).

```gherkin
Scenario: Create a preview key
  Given I am Admin and Project settings is open on "API keys"
  When I press "New key", enter "Preview" and choose "Drafts and published"
  And I press "Create"
  Then I see a key starting with "rk_prv_" and "You cannot see this again"
  And after I close the dialog the table lists "Preview" with the key masked

Scenario: Name already used
  Given a key named "Preview" exists
  When I create another key named "Preview"
  Then I see "A key with this name already exists"
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer and Admin. Others do not see the keys.
- API: `GET` and `POST /api/v1/api-keys` with the project in `X-Resotone-Project`, `access` in the body; the full key is only in the answer to `POST`. 400, 401, 403, 409 (`name_taken`, or as many keys as a project can hold).
- User feedback: spinner; the key dialog is modal; copy failure says "Select and copy the text"; empty state "No keys yet. Create one so your site can read content".
- Activity: `apikey.created` ("created the API key").
- Telemetry and errors: `apikey.created` (access only). Never the key.
- Background work: no.
- PR: resotone 10 (screen), resotone 1 (keys move to the project).

### US-R337 - Revoke an API key
As a project Admin or developer, I want to revoke a key, so that a leaked or unused key stops working.
- **Revoke** on a row opens a confirmation that names the key and says the sites using it will stop getting content (E2E).
- After confirming, the key stops working at once; the next delivery call with it gets 401 (API, E2E).
- The row disappears (E2E).
- A revoked key cannot be brought back; a new key is created instead (API).
- Revoking is written to Activity (Integration). The server's log names who revoked which key (API).
- Only a Developer or Admin of the project may revoke (API).

```gherkin
Scenario: Revoke
  Given the key "Preview" is in use by a site
  When I press "Revoke" on its row and confirm
  Then "Preview" is no longer active
  And a delivery call with that key gets 401
```

**Operations** (rules in `platform-standards.md`)
- Role: project Developer and Admin.
- API: `DELETE /api/v1/api-keys/{id}` with the project in `X-Resotone-Project`. 400, 401, 403, 404. Delivery calls with the key then get 401.
- User feedback: confirmation dialog; "Key revoked"; failure says why.
- Activity: `apikey.revoked`.
- Telemetry and errors: `apikey.revoked` (access only). Sentry only for unexpected errors.
- Background work: no (no key is cached; see US-R366).
- PR: resotone 10.

---

## Epic 17: Activity and usage

### US-R340 - Read what happened in the project
As a project member, I want a feed of what changed and who did it, so that I know the state of the project.
- Menu bar > **Activity** (and ⌘K > Activity) opens the overlay on **What happened** (E2E).
- The header shows "Activity", the project's name, the domain of its first preview address, and **Open site**, which opens the front page of that address in a new tab. Without a preview address there is neither (Unit). Decided.
- Events are grouped by day, newest first. Each shows who (initials), what, the thing in bold, the page's status lamp when the row is about the page, and the time on the clock of the project's time zone, or of one's own when the project has none (E2E, Unit).
- Event texts: "published", "changed the hero on", "commented on", "uploaded 4 images to", "added the field genre to", "added 2 entries to the list", "invited", "created the API key", "added the webhook", "changed the role of ... to". Every action the server writes has a sentence in English and in Danish (Unit).
- A failed webhook shows with a coral alert instead of initials (Unit).
- Nothing matching shows "Nothing here" (Unit).
- Every role in the project can read Activity, and a row follows its page: whoever may not open the page a row is about does not get the row, in the feed, the filters and the counts (API). Decided: pages, comments, media, components, lists, tags and the settings everyone may read are for every role; API keys and webhooks are for Developers and Admins; members, roles, export and duplicate are for Admins. A Publisher sees that a webhook was run or failed, and not its status number.
- The feed shows events of this project only (API, RLS).
- One person's saves of a page in a row are one row with a number, and so are files uploaded within ten minutes of each other (Unit, Integration, API). Two such rows can meet where one page of the feed ends.
- A row has what is needed to open it: whether the thing still exists, a page's title and status today, and the technical name of a component, a list or a tag (API). Somebody who is no longer a member has no name (API).
- An API key cannot read the feed or the summary (API). Decided: they name people.
- Rows are kept 90 days (Integration, US-R341).
- Members and roles in Project settings tells admins that Activity shows who did what, with a link to its rows about people (Unit).

```gherkin
Scenario: See a publish
  Given Agnes Hedegaard published "Midnat Havn" a minute ago
  When I open Activity
  Then the top row under "Today" reads "Agnes Hedegaard published Midnat Havn" with a green lamp and the time, such as "14:12"

Scenario: Failed webhook
  Given the build hook "Vercel build" failed with 502
  Then the feed shows a coral alert row "Build hook Vercel build failed with 502"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer.
- API: `GET /api/v1/activity?cursor=&member=&kind=&scope=`, for the project of the request. 400 (bad filter or cursor), 401, 403 (an API key), 422 (`unknown_member`).
- User feedback: skeleton rows while loading; "Nothing here" empty state; failure says "Could not load activity" with **Try again**.
- Activity: none (reading is not audited).
- Telemetry and errors: `activity.opened`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 11.

### US-R341 - Every change writes an audit entry; entries expire after 90 days
As a project Admin, I want every change to be recorded once and only once, so that Activity can be trusted.
- Each change in the product writes one audit entry in the same transaction as the change, with project, actor, action, target (type, id and a label), and time (Integration). An entry belongs to the project, or to the organisation. What the organisation has about a project, such as its deletion, stays when the project is purged, for the same 90 days.
- Covered actions are pages (save, publish, unpublish, schedule, delete, restore), comments, media, components, lists, tags, global settings, webhooks, API keys, members and roles, invitations, project settings, export, duplicate, import (Integration). The other batches name their own `domain.action` entries and this batch writes the ones listed in its Operations blocks. Built for all of them but the import, which comes with M13. A test has every writing route with its actions, or the reason why it has none, and fails for a route it does not know. Another one makes each change, as a person and with an API key where one may be used, and demands exactly the entries of that change, and none when it is refused. What the server and the operator do by themselves is covered in the same way.
- An entry holds no field values, no secrets and no personal data beyond the actor's id and a label; labels are text at that moment (Unit, Integration). Decided: a person is only an id, and is named when the feed is read, so nothing about them stays when they are erased. A file has no label, because its name can say too much. The label of anything else is kept until the entry goes.
- A rolled-back change writes no entry (Integration).
- An action done by a system (scheduled publish, import, retry) names the system as actor, and for scheduled publish the person who scheduled it (Integration). Decided: a planned publish shows the person who planned it and "by schedule", a change made with an API key shows the person who made the key and "with an API key", and a webhook that failed shows no person.
- Entries older than 90 days are deleted by the server, which looks once an hour; the period is an installation setting, `RESONANS_ACTIVITY_RETENTION_DAYS`, and `0` keeps every entry (Unit, Integration). It does not depend on what the bin keeps.
- Entries cannot be changed or deleted through the API (API).
- Failed attempts (403, 422) are not written (Integration).
- After the upgrade the feed has the publishes of the last 90 days (Integration).
- A project export and a copy of a project hold no entries; purging a project or an organisation removes its entries (Integration).

```gherkin
Scenario: Entry in the same transaction
  Given I rename a tag
  When the rename is saved
  Then exactly one "tag.renamed" entry exists with me as actor

Scenario: Old entries expire
  Given an entry is 91 days old
  When the nightly clean-up has run
  Then the entry is gone and a 10-day-old entry is still there
```

**Operations** (rules in `platform-standards.md`)
- Role: not user-triggered.
- API: none to write; read through US-R340.
- User feedback: none.
- Activity: this story is the audit table itself.
- Telemetry and errors: `activity_expired` (count) and `activity_expire_failed`. A change has its own log line already. An entry that cannot be written fails the whole change.
- Background work: yes, an hourly clean-up, in small batches, by one server at a time.
- PR: resotone 11.

### US-R342 - Filter the activity
As a project member, I want to filter the feed, so that I only see what I care about.
- Tabs **Everyone**, **Mine**, **Mentions** (E2E).
- A member menu with **All members** or one member, in **Everyone** only (Unit).
- A kind menu: All kinds, Pages, Comments, Media, Components and lists, Webhooks, People and roles, Settings and keys. It has only the kinds the role may see (E2E, Unit).
- Filters combine; the result is fetched by the server so older pages respect them (API). A kind the role may not see gives an empty list, not an error.
- The member menu has the members everyone in the project can mention, by name only (API).
- **Mentions** shows only comments that mention me, and has no menus (E2E, with US-R128).
- No match shows "Nothing here" (E2E).
- The choice is kept while the overlay is open, also from one tab to another, and reset when it is closed (Unit). Decided.

```gherkin
Scenario: Only webhooks
  Given the feed has page and webhook events
  When I choose the kind "Webhooks"
  Then I see only webhook events

Scenario: Mine
  Given Agnes published a page and I commented on another
  When I open the tab "Mine"
  Then I see only my comment
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer.
- API: the query parameters of US-R340, and `GET /api/v1/members` for the menu. 400 for an unknown kind, 422 for somebody who is not a member.
- User feedback: the feed shows a spinner while filtering; "Nothing here" when empty.
- Activity: none.
- Telemetry and errors: `activity.filtered` (filter kind, no member). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 11.

### US-R343 - Open what an activity row is about
As a project member, I want a click on a row to take me to the thing, so that I can look at it.
- A page event, a planned publish too, opens the page in the editor with **History** in the right panel, at the version the page had after that change: it is marked and in view, however far back it is (E2E, Unit). Decided.
- A comment event opens the page with **Comments** at that comment (Unit). When the comment is deleted it opens the page as for a page event.
- A media event opens Media on the file or the folder; a change of a component or one of its fields opens Components there; a list change opens Lists on that list (Unit).
- A webhook, API key or settings event opens Project settings on that section; a member, a role or an invitation to the project opens Members and roles (Unit).
- A row whose thing no longer exists is text and no link, and stays in the feed (Unit, API). Decided.
- A row for something the role may not open is text and no link (Unit, API). Decided.
- A folder of pages has no place of its own, so its row is text (Unit).

```gherkin
Scenario: Open a publish
  Given the feed shows "Agnes Hedegaard published Midnat Havn"
  When I click the row
  Then the editor opens "Midnat Havn" with History showing, at the version that was published

Scenario: Deleted page
  Given the page "Old news" was deleted for good
  Then its row is text, and there is nothing to click
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer (the target enforces its own role).
- API: the row carries the target's type and id and whether it `exists`; the target's own GET returns 404 or 403.
- User feedback: navigation is immediate; Back returns to Activity.
- Activity: none.
- Telemetry and errors: `activity.row_opened` (target type). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 11.

### US-R344 - Act on what is waiting
As a project member, I want a list of what needs someone now, so that open work gets done.
- The right column **Waiting** lists: "Build hook failed" (coral, with service, status, time) with **Retry**, or **Run now** for a Publisher, who sees no status; "<n> page(s) have unpublished changes" with **Review changes**; "<n> page(s) scheduled" with **Open**; "<n> comment(s) for you" with **Reply**; "<n> page(s) to review" and "<n> page(s) sent back to you", which open the page (US-R167) (E2E).
- **Retry** works as in US-R334 (E2E).
- With one page, **Review changes** and **Open** open it. With several they open the first of them, and the page tree shows only those pages: its menu **Review** has **Unpublished changes** and **Scheduled** (E2E, Unit). Decided.
- **Reply** opens the page with Comments at the comment that has waited longest (E2E). A comment is "for you" when it mentions you, until you have replied or it is resolved (US-R128).
- Items only show for people who may act on them (API). Decided: **Retry** for Developer and Admin, **Run now** for Publisher, pages with unpublished changes and scheduled pages for Editor and above. A page that is both changed and scheduled is in both.
- Nothing waiting shows "Nothing waiting" (Unit).
- The numbers update when the overlay is opened and when an item is dealt with (E2E).

```gherkin
Scenario: Nothing waiting
  Given no webhook failed, no page has unpublished changes and nothing is scheduled
  When I open Activity
  Then Waiting says "Nothing waiting"

Scenario: Review a changed page
  Given one page has unpublished changes
  When I press "Review changes" in Waiting
  Then that page opens in the editor
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer sees; actions need their own role.
- API: `GET /api/v1/activity/waiting`, for the project of the request; with `comments`, `reviews`, `sentBack`, `builds`, `changed` and `scheduled`. The page tree has the same pages with `status=changed` and `status=scheduled`. 401, 403.
- User feedback: skeleton while loading; "Nothing waiting" empty state; failure shows a short error in the column only.
- Activity: none.
- Telemetry and errors: `activity.waiting.action` (kind). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 11.

### US-R345 - See publishing over time and the project's counts
As a project member, I want a short picture of how active the project is, so that I can see its pulse.
- **Published** shows the number of publishes in 4 weeks, the change against the 4 weeks before, and a bar chart per day with today in gold (Unit).
- Hovering a bar shows the day and its number (Unit).
- **This project** shows Documents, Media, Components, Lists and Members with their counts (Unit).
- A click on a count opens that place: Documents opens Content, Media opens Media, Components opens Components, Lists opens Lists, Members opens Project settings on Members and roles. Members is text for whoever may not open that page (Unit). Decided.
- With no publishes it says "No publishes yet" in place of the chart (Unit).
- The comparison is a number, such as "6 more than the 4 weeks before". Without an earlier period there is none (Unit). The API answers no number for the 4 weeks before when the installation keeps entries for fewer than 8 weeks (Unit).
- Counts only include things the person may see (API). Decided: each is what its own place shows, which is the same for every role; global settings are not documents.
- The numbers come from the same data as the audit table and the project, not from a separate counter that can drift (Integration).
- A day is the day in the project's time zone, and in UTC when it has none (Unit, Integration). Decided.

```gherkin
Scenario: Counts open their place
  Given Activity is open
  When I click "Members" under "This project"
  Then Project settings opens on "Members and roles"

Scenario: New project
  Given the project has no publishes
  Then the Published chart says "No publishes yet"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer.
- API: `GET /api/v1/activity/summary`, for the project of the request. 401, 403 (an API key).
- User feedback: skeleton for the chart and tiles; failure shows the card with "Could not load".
- Activity: none.
- Telemetry and errors: `activity.summary.viewed`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 11.

### US-R346 - Load older activity and export it
As a project member, I want to read further back and keep a file, so that I can check what happened earlier.
- **Load older** adds the week before the oldest week shown (Unit). In the API a week with nothing is skipped, and a week with more than 500 entries goes on in the next page with nothing lost or shown twice (Unit, Integration).
- With nothing older the button is gone and the feed says "That is all we keep", or "That is everything" on an installation that keeps every row. Under the feed stands for how many days rows are kept (Unit).
- **Export** downloads `activity.csv` (E2E).
- The export follows the member, the kind and the tab, **Everyone** or **Mine**, and has every row that is kept, not only the loaded ones (decided 2026-12-31) (API). **Mentions** is a list of comments and has no Export (Unit).
- Export is for an Admin of the project only, and an API key is refused (decided 2026-12-31) (API). Studio shows the button to nobody else, and the organisation's **What happened** has none (Unit).
- The columns are `time`, `person`, `action`, `type`, `name` and `status`. The time is ISO 8601 with the offset of the project's time zone. The person is called as in the feed, "Someone" after they left, with "(with an API key)" or "(by schedule)" when it was not by hand; there is no email address. The action is its name in the list, such as `document.published`. The status is a page's today, and what a failed webhook was answered. Rows that the feed shows as one, such as saves in a row, are a line each. The file is in English in every language, and holds nothing the feed does not show an Admin (decided 2026-12-31) (Unit).
- Cells that start with =, +, - or @, a tab or a carriage return are escaped so a spreadsheet does not run them (Unit).
- A big export is sent as it is read, without a job and without a limit: every row once, also when rows are written meanwhile, and one that fails on the way is a failed download and never half a file (decided 2026-12-31) (Integration, API).

```gherkin
Scenario: Load older
  Given the feed shows the last 7 days
  When I press "Load older"
  Then the 7 days before are added below

Scenario: Export respects the filter
  Given I filtered the kind "Webhooks"
  When I press "Export"
  Then "activity.csv" holds only webhook events
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer to load older; Admin to export.
- API: cursor paging on `GET /api/v1/activity`, whose answer has the number of days kept; `GET /api/v1/activity.csv` with the same `scope`, `kind` and `member`. 401, 403.
- User feedback: button spinner; the browser's download; "Export failed" with the reason; nothing older shows the limit text.
- Activity: `activity.exported`, for Admins, written before the file is sent.
- Telemetry and errors: `activity.exported` (row count bucket). Sentry only for unexpected errors.
- Background work: no (stream).
- PR: resotone 11.

### US-R347 - See the project's usage
As a project Admin, I want to see what the project uses on this installation, so that I know whether it grows.
- Activity has the tabs **What happened** and **Usage** for an Admin of the project. Everybody else sees no tabs, and the API refuses them and every API key (decided 2026-12-31) (API, Unit).
- **Usage** shows "<month> so far" and a period menu: **This month**, **Last month**, **Last 12 months** (E2E).
- Three tiles: **API requests**, **Delivery traffic**, **Media storage**, each with the figure (E2E), and the change against the period before, for example "+12% vs November" (Unit). A month that has begun is compared with the same number of days of the month before. With nothing before it there is no percentage (decided 2026-12-31) (Unit).
- A click on a tile shows its figure per day (per month for 12 months) in the chart, storage too (E2E), today in gold. A bar shows its value on hover and on focus (Unit).
- The period menu changes the figures and the chart (decided 2026-12-31) (E2E).
- **Export** downloads `usage.csv` for the chosen period (Unit, API).
- Text on the page: "Counted by this installation.", and what traffic does not cover. It says nothing about limits, because there is no such setting (Unit, see US-R386).
- API requests are the delivery calls that were answered, with content or with "nothing new" (304). A call that is refused or fails is not counted, and neither is a call with a preview key (decided 2026-12-31) (Unit).
- Traffic is the bytes Resotone itself sends for those calls and for the media files it serves itself, Studio's own pictures included. Files that a CDN or the storage serves are not in it, and the page says so (decided 2026-12-31) (Unit).
- Storage is the bytes in Media at the end of the day, without the bin. Today's is as of now, and a day without a call has it too (decided 2026-12-31) (Unit, Integration).
- A day is the project's own day, UTC without a time zone (decided 2026-12-31) (Unit, Integration).
- Counters are written without slowing delivery calls: a call adds to numbers in memory, and asks nothing of the database (Unit). They are written every 30 seconds and when the server stops, several server processes add up, and a write that fails is kept and tried again (Unit, Integration).
- With no data yet, tiles show 0 and the chart is empty (Unit). A day before the counting began is not shown as 0: the page says from which day it was counted (Unit).
- Usage is kept for 25 months. It goes with the project, and is not in an export or a copy of it (decided 2026-12-31) (Integration).

```gherkin
Scenario: Pick a tile
  Given I am Admin and Usage is open
  When I click the tile "Media storage"
  Then the chart shows media storage per day with today in gold

Scenario: Change period
  Given Usage shows "December 2026 so far"
  When I choose "Last month"
  Then the tiles show November's figures compared with October
```

**Operations** (rules in `platform-standards.md`)
- Role: Admin.
- API: `GET /api/v1/usage?period=` and `GET /api/v1/usage.csv?period=`, for the project of the request. 400 (unknown period), 401, 403.
- User feedback: tiles and chart skeletons; empty zero state; failure shows "Could not load usage" with "Try again".
- Activity: none.
- Telemetry and errors: `usage.viewed`, `usage.exported`. Sentry only for unexpected errors.
- Background work: yes. Each server process counts in memory and adds what it counted to the day's row every 30 seconds; a crash loses at most those. Once an hour the server writes what each project stores and removes days older than 25 months.
- PR: resotone 11.

### US-R348 - See what happened in the organisation
As an owner or admin of an organisation, I want to see what happened to its projects and its people, so that I can follow what others did.
- The organisation's members page has a tab **What happened** next to **Members**; the menu bar stays as it is (E2E).
- Owners and admins of the organisation see the tab. A member has no tab, and the API refuses them (API, E2E).
- Rows are grouped by day, newest first. A row has the person's initials, a sentence with the thing it is about in bold, and the time (E2E). The days follow the clock of the person who reads, because an organisation has no time zone (Unit). A project's row opens the project when it is there and the reader can open it (Unit).
- The list can be filtered by member, and by kind: **Projects**, **People and invitations**, **Organisation** (E2E, API).
- **Load older** adds a week (Unit, API).
- Under the list: "Kept for 90 days on this installation. What happens inside a project is in its own Activity" (E2E). The number is the installation's own (US-R341).
- Somebody who was invited is "someone", never an email address (Integration, API). An invitation's row has the role it gives, and its answer has who made it, while they are a member; a changed role has the one before (Unit, Integration). Somebody who declined is "Someone" with "?" in a dashed circle, also when they were signed in (Integration, E2E).
- A project that was deleted, removed for good or moved away is still in the list, with the name it had (Integration).
- The rows, days and filters are the same parts as in the project's feed (US-R340, US-R342).

```gherkin
Scenario: See who deleted a project
  Given I own "Musikskolen Gasolin'" and an admin deleted the project "Kobber Natbus" today
  When I open the organisation's members page and choose "What happened"
  Then the first row under today says that the admin deleted "Kobber Natbus"

Scenario: Somebody declined
  Given somebody declined an invitation to "Musikskolen Gasolin'"
  When I open "What happened"
  Then a row says "Someone declined an invitation" and shows no email address

Scenario: A member has no tab
  Given I am a member of "Musikskolen Gasolin'" and neither owner nor admin
  When I open the organisation's members page
  Then there is no tab "What happened"
```

**Operations** (rules in `platform-standards.md`)
- Role: owner or admin of the organisation.
- API: `GET /api/v1/organisations/{orgId}/activity` with the filters, a cursor and the reader's `timeZone`. 400 (unknown kind or time zone, bad cursor), 401, 403, 404, 422 (`unknown_member`).
- User feedback: skeleton rows; empty state; failure shows "Could not load activity" with **Try again**.
- Activity: none (reading is not audited).
- Telemetry and errors: Sentry only for unexpected errors.
- Background work: no; the clean-up is US-R341's.
- PR: resotone 11.

---

## Epic 18: Import from Storyblok

### US-R350 - Start an import
As a developer, I want to open the import from where I am, so that I can bring a Storyblok space over.
- The window "Import from Storyblok" opens from: ⌘K > **Import from Storyblok**, Getting started > **Moving from Storyblok** > **Import from Storyblok**, New project dialog > **Import a space**, and Project settings > Import, export and danger zone > **Import** (E2E).
- It opens on step 1 with the four steps shown at the top: **Connect**, **Review**, **Choose**, **Import** (E2E).
- **Cancel**, the close box, or a click outside closes it; nothing is imported (E2E).
- Closing in steps 1 to 3 loses the typed values and the read space (E2E).
- The redesign names "+ New" as an entry point (E2E). [CLARIFY: the prototype has none; add one or leave it out?]
- A person may start an import only if they may create projects in the organisation (new project) or are Admin of the target project (API).
- Only one import per project runs at a time (API).

```gherkin
Scenario: Open from the command palette
  Given I am signed in as a project Admin
  When I press ⌘K and choose "Import from Storyblok"
  Then the window "Import from Storyblok" opens on "Connect"

Scenario: Close without importing
  Given the import window is open on "Review"
  When I press "Cancel"
  Then the window closes and nothing was imported
```

**Operations** (rules in `platform-standards.md`)
- Role: project Admin for an existing project; the right to create projects for a new one.
- API: `POST /api/v1/imports` creates an import session in the state "connect". 401, 403, 409 (another import is running).
- User feedback: the window opens at once; failure to create the session shows an error in the window.
- Activity: none until the import starts (US-R356).
- Telemetry and errors: `import.opened` (entry point). Sentry only for unexpected errors.
- Background work: no at this step.
- PR: resotone 13.

### US-R351 - Connect with an access token
As a developer, I want to read the space with a token, so that I do not have to export files.
- Step **Connect**, tab **From the Storyblok API**, has **Region** (EU, US, Canada, Australia, China), **Space id** and **Access token**, with the text "Used once for this import and never stored. A read-only token is enough" (E2E).
- **Read space** reads the space from the region's Storyblok address and opens step 2 (E2E, Integration).
- A wrong token, a wrong region or an unknown space shows which one it is and stays on step 1 (Integration, E2E). [CLARIFY: Storyblok may not distinguish a wrong token from a wrong region; the text then names both.]
- Storyblok rate limits or being down says so and offers **Try again**; the reading waits and respects its limits (Integration, E2E).
- The token is sent over TLS to Storyblok only, held in memory for the import, and never written to the database, logs, telemetry, error reports or Activity (Unit, Integration).
- The token is removed from the session as soon as the data is read or the window is closed (Integration). [CLARIFY: a token that is used again later during asset copying (US-R356); the use case says used once, but asset URLs may need it.]
- Required fields are checked before the call (Unit).
- The Space id must be numeric (Unit).

```gherkin
Scenario: Read a space
  Given I have a read-only token for space 123456 in the EU region
  When I choose "EU", enter "123456" and the token and press "Read space"
  Then step "Review" opens

Scenario: Wrong token
  Given the token is not valid for the space
  When I press "Read space"
  Then I see that the token or region was not accepted and I stay on "Connect"
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `POST /api/v1/imports/{id}/source` with region, space and token (token in the body, never in the URL). 401, 403, 422 (missing field), 502 (Storyblok failed), 429 (Storyblok limit).
- User feedback: button spinner "Reading the space"; step 2 on success; inline errors.
- Activity: none.
- Telemetry and errors: `import.source.read` (kind "api", counts of items, no ids of the space). Never the token. Sentry only for unexpected errors, not for a refused token.
- Background work: the read may run as a job if the space is large; the window shows progress (Integration). [CLARIFY: sync or job.]
- PR: resotone 13.

### US-R352 - Connect with exported files
As a developer, I want to import from files I pulled with the Storyblok CLI, so that I need no token.
- Tab **From exported files** has a drop zone for the folder with the output of `storyblok components pull`, `stories pull` and `datasources pull` (E2E).
- Studio reads `components.json`, the stories, the datasources and the languages and shows what it found (E2E, Integration).
- **Read space** opens step 2 (E2E).
- Missing or malformed files are listed by name ("components.json is missing", "stories/12.json is not valid JSON") and the person stays on step 1 (Unit, E2E).
- Reading is done in the browser or on the server, but files are not kept after the import (Integration). [CLARIFY: upload limits and whether reading happens in the browser.]
- A folder with several spaces' data, or an empty folder, is refused with an explanation (Unit).
- Assets are fetched from their URLs during the import, so they must still be reachable; unreachable assets are listed in the report (Integration).
- The file size is limited and an over-large folder is refused with the limit (API). [CLARIFY: limit.]

```gherkin
Scenario: Drop a folder
  Given I pulled components, stories and datasources into a folder
  When I drop the folder on the zone and press "Read space"
  Then step "Review" opens

Scenario: A file is missing
  Given the folder has no components.json
  When I drop it on the zone
  Then I see "components.json is missing" and I stay on "Connect"
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `POST /api/v1/imports/{id}/files` (multipart or a set of JSON documents). 401, 403, 413 (too large), 422 (missing or bad files).
- User feedback: drop zone progress; lists of problems; success moves to Review.
- Activity: none.
- Telemetry and errors: `import.source.read` (kind "files", counts). No file contents. Sentry only for unexpected errors.
- Background work: as US-R351.
- PR: resotone 13.

### US-R353 - Review how the space maps
As a developer, I want to see what will happen before anything is written, so that I can decide whether to go on.
- Step **Review** says "Found in the space. Nothing is imported yet" with tiles for Components, Stories, Assets, Datasources and Languages and their counts (E2E).
- "How components become Resotone" shows a table of Storyblok kind, what it becomes and how many (E2E): content type (root) becomes Content type; nestable becomes Nestable component; a root type used by one story only and named `config` becomes Global settings, General tab; datasources become Lists; a field with `translatable` becomes a Translated field.
- Universal components become Universal; `multilink` becomes Link; `asset` becomes Asset; `option` becomes Option (Unit). [CLARIFY: these are not in the mapping table; assumed from the field names.]
- "Worth a look" lists: unused components (left out unless ticked in step 3); components that only hold a list of another component (become a Components field with an allow-list); field types with no match, for example table (imported as a Components field of rows, so nothing is lost) (E2E).
- Nothing is written to the project in this step (Integration).
- **Back** goes to step 1 and keeps the read space; **Next** goes to step 3 (E2E).
- The review is computed by the same code as the import so that what it shows is what happens (Unit, Integration).
- Mixed naming, "magic" text values that should be options and text fields holding URLs are not flagged (E2E). [CLARIFY: the redesign lists them as drift; should the importer suggest fixes?]

```gherkin
Scenario: Config story becomes Global settings
  Given the space has a root component "config" used by one story
  Then the table shows "config" becoming "Global settings, General tab"

Scenario: Table field
  Given a component has a field of type "table"
  Then "Worth a look" says it is imported as a Components field of rows

Scenario: Go back
  Given I am on "Review"
  When I press "Back"
  Then I am on "Connect" and nothing has been imported
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `GET /api/v1/imports/{id}/review`. 401, 403, 404, 409 (no source read yet).
- User feedback: skeleton while computing; counts and tables when ready.
- Activity: none.
- Telemetry and errors: `import.reviewed` (counts per mapping kind). Sentry only for unexpected errors.
- Background work: no (computed when the source is read).
- PR: resotone 13.

### US-R354 - Choose the target and the options
As a developer, I want to choose where to import and what to bring, so that the import does what I intend.
- Step **Choose** has **Into**: "A new project in <organisation>" or "The project <name>, adding to what is there" (E2E).
- **Bring** has Components, Stories as documents, Folders, Lists, all on (E2E).
- **Assets** offers "Copy into Media (<n> files)" or "Keep pointing at Storyblok's URLs", with the text "Copying is slower but leaves nothing behind at Storyblok" (E2E).
- **Stories** offers "Published version, as drafts in Resotone" (default), "Published version, published in Resotone", and "Latest draft, as drafts", with the text "As drafts lets you look everything over before the site changes" (E2E).
- **Unused components**: **Bring them anyway** (E2E).
- Choosing "Published in Resotone" asks for confirmation that the site will change (E2E). [CLARIFY: confirmation not in the use case; suggested.]
- Switching off Components while Stories are on is refused or warns that stories without their components cannot be imported (Unit, E2E). [CLARIFY: dependency between options.]
- "Keep pointing at Storyblok's URLs" shows a warning that the site then depends on Storyblok (E2E). [CLARIFY: how such assets show in Media (use case: not stated).]
- A new project asks for a name; an existing project must be one the person is Admin of (API).
- **Back** goes to Review; **Start import** starts it (E2E).

```gherkin
Scenario: Import as drafts into a new project
  Given I am on "Choose"
  When I pick "A new project in Musikskolen Gasolin'" and keep "Published version, as drafts in Resotone"
  And I press "Start import"
  Then the import starts

Scenario: Publish directly
  Given I choose "Published version, published in Resotone"
  When I press "Start import"
  Then I am asked to confirm that the site will change
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `PUT /api/v1/imports/{id}/options`, then `POST /api/v1/imports/{id}/start` (202). 401, 403, 409 (running), 422 (inconsistent options).
- User feedback: Start import shows a spinner until the job is accepted; option errors inline.
- Activity: none until started.
- Telemetry and errors: `import.options.chosen` (booleans and choice names). Sentry only for unexpected errors.
- Background work: yes, the start enqueues the import job.
- PR: resotone 13.

### US-R355 - Name clashes when importing into an existing project
As a developer, I want to know what happens when the project already has what the space has, so that I do not overwrite work.
- Before the import starts, the Choose step compares the space with the target project and lists clashes: components with the same name, lists with the same name, documents with the same slug (E2E, Integration). [CLARIFY: not designed (gap). The behaviour below is a proposal.]
- For each clash the person chooses **Skip**, **Rename the imported one** (adds a suffix) or, for components only, **Stop** (E2E). [CLARIFY: options; overwrite is not offered because it destroys data.]
- By default nothing is overwritten (Unit, Integration).
- Folders and documents with the same slug get a suffix when **Rename** is chosen and are skipped when **Skip** is chosen (Integration).
- The number of clashes and the chosen handling appear in the summary (E2E).
- Imported components with the same name but different fields are never merged into the existing one (Integration).
- Languages of the space that the project lacks are listed, and the person chooses to add them or to leave them out (E2E). [CLARIFY]

```gherkin
Scenario: Same component name
  Given the project already has a component "hero"
  And the space has a component "hero"
  When I choose "A project: Kobber Natbus" on the Choose step
  Then I see "hero: already exists"
  And I can choose "Skip" or "Rename the imported one"
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `GET /api/v1/imports/{id}/clashes`; options carry the chosen handling. 401, 403, 404, 422.
- User feedback: list of clashes with choices; none shows "Nothing clashes".
- Activity: none.
- Telemetry and errors: `import.clashes.found` (counts). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 13.

### US-R356 - Run the import and read the summary
As a developer, I want the import to run in the background and end with a clear summary, so that I know what I got.
- Step **Import** shows a progress bar and "You can close this window while it runs" (E2E).
- The import runs as a background job and goes on when the window is closed (Integration, E2E).
- When the person has closed the window, Activity gets an entry "import finished" and a notice when they next look (Integration, E2E). [CLARIFY: use case says "Activity or a notice"; which?]
- On success the window shows "Done in <time>" with a green lamp (E2E).
- The summary shows: Components (created, skipped as unused), Global settings (from config), Documents (drafts in folders), Media (files copied, size) and Languages (E2E).
- Stories imported as drafts get the Draft lamp; stories imported as published get the Published lamp (Integration).
- A warning lists broken links ("2 links point at stories that did not exist") with **See which** (E2E).
- **Download report** saves the report (E2E, US-R359).
- **Open the project** opens the project in the editor on its home page (E2E).
- The Storyblok space is never changed (Integration).
- Re-running with the same input is safe: nothing is imported twice; clashes follow US-R355 (Integration).
- The import writes to the project in one place per kind so it can be seen in Activity as a single entry, not one per document (Integration).

```gherkin
Scenario: Import finishes
  Given I started an import into a new project
  When the import has finished
  Then I see "Done in 42 s" with a green lamp
  And the summary lists Components, Global settings, Documents, Media and Languages

Scenario: Close the window while it runs
  Given the import is running
  When I close the window
  Then the import goes on
  And Activity later shows that the import finished

Scenario: Broken links
  Given 2 links point at stories that did not exist
  Then I see "2 links point at stories that did not exist" and "See which"
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `GET /api/v1/imports/{id}` (state, counts, progress), `GET /api/v1/imports/{id}/report`. 401, 403, 404.
- User feedback: progress bar with the part being worked on; success summary; empty parts show "Nothing to import".
- Activity: `import.started`, `import.finished`, `import.failed`.
- Telemetry and errors: `import.started`, `import.finished`, `import.failed` (counts and duration; no content, no ids from Storyblok). Sentry for failed jobs.
- Background work: yes, a job with progress and resume.
- PR: resotone 13.

### US-R357 - An import fails half way
As a developer, I want a failed import to tell me what was done and let me go on, so that I do not start from nothing.
- When the job fails, the window shows "The import stopped" with what was imported and what was not (E2E). [CLARIFY: not designed (gap); the use case only says assumed.]
- **Try again** continues from where it stopped and does not create anything twice (Integration).
- Into a new project, **Start over** removes what the import made and returns to step 3 (E2E). [CLARIFY: or keep the project and let the person delete it.]
- Into an existing project, what was added is kept and listed; there is no automatic rollback (E2E). [CLARIFY: roll back or not.]
- Causes are named in plain text: Storyblok unreachable, asset unreachable, storage full, a document that cannot be saved (E2E).
- Individual assets that cannot be fetched do not stop the import; they are listed in the report as skipped and the document keeps its link (Integration). [CLARIFY]
- A document that cannot be imported is listed with the reason and the rest goes on (Integration). [CLARIFY: fail the whole import or skip the document.]
- A stuck job (no progress for a long time) is marked failed (Integration). [CLARIFY: limit.]

```gherkin
Scenario: Storyblok goes down in the middle
  Given the import was copying assets and Storyblok stopped answering
  Then I see "The import stopped" and how many assets were copied
  When I press "Try again" after Storyblok is back
  Then the import continues and does not copy the first assets again
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `POST /api/v1/imports/{id}/resume`, `POST /api/v1/imports/{id}/abandon`. 401, 403, 404, 409 (not failed).
- User feedback: stop message with counts; **Try again** spinner.
- Activity: `import.failed`, `import.resumed`.
- Telemetry and errors: `import.failed` (step, error class). Sentry for failures that are not "Storyblok unreachable".
- Background work: yes, resumable job.
- PR: resotone 13.

### US-R358 - Import a space with problems
As a developer, I want nothing lost silently when a space has drift, so that the new project is cleaner than the source and I can trust it.
- Review flags unused components, wrapper components that only hold a list, unmatched field types and (after reading) links to missing stories (E2E, US-R353).
- Choose lets the person leave unused components out, which is the default, or bring them anyway (E2E, US-R354).
- The summary lists what was skipped and what is broken (E2E, US-R356).
- Unused components are by definition used by no story, so skipping them changes no story (Integration).
- Stories with a missing language are imported in the languages that exist (Integration).
- Nothing is dropped without a line in the report (Integration).
- Fixes of other drift (magic text values, naming, URL in text fields) are not offered (E2E). [CLARIFY: see US-R353.]

```gherkin
Scenario: Unused component
  Given the space has the component "old-banner" that no story uses
  When I import without "Bring them anyway"
  Then "old-banner" is not created
  And the summary says "1 unused component skipped"
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: part of review and report calls (US-R353, US-R359).
- User feedback: warnings are shown as lists with counts, never hidden.
- Activity: part of `import.finished`.
- Telemetry and errors: `import.drift` (counts per kind). Sentry only for unexpected errors.
- Background work: yes, part of the import job.
- PR: resotone 13.

### US-R359 - See which links are broken and download the report
As a developer, I want the details behind the summary, so that I can fix what is broken.
- **See which** lists each broken link: the document it is in, the field, and the story id it pointed to (E2E). [CLARIFY: a toast in the prototype.]
- **Download report** saves a file with the summary and all skipped, renamed, failed and broken items (E2E). [CLARIFY: the report format; suggested JSON or CSV, readable by a person.]
- The report holds no access token and no file contents (Unit).
- The report can be fetched later while the import record exists (API). [CLARIFY: how long it is kept.]
- A document in the broken-link list opens in the editor (E2E).

```gherkin
Scenario: See broken links
  Given 2 links point at stories that did not exist
  When I press "See which"
  Then I see the two links with the page and field where each is
```

**Operations** (rules in `platform-standards.md`)
- Role: as US-R350.
- API: `GET /api/v1/imports/{id}/report?format=`. 401, 403, 404.
- User feedback: download starts at once; an old report that no longer exists says "This report is no longer kept".
- Activity: none.
- Telemetry and errors: `import.report.downloaded`. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 13.

---

## Epic 19: Delivery API and preview bridge

### US-R365 - The site fetches a published page
As a website, I want to fetch a published page by slug and language, so that I can render it for visitors.
- `GET /delivery/v1/<type>/<slug>?locale=<code>` with `Authorization: Bearer <key>` returns the page as JSON (API).
- The JSON is the same as the editor's JSON view: `id`, `type`, `slug`, `locale`, `status`, `updatedAt`, `version` and `publishedAt`, with the fields in `data` and the components in `components`, nested ones carrying `_type` and `_key` (API). `status` and `updatedAt` are about the version in the answer: to a published key always `published` and when that was last changed. Decided.
- Only the published version is returned, never a draft, with a key of access **Published** (API).
- With no `locale` the default language is used (API). Decided. An unknown language is not an error: the answer falls back to the default one.
- A missing translation returns the default language's value when fall back is on (API, US-R313).
- Unknown slug or a document that is not published returns 404 with the same body for both, so the API does not tell whether a draft exists (API). Decided.
- A slug with slashes (`releases/midnat-havn`) works (API).
- Resolved links and references in the JSON use the current slug of the page they point to; one that is not published is left out (Integration, API). Decided.
- A response carries cache headers so that a CDN can cache it and an ETag so that unchanged pages return 304 (API). Decided.
- Asset values carry a URL, dimensions and alt text for the requested language (API).
- A list of pages can be filtered by tag (API). Decided.
- The response never contains comments, history, internal notes or author data (Unit, API).

```gherkin
Scenario: Fetch a published page
  Given the page "releases/midnat-havn" is published in "da"
  When the site calls GET /delivery/v1/page/releases/midnat-havn?locale=da with a valid published key
  Then it gets 200 and JSON with type, slug, locale, status "published" and the fields in data

Scenario: Draft is hidden
  Given the page "releases/next" is only a draft
  When the site asks for it with a published key
  Then it gets 404

Scenario: Missing translation
  Given the English title is empty and fall back is on
  When the site asks for locale "en"
  Then the title is the Danish value
```

**Operations** (rules in `platform-standards.md`)
- Role: not a person; an API key with access Published or Drafts and published.
- API: `GET /delivery/v1/{type}/{slug}`. 200, 304, 401 (missing, wrong or revoked key), 404 (unknown or not published), 429 (rate limit).
- User feedback: n/a (machine). Error bodies follow the platform error format and tell a developer what to fix.
- Activity: none (reads are counted as usage, US-R347).
- Telemetry and errors: `delivery.document.read` (status class, no slug, no key). Sentry only for 5xx.
- Background work: no.
- PR: resotone 3 (existing delivery API, now reading components from the database), resotone 12 (client packages).

### US-R366 - Delivery errors, keys and which project a call is for
As a developer, I want every call to be clear about which project it reads and why it fails, so that I can debug my site.
- A call names its project through the key, because a key belongs to one project; an `X-Scope-OrgID` header that names another project is refused with 403 (API). Decided. `RESOTONE_PROJECT` in the getting-started `.env` belongs to US-R301; the API does not read it.
- A missing, malformed, unknown, revoked or expired key returns 401 with a body that says which (API). The delivery API accepts nothing but a project's own keys.
- A key with access **Published** that asks for a draft gets the published version only, not an error (API).
- A key can read only its own project; a different project's slug returns 404 (API, Integration).
- A revoked key stops working at the next call; no key is cached (API).
- Error bodies never echo the key (Unit).
- Wrong keys are rate limited per source address: 100 in 15 minutes in each API process, set with `RESONANS_LIMIT_DELIVERY_SOURCE` (API). Malformed, unknown, revoked and expired keys count; a missing key does not. Over the limit a wrong key gets 429 with `Retry-After`; a right key from the same address still gets in.
- Delivery calls never need a cookie and are not affected by Studio sessions (API).
- Servers only: a site's server reads the delivery API, never a visitor's browser, so no answer allows another origin (CORS). Decided. It is taken up when a site needs it.

```gherkin
Scenario: Revoked key
  Given the key "Production" was revoked
  When the site calls the delivery API with it
  Then it gets 401

Scenario: Too many wrong keys
  Given an address sent as many wrong keys as the limit allows
  When it sends another wrong key
  Then it gets 429 with Retry-After
  And a site with a right key at the same address still gets its content

Scenario: Wrong project
  Given the key belongs to project A
  When the site asks for a slug that only exists in project B
  Then it gets 404
```

**Operations** (rules in `platform-standards.md`)
- Role: API key.
- API: all delivery calls. 401, 404, 429.
- User feedback: n/a.
- Activity: none.
- Telemetry and errors: the log line `delivery_key_refused` (reason class, and whether the address was over the limit). Sentry only for 5xx.
- Background work: no.
- PR: resotone 3 and resotone 10.

### US-R367 - The site shows drafts in the editor's preview
As an editor, I want to see unpublished changes on the real site inside the editor, so that I can judge them in place.
- The editor loads the site from the chosen preview address with `{path}` filled in for the open page (E2E).
- The site turns on draft mode and fetches the draft with a key of access **Drafts and published** (API, Integration).
- A key with access Published cannot read drafts; the call returns the published version only (API).
- The editor shows the draft in the middle pane (E2E).
- With no preview address set, the editor says "No preview address is set" and links to Project settings > Preview and to Getting started (Unit).
- If the site does not load, the editor says "The site did not answer" and keeps the field panel working (E2E).
- A preview request with a non-existing page shows the site's own 404 inside the editor (E2E).
- The draft shows what the editor typed after at most a short delay, without publishing (E2E, Integration). Decided: the bridge sends the site what is on screen in the editor, in the shape of the delivery API; nothing is saved for it.
- Drafts are only returned for the project the key belongs to (API).

```gherkin
Scenario: See a draft
  Given the page "Midnat Havn" has a draft change to its title
  And a preview address is set
  When I open "Midnat Havn" in the editor
  Then the middle pane shows the new title
  And the public site still shows the old one

Scenario: No preview address
  Given the project has no preview address
  When I open a page
  Then I see "No preview address is set" with a link to Project settings
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer in Studio; the site uses a preview key.
- API: `GET /delivery/v1/preview/{type}/{slug}?token=<token>` with the token Studio made and a key of access **Drafts and published**. 200, 401 (no key; a wrong or expired token), 403 (a token for another page, or a key that reads no drafts), 404. Without a token, `?draft=true` on the ordinary routes gives a preview key the draft. Decided.
- User feedback: pane spinner; failure text; empty text.
- Activity: none.
- Telemetry and errors: `preview.load_failed` (number of addresses only). No URLs. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6; Getting started in resotone 5, the packages in resotone 12.

### US-R368 - A developer or coding agent reads the schema
As a developer or coding agent, I want to read the project's components and fields, so that the site's code matches them.
- `GET /delivery/v1/schema` returns the project's components with their kind (content type, nestable, global, universal), their fields and the field types and settings that matter for rendering (API).
- It also returns the project's languages in `languages` and the default one in `defaultLocale` (API). Decided. A change of languages does not change `version`.
- The schema reflects saved component changes at once, with no cache delay beyond a short limit (API, Integration). Decided: at most two seconds.
- The schema is only for components of the key's project (API).
- A key of either access can read it (API). Decided.
- The schema has a version or hash so that a build can tell it changed (API). Decided: `version`, and an ETag.
- The schema is returned for a project with no components as an empty list, not an error (API).
- The built-in compiled types (course, lesson, module, quiz, post) are gone from the schema; only the project's own components appear (API, Integration).

```gherkin
Scenario: Agent reads the schema
  Given the project has the content type "release" with a field "title" and the nestable "hero"
  When a coding agent calls GET /delivery/v1/schema with a valid key
  Then it gets "release" and "hero" with their fields and kinds

Scenario: Empty project
  Given the project has no components
  When the schema is read
  Then it returns an empty list of components
```

**Operations** (rules in `platform-standards.md`)
- Role: API key.
- API: `GET /delivery/v1/schema`. 200, 304, 401, 429.
- User feedback: n/a.
- Activity: none.
- Telemetry and errors: `delivery.schema.read`. Sentry only for 5xx.
- Background work: no.
- PR: resotone 3.

### US-R369 - The site reads global settings and navigation
As a website, I want to read the site-wide settings and the navigations, so that headers, footers and defaults render.
- The general settings and the SEO defaults are readable with the singleton call `GET /delivery/v1/singleton/{type}` (API).
- A navigation is readable by name, for example Header or Footer (API). Decided: the singleton call, with the exact name of the navigation as `{type}`.
- Menu items that link to a page carry the page's current slug, not the slug at the time of saving (API).
- An item that links to a web address carries it unchanged (API).
- Only published global settings are returned; unpublished changes are not (API).
- An unknown navigation name returns 404 (API).
- An item that links to a page that is not published or is deleted is left out, and the call still succeeds (API). Decided.
- Draft mode with a preview key returns the draft of global settings (API). Decided.

```gherkin
Scenario: Header navigation
  Given a navigation "Header" is published with an item that links to the page "About"
  When the site asks for the navigation "Header"
  Then the item has the current slug of "About"

Scenario: Unknown navigation
  When the site asks for the navigation "Sidebar" and none exists
  Then it gets 404
```

**Operations** (rules in `platform-standards.md`)
- Role: API key.
- API: `GET /delivery/v1/singleton/{type}` and a navigation read. 200, 304, 401, 404.
- User feedback: n/a.
- Activity: none.
- Telemetry and errors: `delivery.singleton.read`. Sentry only for 5xx.
- Background work: no.
- PR: resotone 7.

### US-R370 - Click to select between editor and site
As an editor, I want to click a component on the site to select it in the editor, and the other way round, so that the two stay in step.
- With the bridge on the site's preview, a click on a component in the site selects it in the editor (E2E).
- Selecting a component in Layers or the panel marks it on the site (E2E).
- A change in the panel shows on the site at once (E2E).
- The site loads `<script src="$RESOTONE_URL/bridge/v2/resotone-bridge.js">` and calls `ResotoneBridge.init()`, on its preview only (Unit, E2E). Decided: the address keeps the version, so a site gets a new bridge when it asks for it. v1 stays for the sites that use it.
- A published page loads no preview or bridge code (E2E). Outside a frame the bridge does nothing (Unit).
- Messages between editor and site go over postMessage and are accepted only from the preview address's origin and the Studio origin (Unit, Integration).
- Without the bridge, the site shows but clicks do not select; the editor says "The site has no bridge, click selection is off" (E2E). Decided: it is said when the page is shown, the site answers and the bridge has been silent for 10 seconds. It is taken back if the bridge answers later. The generic preview and a site that does not answer have texts of their own.
- The bridge identifies components by `_key`, so the same page can have two components of the same type (Unit, E2E). Decided: the site marks the element of a component with `data-resotone-key` and `data-resotone-component`, and a value with `data-resotone-path`. `ResotoneBridge.attrs()` spells them.
- The bridge works for nested components and for several instances (E2E).
- (M12, the packages) The bridge package is built in the same pull request as the snippets (Integration). Decided: it is the part `@resotone/client/bridge` of the client. It loads the script from the installation, and holds no key. `@resotone/nuxt` starts it on `/preview/<type>/<slug>` and stops it when the page is left; a browser test shows a change from Studio's side there, and that a visitor loads no code for it.

```gherkin
Scenario: Click selects
  Given the editor shows the page "Home" with the bridge on
  When I click the hero on the site
  Then the hero is selected in the right panel

Scenario: No bridge
  Given the site does not load the bridge
  When I open the page in the editor
  Then I see "The site has no bridge, click selection is off"
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer can select; changes need Editor.
- API: none (messages in the browser).
- User feedback: the missing-bridge text; a lost connection shows a small note.
- Activity: none.
- Telemetry and errors: `bridge.connected`, `bridge.missing`. No page content. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6 (editor side), resotone 12.

### US-R371 - Type text on the page through bridge v2
As an editor, I want to type text directly on the site, so that I edit in context.
- With **Edit text on the page** on and bridge v2 in the site, headlines and texts become editable on the page (E2E).
- Typed text is sent to Studio and stored in the draft, as if typed in the panel (E2E, Unit). Decided: only a field for plain text takes it, of one line or several. In a field of one line a line break becomes a space. Anything else is refused, and the page goes back to what the draft says.
- Without bridge v2, text can be edited in the panel only and the toggle explains why it is off (E2E). A site with v1 hears that it needs the newer bridge.
- The bridge knows which element maps to which field through markers the site's render components set (Unit, E2E). Decided: `data-resotone-path` says which field, and `data-resotone-text` that it is plain text and can be typed in.
- Rich text is edited in the panel only; on the page it can be selected and not typed in, whatever the site marks (E2E, Unit). Decided.
- A field the person may not edit (role Viewer) is not editable on the page (E2E).
- Pasted text is cleaned of styles (Unit).
- Typing and the panel stay the same: the panel shows the new text, undo works (E2E, see editor batch). Decided: while the cursor is in a text the page is not drawn again. The newest change is kept and drawn when the text is left, so what Undo took back leaves the page too.
- A published page loads no preview or bridge code (E2E, the same test as US-R370). From US-R374.

```gherkin
Scenario: Edit a headline on the page
  Given bridge v2 is on and "Edit text on the page" is on
  When I click the headline of the hero on the site and type "Midnat Havn, out now"
  Then the field "Headline" in the panel shows "Midnat Havn, out now"
  And the page is a draft

Scenario: Old bridge
  Given the site has bridge v1
  Then "Edit text on the page" is off and says that the site needs the newer bridge
```

**Operations** (rules in `platform-standards.md`)
- Role: Editor.
- API: the same draft save as the panel (see editor batch). 401, 403, 404, 409 (conflict), 422 (invalid value).
- User feedback: the saving state shows as in the panel; failure shows "Could not save" and keeps the text.
- Activity: `document.draft_saved` (as the panel; defined in the editor batch).
- Telemetry and errors: `bridge.text_edited` (no text). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6 (editor), resotone 12.

### US-R372 - A build hook rebuilds the site
As a build service, I want a plain call when content changes, so that a static site is rebuilt.
- When an event in the hook's list happens (publish, unpublish, delete, draft saved), Resotone sends a plain POST to the deploy-hook URL (Integration).
- Events within one minute are bundled into one call (Integration).
- The call is sent when the minute ends, so the first publish waits up to a minute (Integration). Decided.
- A hook that does not list the event gets no call (Integration).
- The call has an empty body, and its headers name the last of the changes; the URL is itself the secret (Integration). Decided.
- The result updates **Last call** with the status and time (Integration).
- A failure follows US-R334 and US-R335.
- Draft-saved events can be frequent; they are bundled the same way and never send more than one call a minute per hook (Integration).
- A disabled or deleted hook sends nothing (Integration).
- Scheduled publish (US-R133) triggers the call at publish time (Integration).
- Several hooks with the same event each get their own call (Integration).
- A static site shows the old content until its build finishes. When a publish starts a build, Studio says so: "The site is built again now, so it can take some minutes before the change is there." (Unit, API). Decided: it does not follow the build, which only the build service knows.

```gherkin
Scenario: Three publishes in one minute
  Given a Build hook for "Published"
  When three pages are published within one minute
  Then the hook URL receives exactly one POST
  And the Last call shows its status

Scenario: Event not listed
  Given a Build hook that lists only "Published"
  When a page is unpublished
  Then the hook URL receives no call
```

**Operations** (rules in `platform-standards.md`)
- Role: not user-triggered.
- API: outgoing HTTP POST. Failure statuses follow US-R334.
- User feedback: the Last call column and Activity.
- Activity: `webhook.failed` on failure only; successful calls are shown in Last call, not in the feed.
- Telemetry and errors: the server's log. Sentry only for unexpected errors.
- Background work: yes, a delayed row per hook in the queue; Postgres holds the minute, also with several servers.
- PR: resotone 10.

### US-R373 - A signed JSON webhook informs another system
As a receiving system, I want a signed JSON message about what changed, so that I can trust it and act on it.
- On a chosen event Resotone sends a POST with a JSON body describing the change, signed with the webhook's secret (Integration).
- The body holds the event name, the project id, the time, and what changed (document id, type, slug, locales and status) and no field values (Unit). Decided: the shape is in `docs/webhooks.md`.
- The signature is made over the exact body bytes and a timestamp (Unit). Decided: HMAC-SHA256.
- A receiver that checks the signature with the shared secret gets a match (Integration, example in the docs).
- A wrong signature is the receiver's to ignore; Resotone does nothing about it.
- Each event is sent with its own call, not bundled, so the receiver can revalidate one page (Integration). Decided.
- Each call has a unique id so the receiver can ignore repeats (Unit). Decided: `Idempotency-Key`.
- Failures and retries follow US-R334 and US-R335 and keep the same id and body (Integration).
- A secret that is renewed signs the next calls only (Integration, US-R331).

```gherkin
Scenario: Receiver checks the signature
  Given a Signed JSON webhook with a secret and the event "Published"
  When "Midnat Havn" is published
  Then the receiver gets a POST whose signature matches the body and the secret
  And the body names the event, the project and the page "releases/midnat-havn"

Scenario: Event not chosen
  Given the webhook lists only "Deleted"
  When a page is published
  Then the receiver gets no call
```

**Operations** (rules in `platform-standards.md`)
- Role: not user-triggered.
- API: outgoing HTTP POST with a signature header.
- User feedback: Last call column.
- Activity: `webhook.failed` on failure only.
- Telemetry and errors: the server's log. Never the secret or the body. Sentry only for unexpected errors.
- Background work: yes, the queue in the database, with retries.
- PR: resotone 10.

### US-R374 - A visitor sees only the published site
As a visitor, I want to see the published version in my language, so that I never see drafts.
- A visitor sees the published version of a page, in their language or the default language (E2E, API).
- A page scheduled for later is not visible before its time (API, see publishing batch).
- An unpublished page gives the site's 404 (E2E, API).
- Moved to M10 (US-R372): a static site shows the old content until the build finishes, and whether Studio says that a build is pending. Decided.
- Moved to M12 (US-R370, US-R371): a published page loads no preview or bridge code. Decided.
- A draft saved after publishing is not shown to visitors until it is published (API).
- No key of access "Drafts and published" is ever used for visitor-facing calls. Decided: that is up to the site's own code, and the README says to keep keys on the server.

```gherkin
Scenario: Draft change is invisible
  Given "Midnat Havn" is published and has a newer draft
  When a visitor opens the page
  Then they see the published version

Scenario: Unpublished page
  Given "Old news" was unpublished
  When a visitor opens it
  Then they see the site's 404
```

**Operations** (rules in `platform-standards.md`)
- Role: none (public site).
- API: delivery reads with a published key (US-R365); status: published only.
- User feedback: the site's own.
- Activity: none.
- Telemetry and errors: counted as usage (US-R347).
- Background work: no (static builds are triggered by US-R372).
- PR: resotone 3 and resotone 12.

### US-R375 - Keep the preview key away from visitors
As a developer, I want the preview key to stay on the server and out of the browser of visitors, so that nobody reads drafts by guessing.
- The documentation and Getting started show the preview key only in server-side settings and name the draft-mode route as the place it is used (E2E). Decided: the key is a setting of the site's server, as in `examples/visual-editing`; Studio never has it.
- The draft-mode route on the site accepts only requests from the editor that carry a signed, short-lived token that Studio makes for the preview address (API, Integration). Decided: the site gives the token to Resotone, which checks it. The site needs no secret for that.
- Studio never puts a key into the preview URL (Unit).
- A preview token is valid for one project and one page (its type and slug) and expires after 15 minutes (Unit). Decided.
- A visitor who opens the preview address directly sees the published site, not drafts (E2E).
- The preview token is not logged (Unit).

```gherkin
Scenario: Visitor opens the preview address
  Given the site has a draft route
  When a visitor opens the route without the editor's token
  Then the site shows the published page
```

**Operations** (rules in `platform-standards.md`)
- Role: Viewer in Studio makes the token (project member); the site checks it.
- API: `POST /api/v1/preview-token`. 401, 403, 404.
- User feedback: none visible; an expired token shows a reload in the pane.
- Activity: none.
- Telemetry and errors: `preview.token.issued`. Never the token. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 6 and resotone 12.

---

## Epic 20: Installation administration

All stories here are configuration (environment variables or a config file) set by the person who runs the installation. None of them has a Studio screen (US-R387). The README lists every setting by its name.

### US-R380 - Set up email sending
As an installation administrator, I want to give Resotone an SMTP server, so that it can send sign-in links, confirmations, password resets and invitations.
- Settings: SMTP host, port, security (STARTTLS or TLS), user, secret, sender address and sender name (Unit).
- The secret is read from a secret store or environment and never logged, shown in Studio or sent to telemetry (Unit, Integration).
- On start-up Resotone checks the settings and logs "email sending is on" or "email sending is off" (Integration).
- A check command or start-up test mail can verify the server (Integration). `resotone admin mail-check --to ADDRESS` sends one test mail through the server and says which step failed: the connection, the encryption, the sign-in, the sender or the recipient. It never prints the password, and it counts towards the address's limit of 5 mails an hour (decided 2026-12-27).
- Mails are sent through a queue with retries, so a short relay outage loses no mail (Integration).
- A mail that cannot be sent after the retries is logged without its content, and a signed-in person who asked for it is told where they asked: a new address on **My account**, an invitation in the list of invitations, also while the page is open. A page for someone who is signed out never says that a mail failed, because that would show whether the address has an account; it offers **Send again** (Integration, Unit).
- Mail templates carry the installation's name, not a fixed brand (Unit). The name is `RESONANS_INSTALLATION_NAME`, "Resotone" when it is not set.
- The sender address must be a valid address (Unit).

```gherkin
Scenario: Email on
  Given SMTP is configured
  When someone requests a password reset
  Then a mail is sent through the SMTP server

Scenario: Bad sender
  Given the sender address is "not-an-address"
  When Resotone starts
  Then it reports the setting as invalid
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator (not a Studio role).
- API: none.
- User feedback: Studio hides or explains mail functions when off (US-R381); failure of one mail is told where it was asked for.
- Activity: none (installation level; not in a project's log).
- Telemetry and errors: `mail.sent`, `mail.failed` (class only, no address). Sentry for relay failures.
- Background work: yes, mail queue.
- PR: resotone 2.

### US-R381 - Studio behaves without email
As a person using an installation without email, I want Studio to say what is not possible, so that I do not wait for a mail that never comes.
- Password sign-in works with no SMTP (Integration).
- Email sign-in links, sign-up confirmation, password reset and invitations by mail are hidden or disabled with the text "This installation cannot send email" (E2E).
- With no SMTP nobody can create an account by themselves, and Studio says so; the operator creates the first owner from the command line, with an invitation link to pass on (US-R014, US-R073) (decided 2026-12-25) (E2E, Integration).
- A password cannot be reset without email; the person is told to ask the installation administrator, with the support address when the installation has one, on "Forgot password" and after a refused sign-in (decided 2026-12-27) (Unit). The administrator makes a link to choose a new one on the command line (US-R073) (Integration).
- The invitation dialog explains the missing mail before anything is made, in the organisation and in a project, and offers no sending. An open invitation in the members tables has **Make a new link** instead of "Send again", and shows the link to pass on (Unit).
- The state is read from the server's configuration, not guessed from a failed send (Integration).

```gherkin
Scenario: No email
  Given the installation has no SMTP
  When I open the sign-in page
  Then I can sign in with a password
  And "Sign in with an email link" and "Forgot password" are hidden or say "This installation cannot send email"
```

**Operations** (rules in `platform-standards.md`)
- Role: not applicable.
- API: `GET /api/v1/installation` returns the capabilities (`email`, `sso`, `supportAddress`, `theme`) without secrets. Public part before sign-in. 
- User feedback: the text above.
- Activity: none.
- Telemetry and errors: none specific.
- Background work: no.
- PR: resotone 2 and resotone 5.

### US-R382 - Turn on single sign-on
As an installation administrator, I want to connect an OIDC provider, so that people sign in through it.
- Settings: issuer URL, client id and client secret, and optionally the display name of the provider and the scopes (Unit). `RESONANS_SSO_NAME` is the name: the button reads "Continue with {name}", and "Continue with single sign-on" when it is not set. The scopes are `openid profile email` unless `NUXT_OIDC_SCOPES` says otherwise.
- When set, **Continue with single sign-on** appears on the sign-in and invitation screens (E2E).
- When not set, no such button appears (E2E).
- The provider's discovery document is read at start-up and refreshed; a failure makes the button lead back to the sign-in screen with an error while password sign-in still works (Unit, E2E). It is read at start-up without holding up the start, and again after an hour; when that fails, the last good one is kept and tried again after a minute.
- One OIDC client per installation (Unit).
- A person who signs in through the provider for the first time gets an account tied to the provider's subject (Integration). An existing password account with the same address is never linked: the person gets a separate account without the other's organisations, because an address alone does not prove who somebody is (measured 2026-12-27).
- The provider never holds organisations or roles unless claim mapping is on (US-R383) (Integration).
- State and nonce are checked and the redirect address is fixed by configuration (Unit, API).
- The client secret is never shown or logged (Unit).

```gherkin
Scenario: SSO on
  Given the installation has an OIDC provider configured
  When I open the sign-in page
  Then I see "Continue with single sign-on"

Scenario: Provider down
  Given the provider cannot be reached
  When I press "Continue with single sign-on"
  Then I see an error and I can still sign in with a password
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: `GET /auth/oidc/start`, `GET /auth/oidc/callback`. 302, 400 (bad state), 502 (provider down).
- User feedback: button spinner; error text on failure.
- Activity: none for the configuration; sign-ins follow the accounts stories.
- Telemetry and errors: `auth.sso.started`, `auth.sso.failed` (reason class). Sentry for unexpected provider errors.
- Background work: no.
- PR: resotone 2.

### US-R383 - Map a provider claim to organisation membership
As an installation administrator, I want members to be managed in the provider, so that people join the right organisations at sign-in.

**Later** (decided 2026-12-27): not built until an installation asks for it. Its open questions wait until then.

- A setting names a claim (for example `groups`) and a mapping from claim values to organisations (Unit). [CLARIFY: the shape of the mapping, and how roles map (not stated).]
- People who sign in through the provider join the matching organisations at each sign-in (Integration).
- The mapping is off by default (Unit).
- A person who loses a group is removed from the organisation at next sign-in, or kept (Integration). [CLARIFY: not stated.]
- An organisation named in the mapping must exist; an unknown one is ignored and logged (Integration). [CLARIFY: or created.]
- Joining through a claim gives the lowest organisation role and no project role (Integration). [CLARIFY]
- The organisation owner is never removed by the mapping (Integration).
- Joins and removals through the mapping are written to the organisation's log (Integration). [CLARIFY]

```gherkin
Scenario: Group gives membership
  Given the claim "groups" is mapped so that "musikskolen" means the organisation Musikskolen Gasolin'
  When Agnes signs in through the provider with groups ["musikskolen"]
  Then she is a member of Musikskolen Gasolin'

Scenario: Mapping off
  Given no claim is mapped
  When someone signs in through the provider
  Then they join no organisation automatically
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: part of the OIDC callback.
- User feedback: the person sees their organisations at sign-in; none shows the "no organisation" screen from the accounts stories.
- Activity: `organisation.member_added` in the organisation, and `member.added` in each project, as for anybody who joins.
- Telemetry and errors: `auth.sso.claim_mapped` (counts). No claim values. Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 2.

### US-R384 - Change Studio's colours
As an installation administrator, I want to replace the default theme, so that Studio shows my installation's colours.
- Studio's default theme is Grundtone's brand: navy for ink and actions, gold for selection, coral for the selected component, the "changed" lamp, focus and danger (E2E).
- The theme is a set of tokens in configuration, not code, and an installation replaces them without rebuilding Studio (Integration). [CLARIFY: how tokens are supplied (file, environment, setting).]
- The meaning of each colour stays the same; the installation changes the values (Unit). [CLARIFY: assumed.]
- Studio reads the tokens at start and applies them to all screens, including sign-in (E2E).
- A token that is missing falls back to the default (Unit).
- A token that is not a valid colour is reported at start-up and replaced by the default (Unit).
- Studio checks contrast and warns the administrator in the log when a pair is below the accessible level (Unit). [CLARIFY: not stated; suggested.]
- No fixed brand names or logos of a particular company are in the code (Unit).

```gherkin
Scenario: Replace gold
  Given the installation sets its selection colour to teal
  When I open Studio
  Then selections are teal and the "changed" lamp is still the colour for danger and change

Scenario: Missing token
  Given the theme sets no colour for danger
  Then Studio uses the default coral
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: the theme is part of `GET /api/v1/installation` (US-R381).
- User feedback: none.
- Activity: none.
- Telemetry and errors: none specific. Invalid tokens are logged at start-up.
- Background work: no.
- PR: resotone 5.

### US-R385 - Set the support address
As an installation administrator, I want people to reach me from Studio, so that they can report a problem.
- A setting holds the email address used by **Contact support** (Unit).
- With an address set, **Contact support** in the Help menu opens a new mail to it (E2E).
- Without an address, the item is hidden (E2E).
- The address is validated at start-up (Unit).
- No address of a particular company is in the code (Unit).
- The address is public to signed-in people and part of `GET /api/v1/installation` (API).

```gherkin
Scenario: Support address set
  Given the installation's support address is "help@example.test"
  When I choose "Contact support" in the Help menu
  Then a new mail to "help@example.test" opens

Scenario: Not set
  Given no support address is set
  Then the Help menu has no "Contact support"
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: part of `GET /api/v1/installation`.
- User feedback: none.
- Activity: none.
- Telemetry and errors: none.
- Background work: no.
- PR: resotone 5, with the Help batch.

### US-R386 - Set usage limits
As an installation administrator, I want to set limits on use, so that one project does not use more than agreed.
- Decided: not now. Usage (US-R347) is shown without limits. The lines below are what a later decision has to settle.
- If built: settings per installation, per organisation or per project for API requests, traffic and storage (Unit). [CLARIFY: which limits and at which level.]
- Usage (US-R347) shows the limit next to the figure when one is set, and "no limit" otherwise (E2E).
- What happens at a limit is decided and written down: nothing (only shown), a warning, or refusing writes or reads (API). [CLARIFY: not designed. The least harmful choice is to show the limit and to refuse only media uploads at the storage limit.]
- Delivery calls are never refused because of a request limit without a clear 429 or 402 and a message (API). [CLARIFY]
- A reached limit is shown in Activity and to project Admins (E2E). [CLARIFY]

```gherkin
Scenario: Limit shown
  Given the installation sets a storage limit of 5 GB for each project
  When I open Usage
  Then the "Media storage" tile shows the figure and "of 5 GB"
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: part of `GET /api/v1/usage` (US-R347).
- User feedback: limit shown in Usage; refusal texts are defined when the behaviour is decided.
- Activity: `usage.limit_reached` (if built).
- Telemetry and errors: `usage.limit.reached` (kind). Sentry only for unexpected errors.
- Background work: yes, if built (rollups already run, US-R347).
- PR: resotone 11 (if built).

### US-R387 - Installation settings are checked at start-up and have a documented home
As an installation administrator, I want to know where each installation setting goes and be told when one is wrong, so that I can run Resotone without guessing.
- There is no Studio screen for installation settings in the first version; they are set in environment variables, and none is planned (decided 2026-12-27) (Unit).
- The documentation lists every setting with its name, type, default, whether it is secret, and example (Unit). The list is in `README.md` under "Every setting", with the examples in `.env.example`; a test compares both with the code.
- At start-up Resotone validates all settings and prints one clear line per problem, then refuses to start when a required setting is invalid and starts with a warning when an optional one is invalid (Integration).
- Secrets are read from files or a secret store as well as from the environment (Unit): `NAME_FILE` names the file that holds the value of `NAME`. Both set, or an empty file, is an error at start-up.
- Settings are not changeable through the API (API).
- Studio's Help > About shows the installed version and which optional features are on (email, single sign-on, support address) without secrets (Unit, API). It is the foot of the Help menu, over the version of US-R163, and says only "on" or "off".
- A change to settings needs a restart (Unit). There is no reload (decided 2026-12-27).
- Defaults are safe: no SMTP, no SSO, no claim mapping, default theme, no support address, no limits (Unit).

```gherkin
Scenario: Invalid setting
  Given the SMTP port is "abc"
  When Resotone starts
  Then it prints "SMTP port must be a number" and does not start the mail feature

Scenario: Defaults
  Given no installation settings are given
  Then Resotone starts with password sign-in only, the default theme and no limits
```

**Operations** (rules in `platform-standards.md`)
- Role: installation administrator.
- API: `GET /api/v1/installation` only (read, no secrets).
- User feedback: start-up log lines; no Studio state.
- Activity: none.
- Telemetry and errors: `installation.config.invalid` (setting name only). Sentry only for unexpected errors.
- Background work: no.
- PR: resotone 2 and 5.

---

## Clarifications

Getting started
1. Are Done marks and the dismissed flag stored per person or per project? Should Resotone detect steps itself? (US-R300, US-R306) Decided: marks per project, dismissed per person in the project, no detection.
2. **Invite people** in step 8: organisation page or the project dialog? (US-R301, US-R317) Decided: Members and roles in Project settings.
3. The `.env` example needs a preview key for the live preview; two keys, or one preview key kept on the server? (US-R301) Decided: two keys, both on the site's server, see US-R375.
4. Which steps does the agent view's "Done" button mark, 3 to 5 or 2 to 6? (US-R303) Decided: 4 to 6, and it says so.
5. What does the agent prompt say when the project has no content types? (US-R303) Decided, see the story.
6. Where do the framework guides live, and what do the Documentation, Delivery API and Source code links open? (US-R302, US-R306) Decided: the framework's own documentation and one page per package in `docs/`, and the installation's settings.
7. Wording of the "Publish" step for static sites. (US-R304) Decided, see the story.
8. Is the framework choice kept, and per person or per project? (US-R302) Decided: kept, per project.

Project settings
9. Slugs with special characters when the option is turned off: keep existing ones? (US-R310) Decided, see the story.
10. Is a project name unique per organisation? (US-R310) Decided, see the story.
11. Preview URL without `{path}`: warn or refuse? Editing and removing rows. (US-R311) Decided, see the story.
12. Where is the preview address picker in the editor, what is the default, and is the choice kept per person? One address: show or hide? (US-R312) Decided, see the story.
13. Language codes allowed; removing a language with content: hide or delete? (US-R313) Decided, see the story.
14. Which wins when both the project and the asset field require alt text? Do media rules have an installation upper bound? (US-R314, US-R386) Decided, see the story.
15. Last-Admin rule and self-demotion; default project role of organisation members. (US-R315) Decided, see the story.
16. Removing a member: what happens to their drafts and comments? (US-R316) Decided, see the story.
17. Invitation without email: copyable link? One invite place or two? (US-R317) Decided, see the story.
18. Export: archive format, whether it contains versions, whether it can be imported back, how long the link lives, notification by mail. (US-R318) Decided, see the story.
19. Duplicate: decided in US-R319.
20. Delete: blocking while jobs run. (US-R320) Decided, see the story; import comes with M13.
21. What do other roles than Developer and Admin see in Project settings? (US-R321) Decided, see the story.

Webhooks and keys
22. Which events are on by default; https only or warn; may a webhook point at a private network address? (US-R330) Decided, see the story.
23. Signed JSON: own secret or made by Resotone; storage; renewal; JSON shape, header name, algorithm, timestamp, call id. (US-R331, US-R373) Decided, see the story.
24. Webhook More menu: Edit, Disable, Delete; can the kind be changed? (US-R332) Decided, see the story.
25. May a Publisher run a build? (US-R333) Decided, see the story.
26. Failure notification by email? (US-R334) Decided, see the story.
27. Retry policy: tries, waits, statuses, Retry-After, scope of the limits. (US-R335) Decided, see the story.
28. Answered in US-R336 and US-R337: the dialog asks for a name, an access and an optional end date; the row of a revoked key goes; keys that write are the `rsk_` keys.

Activity and usage
29. Target of **Open site** and where the site address is stored. (US-R340) Decided, see the story.
30. System actors in the feed; labels after a person is removed; is the 90 days configurable. (US-R341) Decided, see the story.
31. Are filters kept. (US-R342) Decided, see the story.
32. Row targets: the list to pick, scheduled rows with History, open at that version. (US-R343) Decided, see the story.
33. Where Review and Open go with several items, and who sees which Waiting items. (US-R344) Decided, see the story.
34. Members count target, the time zone of daily buckets and the permission filtering of counts. (US-R345) Decided, see the story.
35. Decided, see the story. (US-R346)
36. Usage: what counts (failed calls, preview calls, CDN traffic), the period menu behaviour, who may read it. (US-R347) Decided, see the story.

Import
37. A "+ New" entry point. (US-R350)
38. Token reuse during asset copying despite "used once"; sync or job for reading. (US-R351)
39. Upload limits for exported files; where reading happens. (US-R352)
40. Mapping of universal, `multilink`, `asset`, `option`; drift suggestions. (US-R353, US-R358)
41. Confirmation for publishing on import; option dependencies; how kept-in-Storyblok assets show in Media. (US-R354)
42. Name clashes in an existing project and languages missing in the project. (US-R355)
43. Notice after a closed window finishes. (US-R356)
44. Failure half way: start over, rollback, skipping bad documents or assets, stuck-job limit. (US-R357)
45. Report format and how long it is kept. (US-R359)

Delivery
46. Use of `RESOTONE_PROJECT`; CORS. (US-R366) Decided, see the story.
47. Default locale, caching headers, tag filtering. (US-R365) Decided, see the story.
48. How a call asks for a draft; how the draft reaches the site. (US-R367) Decided, see the story.
49. Preview token design. (US-R375) Decided, see the story.
50. Schema shape, version and visibility by key access. (US-R368) Decided, see the story.
51. Endpoint for a navigation by name; handling of unpublished links; draft globals in preview. (US-R369) Decided, see the story.
52. How components are marked in the site's HTML for the bridge; how the bridge maps text to fields; rich text limits. (US-R370, US-R371) Decided: four attributes, and rich text in the panel only.
53. When the build-hook call is sent (after the window or at the first event); body content. (US-R372) Decided, see the story.
54. Does Studio say that a build is pending? (US-R372) Decided, see the story.

Installation
55. Answered 2026-12-27: no Studio screen; the README lists every setting; a change needs a restart. (US-R387)
56. Answered 2026-12-27: without email a person is told to ask the administrator, with the support address when there is one. (US-R381)
57. For US-R382 as built: the scopes and the provider's name on the button are settings, and an existing account is never linked by its address. Later, with US-R383: role mapping, removal on loss of a group, unknown organisations.
58. How theme tokens are supplied; contrast warnings. (US-R384)
59. Is a usage limit built at all, and what happens at a limit? (US-R386) Decided: not now.
