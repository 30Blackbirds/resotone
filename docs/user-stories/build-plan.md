# Resotone build plan (draft)

Status: draft, 2026-12-18. The stories in this folder, grouped into milestones in dependency order. Sizes are not estimated. M1 to M6 and M9 are in release 3.17.0.

## Rules for every milestone
- Rules in `platform-standards.md` apply to every story; its open points (error `code` and request id, event naming, WCAG target) were meant to be settled before milestone 5 and are still open.
- A milestone is done when every story in it passes its criteria at the stated test layer.
- Acceptance tests (decided 2026-12-21, changed 2026-12-23): every acceptance criterion in a milestone's stories has an automated test that runs in CI, not only locally, at the lowest layer that proves it: unit, integration or API.
  - Browser tests (E2E) cover the key flows only: signing in, creating and publishing a page, uploading a file, roles and access, deletion, seeing the draft on the site, and switching a field between one file and several. A criterion marked E2E outside them is proved at a lower layer.
  - A key-flow criterion marked E2E gets one Playwright scenario, written with playwright-bdd as Gherkin in a `.feature` file and tagged with the story and the criterion (for example `@US-R007 @AC-2`). Unit and integration tests back the logic behind it.
  - A pull request runs the scenarios in Chromium, in the light and dark theme. Chromium, Firefox and WebKit run every night, and by hand before a release.
  - A generic coverage check (its own `pnpm` script, story location and key flows from config) fails when a criterion of a key flow has no scenario. A milestone that builds a key flow adds its criteria to the config.
  - Test data comes from rockfaker with seed 42.
  - The prototype must match the stories it covers. Any mismatch is reported to the maintainer.
  - A milestone PR is not done until its scenarios pass in CI.
- `[CLARIFY]` items in a milestone's stories are answered by the maintainer before that milestone starts, not before the whole plan.

## M1 — resotone 1: Organisations and projects
Depends on: —. Data model, memberships, generic migration, isolation tests. Rehearse the upgrade on a restored dump before release.
Stories (54): US-R012, US-R013, US-R020, US-R021, US-R022, US-R024, US-R025, US-R026, US-R027, US-R028, US-R029, US-R030, US-R031, US-R032, US-R033, US-R034, US-R035, US-R036, US-R037, US-R038, US-R040, US-R041, US-R043, US-R044, US-R045, US-R046, US-R047, US-R048, US-R049, US-R050, US-R051, US-R052, US-R053, US-R054, US-R055, US-R056, US-R058, US-R060, US-R061, US-R062, US-R063, US-R064, US-R065, US-R066, US-R067, US-R068, US-R069, US-R070, US-R071, US-R072, US-R073, US-R074, US-R075, US-R080. The link to the import in the New project dialog comes with M13 (US-R350), and the pointer to Activity on the members page with M11 (US-R340).

## M2 — resotone 2: Accounts and sign-in
Depends on: 1. Brings `@grundtone/vue` into Studio for the sign-in and account screens (decided 2026-12-19: Grundtone components and the design system in every new screen). Password, email link, invitations accepted with an account, SMTP setting, sign-in rate limits, optional single sign-on.
Stories (19): US-R001, US-R002, US-R003, US-R004, US-R005, US-R006, US-R007, US-R008, US-R009, US-R010, US-R011, US-R014, US-R015, US-R016, US-R380, US-R381, US-R382, US-R383, US-R387. US-R383 is later (decided 2026-12-27): not built until an installation asks for it.

## M3 — resotone 3: Components in the database
Depends on: 1. Per-project components and field rules, delivery schema endpoint; removes the compiled built-in types.
Stories (37): US-R200, US-R201, US-R202, US-R203, US-R204, US-R205, US-R206, US-R208, US-R209, US-R210, US-R212, US-R213, US-R214, US-R218, US-R219, US-R220, US-R221, US-R222, US-R223, US-R224, US-R225, US-R226, US-R227, US-R228, US-R230, US-R231, US-R232, US-R233, US-R234, US-R236, US-R237, US-R243, US-R244, US-R365, US-R366, US-R368, US-R374.

## M4 — resotone 4: Lists and tags
Depends on: 3. Lists replace datasources; tags on documents and files. Opening a list from Activity (part of US-R250) comes with M11.
Stories (14): US-R127, US-R250, US-R251, US-R252, US-R253, US-R254, US-R255, US-R256, US-R257, US-R258, US-R259, US-R260, US-R263, US-R264.

## M5 — resotone 5: Studio shell
Depends on: 1, 2. Grundtone across the whole shell (introduced in M2) with the prototype palette. Theme tokens, menu bar with organisation and project, overlays, ⌘K, Help, sign-in screens, Getting started.
Stories (22): US-R023, US-R042, US-R057, US-R100, US-R101, US-R102, US-R103, US-R104, US-R105, US-R106, US-R160, US-R161, US-R162, US-R163, US-R276, US-R300, US-R301, US-R303, US-R304, US-R306, US-R384, US-R385. US-R300, US-R301, US-R303, US-R304 and US-R306 came from M12, with the choice of site and framework from US-R302, since US-R100 needs Getting started. "Import from Storyblok" in US-R104 comes with M13.

## M6 — resotone 6: Editor
Depends on: 3, 5. Page tree, layers, right rail, publishing menu and scheduling, inline text through bridge v2.
Stories (42): US-R110, US-R111, US-R112, US-R113, US-R114, US-R115, US-R116, US-R117, US-R118, US-R119, US-R120, US-R121, US-R122, US-R123, US-R124, US-R125, US-R126, US-R128, US-R130, US-R131, US-R132, US-R133, US-R134, US-R135, US-R136, US-R137, US-R138, US-R139, US-R140, US-R141, US-R164, US-R165, US-R166, US-R167, US-R168, US-R235, US-R261, US-R262, US-R311, US-R312, US-R367, US-R375. US-R311 came from M10, since US-R312 needs it.

## M7 — resotone 7: Global settings
Depends on: 3, 6. Global components as tabs, several navigation components.
Stories (8): US-R150, US-R151, US-R152, US-R153, US-R154, US-R155, US-R156, US-R369. The open questions (C40, C54 to C65) are decided, see the stories.

## M8 — resotone 8: Components and Lists screens
Depends on: 3, 4, 5. Field settings per type.
Stories (11): US-R207, US-R211, US-R215, US-R216, US-R217, US-R229, US-R238, US-R239, US-R240, US-R241, US-R242.

## M9 — resotone 9: Media
Depends on: 5. Library, folders, alt text, picking a file for a field.
Stories (22): US-R270, US-R271, US-R272, US-R273, US-R274, US-R275, US-R277, US-R278, US-R279, US-R280, US-R281, US-R282, US-R283, US-R284, US-R285, US-R286, US-R287, US-R288, US-R289, US-R290, US-R291, US-R292.

## M10 — resotone 10: Project settings
Depends on: 1, 5. The menu at the left, languages, webhooks with bundled build hooks, API keys, members, import/export, danger zone.
Stories (20): US-R310, US-R313, US-R314, US-R315, US-R316, US-R317, US-R318, US-R319, US-R320, US-R321, US-R330, US-R331, US-R332, US-R333, US-R334, US-R335, US-R336, US-R337, US-R372, US-R373. US-R372 also takes US-R374's criterion about a site that is still building.
Built, except what shows in Activity (M11). The stories say which.

## M11 — resotone 11: Activity and usage
Depends on: 1, 10. Audit table written by every change, usage counters, 90-day clean-up.
Stories (9): US-R340, US-R341, US-R342, US-R343, US-R344, US-R345, US-R346, US-R347, US-R348. US-R386 is not built: usage is shown without limits.
Built so far: US-R341, the entries and their clean-up; and the API of US-R340, US-R342 to US-R345, US-R348 and of Load older in US-R346.

## M12 — resotone 12: Getting started and client packages
Depends on: 3, 6, 10. `@resotone/client`, `@resotone/nuxt`, the bridge. Getting started itself is in M5, with plain `fetch`; here its code uses the packages.
Stories (4): US-R302, US-R305, US-R370, US-R371. US-R302 is built in M5 but for the packages and **Moving from Storyblok**, which is US-R305 and needs the import of M13. US-R370 and US-R371 also take US-R374's criterion that the published site has no preview or bridge code.

## M13 — resotone 13: Import from Storyblok
Depends on: 3, 4, 9. API or pulled files; report and resume. Which components may go inside text (US-R224) is settled before this one.
Stories (10): US-R350, US-R351, US-R352, US-R353, US-R354, US-R355, US-R356, US-R357, US-R358, US-R359.

## Clarifications per batch
Each batch file ends with its own list. Counts: batch 1 has OQ-1–28 and C-1–24; batch 2 has C1–C69; batch 3 has 71 items; batch 4 has 59 grouped points. `platform-standards.md` adds its own.
