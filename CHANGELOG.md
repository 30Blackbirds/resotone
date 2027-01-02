## [5.23.1](https://github.com/30blackbirds/resotone/compare/v5.23.0...v5.23.1) (2027-01-02)


### Bug Fixes

* **examples:** send a password only to the address that was given ([6ede5ad](https://github.com/30blackbirds/resotone/commit/6ede5ad6915a12944b7c9284faf510cf6c405864))

# [5.23.0](https://github.com/30blackbirds/resotone/compare/v5.22.0...v5.23.0) (2027-01-01)


### Bug Fixes

* **client:** leave out an empty query ([b041f51](https://github.com/30blackbirds/resotone/commit/b041f511e00aaae9a89de238cb13a8af2d0fba06))
* **nuxt:** leave out empty parts of an address after it is decoded ([1c5a61c](https://github.com/30blackbirds/resotone/commit/1c5a61cec51195019d4d71c4fbdfb5cce5876726))
* **studio:** keep reload and full screen at the right of the preview bar ([7ed9edd](https://github.com/30blackbirds/resotone/commit/7ed9edda398cafb69e501cc99370cf1c32cbc897))


### Features

* **bridge:** keep an update that comes while somebody types on the page ([7bb3ae6](https://github.com/30blackbirds/resotone/commit/7bb3ae62434926b0949df52a53e04f89efc69969))
* **client:** add @resotone/client for sites ([e57dfdd](https://github.com/30blackbirds/resotone/commit/e57dfdd13f69d8011c3cf09f7a58deb57dcdafe7))
* **delivery:** say when a preview token is what is refused ([0c489b9](https://github.com/30blackbirds/resotone/commit/0c489b9eea22e8e14be857d2685560d5775d9450))
* license the npm packages under MIT ([ee6facf](https://github.com/30blackbirds/resotone/commit/ee6facf5348f42227317408ab8c8908b478f1597))
* **nuxt:** add @resotone/nuxt for Nuxt sites ([02c210d](https://github.com/30blackbirds/resotone/commit/02c210d0c6a2787f3f00c21b5212dc96d3dd2128))
* **studio:** lift Grundtone to 3.43.0 and use its new parts ([0edfbaa](https://github.com/30blackbirds/resotone/commit/0edfbaa86b6ea0f355ea8601f61a27efeb9a1a32))
* **studio:** say when a site has no bridge, and take typed text for plain text fields only ([7bb9aa0](https://github.com/30blackbirds/resotone/commit/7bb9aa061786aae1b3de2358ae54536e93dc8f68))
* **studio:** use the packages in Getting started ([589b61d](https://github.com/30blackbirds/resotone/commit/589b61d76f55c7d69cd5a8a99ff7a7b9488f0b57))

# [5.22.0](https://github.com/30blackbirds/resotone/compare/v5.21.0...v5.22.0) (2026-12-31)


### Bug Fixes

* **studio:** put the button under the text when Waiting is narrow ([287fdb0](https://github.com/30blackbirds/resotone/commit/287fdb0a4a389f23aa02235b4a7de9b634c0cd65))


### Features

* **admin:** make account links on an installation without mail ([d83606f](https://github.com/30blackbirds/resotone/commit/d83606f2dd5a0e667667c03112f1bd70d0ec0227))
* **api:** count what each project uses ([5d9a9e7](https://github.com/30blackbirds/resotone/commit/5d9a9e70e1d957091a8b08e8d6ba375d0443e0a8))
* **api:** export Activity as CSV ([3c0e14a](https://github.com/30blackbirds/resotone/commit/3c0e14a96eb67969741701d093590b646573a0dd))
* say the new role when an invitation is sent again with another one ([78506f9](https://github.com/30blackbirds/resotone/commit/78506f9e0a886adb21b187fe6de7f18c897b4bf1))
* **studio:** export Activity from under the feed ([114a652](https://github.com/30blackbirds/resotone/commit/114a6520a04d4f279adc57039d7a900f414d6d28))
* **studio:** show what a project uses ([a52dec8](https://github.com/30blackbirds/resotone/commit/a52dec819ad6642ae89a78c5714fe31b4ff42edf))

# [5.21.0](https://github.com/30blackbirds/resotone/compare/v5.20.0...v5.21.0) (2026-12-31)


### Bug Fixes

* **studio:** offer a new link where no email can be sent ([44b0cf0](https://github.com/30blackbirds/resotone/commit/44b0cf0059aab40fdebc142fd948194d41eb5c67))
* **studio:** show the same status in the command palette as in the page tree ([156977b](https://github.com/30blackbirds/resotone/commit/156977b165248a45be92cf0f267347f5f631183c))


### Features

* **activity:** keep what happened in a project and an organisation ([2ff7a33](https://github.com/30blackbirds/resotone/commit/2ff7a3333bc575138ab83bd010494489b89e6be6))
* **activity:** read what happened, what waits, and how much is published ([d0e8cf6](https://github.com/30blackbirds/resotone/commit/d0e8cf615158951763c3a91015584e2196144c4c))
* **activity:** say the old role, and who made an invitation ([8763c8e](https://github.com/30blackbirds/resotone/commit/8763c8ee699daa21fbacb72e0999a647f80e2d6c))
* **activity:** write an entry for every change ([9f34b8e](https://github.com/30blackbirds/resotone/commit/9f34b8e8f89419547f934f0d3a3bae51e81e59c0))
* **api:** tell the content type of a page and the kind of a webhook in activity ([60fd615](https://github.com/30blackbirds/resotone/commit/60fd6158631859794a3cf8720e3766b0a1f6a719))
* **observability:** mask webhook secrets like API keys ([aa3b0a4](https://github.com/30blackbirds/resotone/commit/aa3b0a414c7ca8451a5248f6d0e5b5c235b660d6))
* **studio:** show owners and admins what happened in the organisation ([eb0c2c1](https://github.com/30blackbirds/resotone/commit/eb0c2c141d7f418c37d9e02c35998dec551478a2))
* **studio:** show what happened, what waits and how much is published ([4c71eaa](https://github.com/30blackbirds/resotone/commit/4c71eaa8a6847f3092ab8368ef37c734d4bb8bfb))

# [5.20.0](https://github.com/30blackbirds/resotone/compare/v5.19.0...v5.20.0) (2026-12-31)


### Features

* **api:** list deleted organisations, and name more refusals ([fe9bf60](https://github.com/30blackbirds/resotone/commit/fe9bf6003585bfcf455e6f04b346e24eac63d332))
* **studio:** say why a project cannot be created ([d402e4b](https://github.com/30blackbirds/resotone/commit/d402e4b8963fddd9f1be6841ec614450f265b958))

# [5.19.0](https://github.com/30blackbirds/resotone/compare/v5.18.0...v5.19.0) (2026-12-31)


### Bug Fixes

* **studio:** make the site code in Getting started build and run ([35daea9](https://github.com/30blackbirds/resotone/commit/35daea93cf10ecc65469942dbb9b72d3c5f30e61))
* **studio:** move to Grundtone 3.40.0 and lift glob, minimatch and js-yaml ([2fa80aa](https://github.com/30blackbirds/resotone/commit/2fa80aa63b25b9cdbc9a6a705b4ff1746d93243a))


### Features

* **api:** keep how far a project is with Getting started ([e9b2a3f](https://github.com/30blackbirds/resotone/commit/e9b2a3fd71a5f9ddfb5fe0bc6478a1af5afac45c))
* **studio:** add Getting started, and finish the shell ([3a5b477](https://github.com/30blackbirds/resotone/commit/3a5b47765d814e7c2952662f8de12ad7c355d713))


### ACTION REQUIRED

* **studio:** set `PUBLIC_URL` if you have not; Getting started shows it.
* **api:** run `resotone migrate` (0061) before the new version starts.

# [5.18.0](https://github.com/30blackbirds/resotone/compare/v5.17.0...v5.18.0) (2026-12-30)


### Features

* add project settings, project export and duplication ([748c2ac](https://github.com/30blackbirds/resotone/commit/748c2ac56dbfa863da21e7b111fe730519441b7f))
* **studio:** give each page of project settings its own address and Save ([e2a19fe](https://github.com/30blackbirds/resotone/commit/e2a19fe41d71b178ca71476ee43d639cac0d806a))


### ACTION REQUIRED

* run resotone migrate (0058, 0059 and 0060).
* set RESONANS_WEBHOOK_KEY; without it no new signed webhook can be added.
* with several servers, duplicate no project until all run this version.

# [5.17.0](https://github.com/30blackbirds/resotone/compare/v5.16.0...v5.17.0) (2026-12-30)


### Features

* **globals:** remove a navigation for good, and keep items whose page is in the bin ([4cdb92b](https://github.com/30blackbirds/resotone/commit/4cdb92b50e34da3d6347f7709e7990b3f7bfac57))
* **studio:** bring Global settings in line with the design ([aa5933f](https://github.com/30blackbirds/resotone/commit/aa5933f54e8ca343d4aac391cb62f1d2820c643b))

# [5.16.0](https://github.com/30blackbirds/resotone/compare/v5.15.0...v5.16.0) (2026-12-30)


### Bug Fixes

* **studio:** count an emoji as one character before a text is sent ([e499930](https://github.com/30blackbirds/resotone/commit/e499930d0a57fa1ea06591bbe592bf9676942e37))


### Features

* **settings:** let a project have several named preview addresses ([7dfdaaf](https://github.com/30blackbirds/resotone/commit/7dfdaaf08cf7f29c159722cbcead3f0b1bd910f0))
* **studio:** finish publishing, history and the JSON view ([6dcb203](https://github.com/30blackbirds/resotone/commit/6dcb203f336b761a96145128a62ff8a9020ccb9e))
* **studio:** give the editor the frame of the prototype ([a0e7b8d](https://github.com/30blackbirds/resotone/commit/a0e7b8d26db72fb8e9d8ee4ca4ea117b4309b5e7))
* **studio:** pick the preview address, and say when a site is silent ([89c7b31](https://github.com/30blackbirds/resotone/commit/89c7b31dec9bfd6def17ffd4979df4d6e6b902f2))
* **webhooks:** tell a webhook that a draft was saved ([4cf0559](https://github.com/30blackbirds/resotone/commit/4cf055916636546c495d1120357e1a2662f9f3b4))


### Tests

* **e2e:** run a real site beside the editor ([4030e56](https://github.com/30blackbirds/resotone/commit/4030e56c51cb4f8741fda1c6260c5f0d2a17c0ed))


### ACTION REQUIRED

* **e2e:** a site made from examples/visual-editing needs
RESONANS_DELIVERY_KEY, a key with access "Drafts and published".
* **settings:** run `resotone migrate` (0056) before or with this version.
* **webhooks:** run `resotone migrate` before the new API starts (0057).

# [5.15.0](https://github.com/30blackbirds/resotone/compare/v5.14.0...v5.15.0) (2026-12-30)


### Bug Fixes

* **studio:** take the stray line off the link picker's active tab ([31bbbbf](https://github.com/30blackbirds/resotone/commit/31bbbbf55c3bd1caaf149d12e22156ca53476237))


### Features

* **lists:** delete a used value, rename a used list and preview a CSV import ([48c758f](https://github.com/30blackbirds/resotone/commit/48c758fc8acb94e2fda63cbb51f37a35f6638492))
* **studio:** lists and tags as designed, and a page tree filter by several tags ([592f9e5](https://github.com/30blackbirds/resotone/commit/592f9e50b874c62cffd94dd5c56d3541e9c3f25a))


### ACTION REQUIRED

* **lists:** only if a script uses the lists API: the 409 for a used value
has its counts in "use", an empty CSV cell keeps the name, and a used list can
be renamed.

# [5.14.0](https://github.com/30blackbirds/resotone/compare/v5.13.0...v5.14.0) (2026-12-30)


### Features

* **api:** convert stored values when a field changes its type or shape ([722e6c3](https://github.com/30blackbirds/resotone/commit/722e6c30284632ab1df4beba73cfc37da363ab74))
* **api:** give a project a time zone and names to typed choices ([91e3b51](https://github.com/30blackbirds/resotone/commit/91e3b51ae8a17c15e24614a03290920c87628c4f))
* **api:** limit the files of a gallery and say a page's status ([a77c696](https://github.com/30blackbirds/resotone/commit/a77c69649aa41425d9843cca3cc47982306facf0))
* **studio:** ask Yes or No in a required field and count a gallery's files ([b5db0e7](https://github.com/30blackbirds/resotone/commit/b5db0e7b035462c082d0ddafc8c72a5e03e62e5c))
* **studio:** show dates on the project's clock and name typed choices ([7e9c3fb](https://github.com/30blackbirds/resotone/commit/7e9c3fb7d34d5fdd452c4b1a39fca592c5453a4b))
* **studio:** show what a field change does to its values before the save ([85a6901](https://github.com/30blackbirds/resotone/commit/85a6901c1fa399f01569a406d655dd2a572d147a))


### ACTION REQUIRED

* **api:** a fewest or most already stored on a field for several files now counts when a
page is published. Check such fields if you set them through the API.
* **api:** a script that reads confirm_dropped finds lost instead of files, and kept is a
list. Adding a Component field to a component in use needs confirmFilled.
* **api:** run `resotone migrate` (0055) before the new API starts. A script that removes
used choices through the components API now gets a 409 (confirm_removed) and must send
confirmRemoved for the field to go on.

# [5.13.0](https://github.com/30blackbirds/resotone/compare/v5.12.0...v5.13.0) (2026-12-29)


### Features

* **api:** give new components their defaults and check two field settings ([6b02ed6](https://github.com/30blackbirds/resotone/commit/6b02ed6c9d0c59df52470fad5a69d68473c37523))
* **studio:** show the length of a text and ask which component a field takes ([5533c81](https://github.com/30blackbirds/resotone/commit/5533c81f3087b7a7bb68e87518ebd76df978a91b))

# [5.12.0](https://github.com/30blackbirds/resotone/compare/v5.11.0...v5.12.0) (2026-12-29)


### Features

* **api:** find documents by several types and ids ([8cc8158](https://github.com/30blackbirds/resotone/commit/8cc8158db33deb5f3994a0558dfe66017d1ea1be))
* **delivery:** say where links and references lead ([58f7ba6](https://github.com/30blackbirds/resotone/commit/58f7ba67dccac561e456fe00b19827d39c097b0a))
* **studio:** choose what a link or a reference points to ([524c056](https://github.com/30blackbirds/resotone/commit/524c0562ec8def05947ebf15be2436396aad1c61))
* **studio:** let a new link field open in a new tab ([196a4f8](https://github.com/30blackbirds/resotone/commit/196a4f879f932c80756df64433f1299bdb2f2ebc))

# [5.11.0](https://github.com/30blackbirds/resotone/compare/v5.10.0...v5.11.0) (2026-12-29)


### Features

* **studio:** move to Grundtone 3.30.0 with outlined badges ([057209d](https://github.com/30blackbirds/resotone/commit/057209d7f916ecd1ac3d918ec2a4b40af7a015d1))

# [5.10.0](https://github.com/30blackbirds/resotone/compare/v5.9.0...v5.10.0) (2026-12-29)


### Features

* **api:** read one version of a document with its content ([33f6034](https://github.com/30blackbirds/resotone/commit/33f603465b2f2ab18c548502f6282394e832cf9a))
* **studio:** show what changed on a page ([2931caf](https://github.com/30blackbirds/resotone/commit/2931cafa0a7b90e20babe85b04a19b546f7919fc))
* **studio:** show what each role can do where it is chosen ([bf583a8](https://github.com/30blackbirds/resotone/commit/bf583a8b11dbae448efe352c08e934cee71563a1))

# [5.9.0](https://github.com/30blackbirds/resotone/compare/v5.8.0...v5.9.0) (2026-12-28)


### Bug Fixes

* **studio:** keep the panel and the cursor still when going to a field or a comment ([a05953e](https://github.com/30blackbirds/resotone/commit/a05953ef869a1e9d229507b78bad55bbcf3727f4))


### Features

* **studio:** move to Grundtone 3.27.0 ([c621244](https://github.com/30blackbirds/resotone/commit/c621244e736605c5846df1d6cd7563e72aafc4e6))

# [5.8.0](https://github.com/30blackbirds/resotone/compare/v5.7.0...v5.8.0) (2026-12-28)


### Features

* **api:** add the Reviewer role, the review of pages, and required approval ([414e178](https://github.com/30blackbirds/resotone/commit/414e178c22535f6b67fe4d40fa21505dd025d5ee))
* **studio:** send pages for review, approve them and send them back ([f3651f5](https://github.com/30blackbirds/resotone/commit/f3651f5ca31b7173a73b4b91c79ea8c59f2a8587))


### ACTION REQUIRED

* **api:** run `resotone migrate` (0054) before the new API starts, and deploy Studio
with it. The version before this one keeps running beside it.

# [5.7.0](https://github.com/30blackbirds/resotone/compare/v5.6.0...v5.7.0) (2026-12-28)


### Features

* **studio:** move to Grundtone 3.25.0 ([9b069c3](https://github.com/30blackbirds/resotone/commit/9b069c313245f7075faff95971ff04a77d13e1b8))

# [5.6.0](https://github.com/30blackbirds/resotone/compare/v5.5.0...v5.6.0) (2026-12-28)


### Bug Fixes

* **studio:** keep a closed folder closed, and scroll a long page tree in its panel ([0832c4c](https://github.com/30blackbirds/resotone/commit/0832c4cee0bf4fddea267697d2cbe4d0475e7dc4))


### Features

* **api:** edit and delete comments, and say what waits for a person ([4c03b88](https://github.com/30blackbirds/resotone/commit/4c03b881cce6d206945f4e829d9e403d1da7f977))
* **studio:** mention, edit and delete comments, and see mentions in Activity ([3e97595](https://github.com/30blackbirds/resotone/commit/3e9759555fe8f1b55f760d17c1199578607da986))


### ACTION REQUIRED

* **api:** run `resotone migrate` (0053) before the new API starts. It adds two
columns and widens one check; the version before this one keeps running beside it.

# [5.5.0](https://github.com/30blackbirds/resotone/compare/v5.4.0...v5.5.0) (2026-12-28)


### Features

* **studio:** move to Grundtone 3.24.2 and drop our double-click guard ([26cc317](https://github.com/30blackbirds/resotone/commit/26cc3177a785602635a1eb851fdf643e38863517))

# [5.4.0](https://github.com/30blackbirds/resotone/compare/v5.3.1...v5.4.0) (2026-12-28)


### Features

* keep pages in folders, with addresses that follow them ([480ec75](https://github.com/30blackbirds/resotone/commit/480ec75ec8e763e381633780c834945cc6547ca8))


### ACTION REQUIRED

* Run `resotone migrate` (0052, it only adds) before the new API starts, and
finish the roll-out before anyone makes a folder. A site's page route, also for preview, must
take several parts, as [...slug], before its pages are put in folders.

## [5.3.1](https://github.com/30blackbirds/resotone/compare/v5.3.0...v5.3.1) (2026-12-27)


### Bug Fixes

* **studio:** keep a double-click in a dialog from reaching the page ([8b7d453](https://github.com/30blackbirds/resotone/commit/8b7d453ab9b06500e408dae3a4286f52bdc2e23c))

# [5.3.0](https://github.com/30blackbirds/resotone/compare/v5.2.0...v5.3.0) (2026-12-27)


### Features

* check the mail server, read secrets from files, and send sign-in mails again ([64c7fb8](https://github.com/30blackbirds/resotone/commit/64c7fb888999faf3478df4df1154a9a36df3ee63))


### ACTION REQUIRED

* only with compose.yml: about 20 settings that .env.example offered were never
passed on, and now they are, so a value you already have in .env takes effect. Look through .env
before you upgrade, above all BUNNY_STORAGE_* (all three set moves new files to Bunny) and
RESONANS_BIN_RETENTION_DAYS (when deleted content is removed for good).
A *_FILE setting that names an empty file now stops the start.

# [5.2.0](https://github.com/30blackbirds/resotone/compare/v5.1.0...v5.2.0) (2026-12-27)


### Features

* **admin:** compare access after an upgrade, and make operator commands repeatable ([0cf1a86](https://github.com/30blackbirds/resotone/commit/0cf1a86b1c9d4600f3442e9a9dc24f2db414a4cb))
* **studio:** say whom to ask when an organisation has no owner ([4a4cbee](https://github.com/30blackbirds/resotone/commit/4a4cbeef882256768d902d71a97661238d5c28ed))


### ACTION REQUIRED

* **admin:** only when upgrading from a release before organisations: take a backup first, and
run "resotone admin access-compare" right after the upgrade, before anybody changes a role.

# [5.1.0](https://github.com/30blackbirds/resotone/compare/v5.0.0...v5.1.0) (2026-12-27)


### Features

* page tree, New document, the Bin, tags and rename in the editor ([078fcdd](https://github.com/30blackbirds/resotone/commit/078fcdddf28117f1ef259fc2a2fc83ce71ff13ed))
* undo a deleted component from the message about it ([4560af8](https://github.com/30blackbirds/resotone/commit/4560af8cc9c226f8122f2f7e52971bb260ec724c))

# [5.0.0](https://github.com/30blackbirds/resotone/compare/v4.3.0...v5.0.0) (2026-12-27)


* feat!: store and deliver rich text as Portable Text ([de4fd1d](https://github.com/30blackbirds/resotone/commit/de4fd1df286353c34ec1890fc44203c4567765f8))


### Bug Fixes

* keep what is typed while Publish runs ([b8300bd](https://github.com/30blackbirds/resotone/commit/b8300bd47af3fe7c373186ae46e2497f1d98e08a))


### ACTION REQUIRED

* take a backup. Deploy sites that accept both forms, then upgrade. Then run
resotone richtext-backfill as the role that runs migrate, first without and then with --apply,
until it reports 0 changed.

### BREAKING CHANGES

* a rich text value is Portable Text, an array of blocks, and no longer a string of
HTML. The API refuses a string with 422. See docs/api/upgrade-5.0.md.

# [4.3.0](https://github.com/30blackbirds/resotone/compare/v4.2.0...v4.3.0) (2026-12-27)


### Bug Fixes

* **deps:** move Studio to Grundtone 3.20 and drop our own workarounds ([9c3e006](https://github.com/30blackbirds/resotone/commit/9c3e0066b62e1899eb17f8bd41e81258d12c7fdb))


### Features

* say which rule a field breaks while typing, and edit one language at a time ([ca32292](https://github.com/30blackbirds/resotone/commit/ca32292ac945f73b4144cd655cfb857edf76273a))

# [4.2.0](https://github.com/30blackbirds/resotone/compare/v4.1.0...v4.2.0) (2026-12-27)


### Features

* **studio:** build a page of components from the page, a tree or a panel ([2392688](https://github.com/30blackbirds/resotone/commit/23926883f473fb44b7afa8e78cacf52c8ef999fd))

# [4.1.0](https://github.com/30blackbirds/resotone/compare/v4.0.0...v4.1.0) (2026-12-27)


### Features

* **studio:** use Grundtone 3.19.0 for times and language codes ([700eabd](https://github.com/30blackbirds/resotone/commit/700eabd3c59fcb5f236e5b9b915c072cac92a4c6))
* switch an asset field between one file and several while it is in use ([136c79c](https://github.com/30blackbirds/resotone/commit/136c79cc7dbbbd2c4c17a54802253f48b00ead01))

# [4.0.0](https://github.com/30blackbirds/resotone/compare/v3.38.0...v4.0.0) (2026-12-26)


* feat!: accept only project keys on the delivery API and limit wrong ones ([49bf3b1](https://github.com/30blackbirds/resotone/commit/49bf3b18b08a4f43febb4389b42fd8aa77792092))


### ACTION REQUIRED

* if RESONANS_DELIVERY_TOKEN is set, make a delivery key for each project (Project
settings > API keys, or POST /api/v1/api-keys), give each site the key of its own project, then
upgrade, then remove the variable. Delivery keys exist since 3.31.0; from an older version, upgrade
to the newest 3.x first.

### BREAKING CHANGES

* the delivery API no longer accepts RESONANS_DELIVERY_TOKEN. It accepts only the
read-only delivery keys of the projects.

# [3.38.0](https://github.com/30blackbirds/resotone/compare/v3.37.0...v3.38.0) (2026-12-26)


### Features

* **seed:** make the demo content and help text neutral ([2a8eabc](https://github.com/30blackbirds/resotone/commit/2a8eabc746617ddc0b7ac2ee5f137af108351f68))

# [3.37.0](https://github.com/30blackbirds/resotone/compare/v3.36.0...v3.37.0) (2026-12-26)


### Features

* sign in with a code from an app on Resotone's own accounts ([33f93ef](https://github.com/30blackbirds/resotone/commit/33f93ef122ae4ca7f2264371e7b2839419f87292))


### ACTION REQUIRED

* run `resotone migrate` (0050) if you do not migrate at start.
Set RESONANS_APP_CODE_KEY (32 characters or more) to let people set up an app.

# [3.36.0](https://github.com/30blackbirds/resotone/compare/v3.35.0...v3.36.0) (2026-12-26)


### Features

* require a second sign-in step for powerful roles ([ceba038](https://github.com/30blackbirds/resotone/commit/ceba0387a4be599f7b02e4912bf777adb585e7d8))

# [3.35.0](https://github.com/30blackbirds/resotone/compare/v3.34.0...v3.35.0) (2026-12-26)


### Features

* describe, choose and tidy up files in Media ([64744e3](https://github.com/30blackbirds/resotone/commit/64744e352dd14658659824295cdec93c08f2139c))


### ACTION REQUIRED

* run `resotone migrate` before starting the new API, as
migration 0049 adds columns it reads. The reference compose file does this.

# [3.34.0](https://github.com/30blackbirds/resotone/compare/v3.33.0...v3.34.0) (2026-12-26)


### Features

* open projects on their home page, and start them from another ([c66aee8](https://github.com/30blackbirds/resotone/commit/c66aee84f3f70860b160f67857281516e2a5de12))


### ACTION REQUIRED

* run `resotone migrate` before starting the new API, as
migration 0048 adds columns it reads. The reference compose file does this.

# [3.33.0](https://github.com/30blackbirds/resotone/compare/v3.32.0...v3.33.0) (2026-12-26)


### Features

* choose the language of Studio, and close gaps in sign-in and menus ([6791735](https://github.com/30blackbirds/resotone/commit/6791735494bcf856edf81cb1a2520c68de6d94f7))


### ACTION REQUIRED

* run `resotone migrate` before starting the new API, as
migration 0047 adds people.language. The reference compose file does this.

# [3.32.0](https://github.com/30blackbirds/resotone/compare/v3.31.0...v3.32.0) (2026-12-26)


### Features

* **studio:** move to Grundtone 3.16 and use its own lists, tabs and dialogs ([4c6da47](https://github.com/30blackbirds/resotone/commit/4c6da47af8d9e87b0b21d88296f0f5d6c0493012))

# [3.31.0](https://github.com/30blackbirds/resotone/compare/v3.30.0...v3.31.0) (2026-12-26)


### Features

* **api-keys:** read-only keys for the delivery API, one project each ([c7f917d](https://github.com/30blackbirds/resotone/commit/c7f917d2a3e302d56c31f03a99e7ccdcd912549d))

# [3.30.0](https://github.com/30blackbirds/resotone/compare/v3.29.0...v3.30.0) (2026-12-25)


### Bug Fixes

* **deps:** move to Grundtone 3.13 and Node 24, and lift the packages ([ebf9ffb](https://github.com/30blackbirds/resotone/commit/ebf9ffbdc097e1ba5377258f5d89168efe8c8812))


### Features

* **studio:** draw the icons from the pixel set ([c448825](https://github.com/30blackbirds/resotone/commit/c448825c1a6e2ea674a4cddd4678a8fa6760f239))


### ACTION REQUIRED

* **deps:** only if you build Studio yourself outside its Dockerfile, use Node 24.15 or
newer (22.22.3 or newer also works). The published images need nothing.

# [3.29.0](https://github.com/30blackbirds/resotone/compare/v3.28.0...v3.29.0) (2026-12-25)


### Features

* **invitations:** send a pending invitation again ([67718c5](https://github.com/30blackbirds/resotone/commit/67718c56fe0a3250c84f67f14b231f6d31f3a2aa))

# [3.28.0](https://github.com/30blackbirds/resotone/compare/v3.27.0...v3.28.0) (2026-12-25)


### Bug Fixes

* **organisations:** keep a member's status and invitations right in every move ([afe2a10](https://github.com/30blackbirds/resotone/commit/afe2a10e34a31d721528acd8af2b5d4e2d6c40fc))


### Features

* **organisations:** leave, remove, delete and move from Studio ([e65c1a8](https://github.com/30blackbirds/resotone/commit/e65c1a8c828163612c2c56703de7779083147865))


### ACTION REQUIRED

* **organisations:** resotone admin org-remove-member and person-erase now refuse the last
active owner of an organisation; name another owner with org-owner first, or pass
--last-owner. Moving a project stops when its address is taken in the target organisation
and no longer picks the next free one; choose another with --slug, or slug in the API,
which answers 409 address_taken. Scripts must handle the refusal: nothing was changed.

# [3.27.0](https://github.com/30blackbirds/resotone/compare/v3.26.3...v3.27.0) (2026-12-24)


### Bug Fixes

* **observability:** name the route in place of the path in spans and error reports ([3340d5e](https://github.com/30blackbirds/resotone/commit/3340d5ed04588d544e8190d6b992e0454462296d))


### Features

* **invitations:** invite, answer and renew invitations in Studio ([0b52af2](https://github.com/30blackbirds/resotone/commit/0b52af2420b657e22ab1edcdb8e35c4216f62300))

## [3.26.3](https://github.com/30blackbirds/resotone/compare/v3.26.2...v3.26.3) (2026-12-23)


### Bug Fixes

* **accounts:** give one answer to every sign-in that does not succeed ([3949c52](https://github.com/30blackbirds/resotone/commit/3949c527f7f7a811df5382f672c53783374b9dfe))
* **content:** decide a delete and a publish on what is written ([e572f5b](https://github.com/30blackbirds/resotone/commit/e572f5b219595596c19fa23cf0531c02f7b8d510))
* **delivery:** a preview link follows its own project ([d221669](https://github.com/30blackbirds/resotone/commit/d221669810451f4c946e7a6c58819221c5c52ba0))
* **media:** a file in the bin has no public address until it is restored ([1b8c10d](https://github.com/30blackbirds/resotone/commit/1b8c10dbdb1b1fa8bb6541c351e8a91d09457d2d))


### ACTION REQUIRED

* **media:** purge the CDN in front of /_assets once after the upgrade, so it takes
over the new cache time. The upgrade adds an index to the assets table; uploads wait
while it is built.

## [3.26.2](https://github.com/30blackbirds/resotone/compare/v3.26.1...v3.26.2) (2026-12-23)


### Bug Fixes

* **api:** only a Publisher changes live content, and a restored document is a draft ([5eb11c7](https://github.com/30blackbirds/resotone/commit/5eb11c79ed8e73bc3ccc487aff908e48654497a1))
* **content:** take a document's schedule and row in one order everywhere ([15a213e](https://github.com/30blackbirds/resotone/commit/15a213e69187ba5e8ec680d98b94cee3f8c61f37))
* **media:** a file used in unpublished changes counts as used ([af3ef9e](https://github.com/30blackbirds/resotone/commit/af3ef9e8968197ec59f33909eac20048582f8cab))
* **studio:** ask before unsaved changes are lost, and keep shortcuts on what is on screen ([450d586](https://github.com/30blackbirds/resotone/commit/450d58692012eb765aef3cee1312ffcf5d411270))
* **studio:** keep a media answer with the file it belongs to ([be2ca17](https://github.com/30blackbirds/resotone/commit/be2ca17372cfcf9be995bf5a0b35b89269ac7077))
* **studio:** keep an open window and its text when the session ends and the person stays ([56e24c7](https://github.com/30blackbirds/resotone/commit/56e24c7944fbbf2df22a34c36dcac6ba83e76469))


### ACTION REQUIRED

* **api:** if an integration edits published documents with an editor key, give it
a publisher key, or let it save to PUT /api/v1/documents/{id}/draft. Until then it gets 403.

## [3.26.1](https://github.com/30blackbirds/resotone/compare/v3.26.0...v3.26.1) (2026-12-23)


### Bug Fixes

* **studio:** a blocked publish names, marks and selects the empty required fields ([37b0252](https://github.com/30blackbirds/resotone/commit/37b02525d86b028138f22ae65ef19bfbdce5518b))
* **studio:** a blocked publish reaches nested fields, marks follow the text, retry publishes ([f2ac8e0](https://github.com/30blackbirds/resotone/commit/f2ac8e031600e84945fb63b6485dcaef6aa0e459))
* **studio:** a failed save offers to try again ([062b26b](https://github.com/30blackbirds/resotone/commit/062b26be7e00d8a4053a6cf1cca162983561aecc))
* **studio:** a file dropped on the upload box uploads once ([a348f72](https://github.com/30blackbirds/resotone/commit/a348f7206daabf3ed5948626e22562ee2f8d242b))
* **studio:** a person removed from a project is taken back to their projects ([ff97912](https://github.com/30blackbirds/resotone/commit/ff9791283f19bf6bef62bb49590e09478efdbc52))
* **studio:** every uploaded image without alt text is asked about, one at a time ([d647cd1](https://github.com/30blackbirds/resotone/commit/d647cd1680449bf59927117675becbb7869e4801))
* **studio:** losing a project keeps text typed in a window, and asks to leave once ([c1cec95](https://github.com/30blackbirds/resotone/commit/c1cec95f21162cedbc1a862b005b4c890a668a1b))
* **studio:** Media opens in the folder that was open last ([fc3781d](https://github.com/30blackbirds/resotone/commit/fc3781dad4dc8522632c0832a3983e20713e6cb9))
* **studio:** Media's filters are switches, and rows in the Bin are readable ([da2ae4d](https://github.com/30blackbirds/resotone/commit/da2ae4d15b010adcabbc8adba472816b2ecc1e58))
* **studio:** moving a page to the Bin asks in the words of the story ([60a3ba4](https://github.com/30blackbirds/resotone/commit/60a3ba4a783afda7e9715ba811f20118095083b5))
* **studio:** New document in the page tree, and a word when there are no content types ([7e8c7c6](https://github.com/30blackbirds/resotone/commit/7e8c7c6a9b744b20ea01ca17fbe4e95952c2da09))
* **studio:** New project is offered only to owners and admins of the organisation ([7e9e5a1](https://github.com/30blackbirds/resotone/commit/7e9e5a17018987771a112aad28125a4ad532c786))
* **studio:** Saved and errors in a file's details are about that file ([b129f40](https://github.com/30blackbirds/resotone/commit/b129f4015848ac584506c88411f72577748cb225))
* **studio:** Stay keeps the project open when a switch would lose unsaved changes ([644119d](https://github.com/30blackbirds/resotone/commit/644119dd4db0f82d8fc7981a9d96daebf8c8fb72))
* **studio:** the content list names its filters and shows Published in a readable green ([ab9cd28](https://github.com/30blackbirds/resotone/commit/ab9cd28a110399701e691705e6e35f6c8b96d936))
* **studio:** the editor's labels, preview notices and field marks are readable in both themes ([92b448e](https://github.com/30blackbirds/resotone/commit/92b448e6bf0d193bfb46a7efed7b54c192a2ba51))
* **studio:** the page being edited has its title as heading ([6970489](https://github.com/30blackbirds/resotone/commit/69704899a54378ffed0e30515880758b1c8745f3))
* **studio:** Upload opens the file picker, and dropped files show their progress ([336a24a](https://github.com/30blackbirds/resotone/commit/336a24ac6327a187b158038446b596e5012c4aaf))

# [3.26.0](https://github.com/30blackbirds/resotone/compare/v3.25.0...v3.26.0) (2026-12-23)


### Bug Fixes

* **api:** require alt text in direct writes, not for revealed images ([6bfaba9](https://github.com/30blackbirds/resotone/commit/6bfaba94d9bf0d672f1f1a67be8198f4c8f76fc1))
* **studio:** an emptied text stores no value, and counts of one read right ([d1caeed](https://github.com/30blackbirds/resotone/commit/d1caeedfdb593fd1dfa973b39c4d4e25d19e150c))
* **studio:** keep a component, its version and its draft together ([501ab95](https://github.com/30blackbirds/resotone/commit/501ab95166b6ce15d3a014338bc791fe9a8826e4))


### Features

* **components:** field groups, width, title, conditions and usage in the API ([66e7fbe](https://github.com/30blackbirds/resotone/commit/66e7fbe40230046500230c5f17c88e63693e117d))
* **studio:** the Components screen with field settings per type, and Lists as designed ([52254b6](https://github.com/30blackbirds/resotone/commit/52254b6bc1fae3542f7b0e288e985a5e886578a4))


### Performance Improvements

* **api:** count component usage in the database, without the history ([c46b4a5](https://github.com/30blackbirds/resotone/commit/c46b4a53509ebd1cf772fb44552cc8f2ec9fa727))

# [3.25.0](https://github.com/30blackbirds/resotone/compare/v3.24.0...v3.25.0) (2026-12-22)


### Bug Fixes

* **studio:** navigation icon in the registry, global settings centred as designed ([a376f74](https://github.com/30blackbirds/resotone/commit/a376f74288131680368a5867cfd6e6a8895c83d0))


### Features

* **globals:** global settings API with navigations ([d58bbe4](https://github.com/30blackbirds/resotone/commit/d58bbe419a0988532a1511bebabf1b8be2cf06f4))
* **studio:** global settings with navigations ([d5ea600](https://github.com/30blackbirds/resotone/commit/d5ea60001179ebc648e51eac08cb894933b4c961))

# [3.24.0](https://github.com/30blackbirds/resotone/compare/v3.23.0...v3.24.0) (2026-12-22)


### Features

* empty the bin after a retention period ([131da1e](https://github.com/30blackbirds/resotone/commit/131da1eac7154c0a12e628d946c8e5b8c6c1f881))
* **studio:** delete a file in the bin permanently ([3f12233](https://github.com/30blackbirds/resotone/commit/3f12233d2e6792f5206f2c833abe6c12b510bf92))


### ACTION REQUIRED

* the first hour after upgrading, the server removes for good everything
that has been in the bin longer than 30 days. Set RESONANS_BIN_RETENTION_DAYS=0 before
upgrading to keep it, or a larger number to keep it longer.

# [3.23.0](https://github.com/30blackbirds/resotone/compare/v3.22.0...v3.23.0) (2026-12-22)


### Features

* **media:** delete stored files when their record is removed ([0716b49](https://github.com/30blackbirds/resotone/commit/0716b490b3720d14df41e8c48d07876ef653629f))
* **orgs:** erase a person from every table that holds their data ([6ee008c](https://github.com/30blackbirds/resotone/commit/6ee008cac248aae2ecc904f07e840a3eb86a1450))

# [3.22.0](https://github.com/30blackbirds/resotone/compare/v3.21.0...v3.22.0) (2026-12-22)


### Features

* **studio:** carry W3C trace context from the browser to the API ([d99fbc5](https://github.com/30blackbirds/resotone/commit/d99fbc5e7b6e4a62a02b64fd197358b70ee83fbb))

# [3.21.0](https://github.com/30blackbirds/resotone/compare/v3.20.0...v3.21.0) (2026-12-22)


### Features

* **observability:** follow the OpenTelemetry service standard ([2aed4a3](https://github.com/30blackbirds/resotone/commit/2aed4a3cb4a9c86154ed69e96e059dad56aec1fa))


### ACTION REQUIRED

* **observability:** OTEL_ENABLED and OTEL_SERVICE_NAMESPACE are no longer read. Set
OTEL_EXPORTER_OTLP_ENDPOINT to export (OTEL_ENABLED=true alone now exports nothing), and
put the namespace in OTEL_RESOURCE_ATTRIBUTES (service.namespace=...).

# [3.20.0](https://github.com/30blackbirds/resotone/compare/v3.19.0...v3.20.0) (2026-12-21)


### Features

* **studio:** take every icon and the window look from grundtone 3.9.0 ([6057dd1](https://github.com/30blackbirds/resotone/commit/6057dd147b5ea1ba96b0c9f0edd1c3507a3ee047))

# [3.19.0](https://github.com/30blackbirds/resotone/compare/v3.18.0...v3.19.0) (2026-12-21)


### Bug Fixes

* **studio:** do not promise a reset link where no mail can be sent ([9e3c8ce](https://github.com/30blackbirds/resotone/commit/9e3c8ce2085e9e4fbb7e8f23a340d324700ab940))
* **studio:** name the page and its language, and explain a reset without mail ([aa9735b](https://github.com/30blackbirds/resotone/commit/aa9735b4141162d861d33bea74463d783c4fd9e1))


### Features

* **mail:** make the interval between mail sends configurable ([19fead4](https://github.com/30blackbirds/resotone/commit/19fead4c20e18b821545c55cfd156b9a5d7dde31))

# [3.18.0](https://github.com/30blackbirds/resotone/compare/v3.17.1...v3.18.0) (2026-12-21)


### Features

* **studio:** move to grundtone 3.8.0 and drop the stand-ins it replaces ([cd81dd9](https://github.com/30blackbirds/resotone/commit/cd81dd993a7567c344eb9f0377f98adc6d5ef5c0)), closes [#336](https://github.com/30blackbirds/resotone/issues/336)
* **studio:** use grundtone 3.8.0 in the lists, tags and editor code ([ffb195c](https://github.com/30blackbirds/resotone/commit/ffb195c63b8cfda57273de0078cb993d53143e68)), closes [#336](https://github.com/30blackbirds/resotone/issues/336)

## [3.17.1](https://github.com/30blackbirds/resotone/compare/v3.17.0...v3.17.1) (2026-12-21)


### Bug Fixes

* **studio:** open pages in the editor again ([568a355](https://github.com/30blackbirds/resotone/commit/568a35596251980364762d7380f8fa5664692b1d)), closes [#338](https://github.com/30blackbirds/resotone/issues/338)

# [3.17.0](https://github.com/30blackbirds/resotone/compare/v3.16.0...v3.17.0) (2026-12-21)


### Bug Fixes

* **studio:** Danish for the editor's new strings ([5afa801](https://github.com/30blackbirds/resotone/commit/5afa80141178f5a5b791c7063c1d476924f5eb2b)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)


### Features

* **api:** comment, reply, resolve and member routes ([f08ec78](https://github.com/30blackbirds/resotone/commit/f08ec78d3fff8fcc95de183801888c34cab2cdcb)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **api:** the editor's draft, publish, history, schedule and tree routes ([d5e28ba](https://github.com/30blackbirds/resotone/commit/d5e28ba1631c62377865ab40587a506c6ca49838)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **api:** viewers get a preview token that is never logged or cached ([f01a1fa](https://github.com/30blackbirds/resotone/commit/f01a1fabedc131bee14b58e7b7c8a54fcefb23aa)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **bridge:** v2 selects by component key, edits text on the page and answers pings ([3106f01](https://github.com/30blackbirds/resotone/commit/3106f01ca975321a79d7fdb74691453c24e6d8c8)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **comments:** comments on components with replies, mentions and resolving ([5fe15fe](https://github.com/30blackbirds/resotone/commit/5fe15fee7b5954c15336246fef2f56ac91c4b1aa)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **content:** drafts that do not go live, with history and schedules ([6ace055](https://github.com/30blackbirds/resotone/commit/6ace05587f430ca1ef923fcebaa6cadd7c9d3d57)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **content:** run scheduled publishes in the app process ([6c00cce](https://github.com/30blackbirds/resotone/commit/6c00cce74235008d4af6313d59127d45181a3fe4)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **studio:** choose an asset field's file from the media library ([3810bfc](https://github.com/30blackbirds/resotone/commit/3810bfc78b527c20358b9bbe9931161daf160f97)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **studio:** draft editor with page tree, publish menu, comments, history and JSON ([8ca880c](https://github.com/30blackbirds/resotone/commit/8ca880cad02da6753cb5050b4aec5b7bde475282)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **studio:** draw the editor's status lamps with the shell's lamp ([2063d90](https://github.com/30blackbirds/resotone/commit/2063d9061fd7fa329bbc77a3a90e070a9a9ac02a)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)
* **studio:** speak bridge v2 in the preview, with text on the page and a stalled-site notice ([e073341](https://github.com/30blackbirds/resotone/commit/e07334157b675d0df60b12cb7a61bcd3331a4aa4)), closes [#321](https://github.com/30blackbirds/resotone/issues/321)

# [3.16.0](https://github.com/30blackbirds/resotone/compare/v3.15.0...v3.16.0) (2026-12-21)


### Bug Fixes

* **studio:** use grundtone's container for the lists and tags page ([b1e729c](https://github.com/30blackbirds/resotone/commit/b1e729cfbad7aa0444b43ba27e0ae84ba7a0ceb4)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)


### Features

* **api:** routes for lists and tags; tags on documents and in delivery ([e77893e](https://github.com/30blackbirds/resotone/commit/e77893eaea13d1d769fbeaf7581a3d94b3f3be12)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **content:** documents carry tags and lists filter by them ([57c2b6f](https://github.com/30blackbirds/resotone/commit/57c2b6f9fc56182fa4a74565fe7eb5aa8f47c63b)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **db:** tables for lists and tags, and tags on documents ([7ba8c76](https://github.com/30blackbirds/resotone/commit/7ba8c769687eeab7ee0e0f9d7ed768433ebedd77)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **lists:** check list choices and ask the components what uses a list ([f66e9d5](https://github.com/30blackbirds/resotone/commit/f66e9d5a7d490e4ca15eff3aae88473ea0b8b845)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **lists:** lists with entries, order, usage guard and CSV ([a445b70](https://github.com/30blackbirds/resotone/commit/a445b70f80abd174361319e57bd79d525aa43051)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **schema:** an enum may take its values from a project list ([d2cb459](https://github.com/30blackbirds/resotone/commit/d2cb459bcfc1d219ba6bdfaadeaffebcddc81592)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **seed:** demo seed makes lists and tags and tags the documents ([878fa34](https://github.com/30blackbirds/resotone/commit/878fa341abf2057536343979c22969dac960e272)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **studio:** clients for lists and tags, with refusals worded once ([f425b8c](https://github.com/30blackbirds/resotone/commit/f425b8c23ded047941b37e58fedd8708fcd7998d)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **studio:** Lists and Tags overlays built from grundtone ([780349f](https://github.com/30blackbirds/resotone/commit/780349f20b59fee555bb330ee109cad162da1bf1)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **studio:** lists and tags overlays can leave the title to their host ([fe22a8a](https://github.com/30blackbirds/resotone/commit/fe22a8a65f4954cd09629987e68f58283ee051ee)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **studio:** open Lists and Tags as shell sections ([c83e2e5](https://github.com/30blackbirds/resotone/commit/c83e2e5755595aba892cf066eeb0a90a458917ec)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **studio:** show file counts on tags and explain an unknown file tag ([6773722](https://github.com/30blackbirds/resotone/commit/6773722ce8f27729463e194e1a554c744772e957)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **tags:** files carry the project's tags ([6cf6536](https://github.com/30blackbirds/resotone/commit/6cf6536ca5f2f0745f86508aeadb535d9213d7fc)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)
* **tags:** project tags, renamed and removed on every document ([4f0aa1e](https://github.com/30blackbirds/resotone/commit/4f0aa1ee157bd3887720f2fa62eabec5cef1e591)), closes [#322](https://github.com/30blackbirds/resotone/issues/322)

# [3.15.0](https://github.com/30blackbirds/resotone/compare/v3.14.0...v3.15.0) (2026-12-21)


### Bug Fixes

* **studio:** keep the new-space swatch on --rz-surface-2 ([a45a810](https://github.com/30blackbirds/resotone/commit/a45a810f8b3d47b32614863848e31564b8531058)), closes [#f1f3f5](https://github.com/30blackbirds/resotone/issues/f1f3f5) [#23272e](https://github.com/30blackbirds/resotone/issues/23272e) [#318](https://github.com/30blackbirds/resotone/issues/318)


### Features

* **installation:** what Studio is told about the installation ([7965914](https://github.com/30blackbirds/resotone/commit/79659147462a24f76e6b746b435cd5fc26535cfd)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)
* **studio:** installation theme and old-Mac windows ([04c39fc](https://github.com/30blackbirds/resotone/commit/04c39fc7aeed6ec13034868d4e352b68c8c1eeec)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)
* **studio:** menu bar, overlays, Go to palette and Help ([6688051](https://github.com/30blackbirds/resotone/commit/668805148acf617e73a198d84a8a0ff0d9ad8973)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)
* **studio:** scheduled and failed status lamps ([43f4e86](https://github.com/30blackbirds/resotone/commit/43f4e86ed31b2aa31dfc1afe6bfcc4a394d5c16d)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)
* **studio:** shell state for organisations, projects and overlays ([f081208](https://github.com/30blackbirds/resotone/commit/f081208ddce3a59ca088dff8c7621760ff4d0f85)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)
* **studio:** the media library in the shell's Media overlay ([75ddce5](https://github.com/30blackbirds/resotone/commit/75ddce59c436858d94b392d3643e9955b520d1ae)), closes [#318](https://github.com/30blackbirds/resotone/issues/318)

# [3.14.0](https://github.com/30blackbirds/resotone/compare/v3.13.0...v3.14.0) (2026-12-21)


### Bug Fixes

* **components:** renames that swap fields, self-references and counts ([927bb7c](https://github.com/30blackbirds/resotone/commit/927bb7c0a151fe2ca8435551ceac7aecaba0ed3e)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **orgs:** give a new project the starter components ([880ed09](https://github.com/30blackbirds/resotone/commit/880ed09e339479d298128d0f325e87d43283653d)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **schema:** self-nesting, empty lists, multi-references, kept values ([3a843ef](https://github.com/30blackbirds/resotone/commit/3a843ef6c77057c1c310bae5c5f06e94c421fe91)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)


### Features

* **api:** component routes and publish blocked by rule problems ([f7bf074](https://github.com/30blackbirds/resotone/commit/f7bf074629c6ace36c340d30b5b14d3b732b1757)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **components:** per-project components stored with row-level security ([52f8fa8](https://github.com/30blackbirds/resotone/commit/52f8fa85e79fc9395974fb317cb013f5fa0ed148)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **content:** defaults on create, removed values kept on save ([1f27f2b](https://github.com/30blackbirds/resotone/commit/1f27f2b858fe3c1f73bdc340a98f4ab47498f0a7)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **schema:** check a draft without required, and code the publish refusal ([0c97a2d](https://github.com/30blackbirds/resotone/commit/0c97a2d7b90cfde208eeb2c0b319b0317380f686)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **schema:** component model with field types, rules and settings checks ([7b646e1](https://github.com/30blackbirds/resotone/commit/7b646e193b8734860d8bbabf11f77a6fa8e1d2ad)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)
* **studio:** show what keeps a document from being published ([0e61e6a](https://github.com/30blackbirds/resotone/commit/0e61e6a718780dc9981690e55d89197cfd100bee)), closes [#319](https://github.com/30blackbirds/resotone/issues/319)

# [3.13.0](https://github.com/30blackbirds/resotone/compare/v3.12.0...v3.13.0) (2026-12-21)


### Bug Fixes

* **media:** spell æ, ø and å out as ae, oe and aa in tag names ([95dd948](https://github.com/30blackbirds/resotone/commit/95dd94860c955f381a52dd6c15a7da90943f898a))


### Features

* **media:** folders, file details, focus point, usage, replace and search ([6714f3b](https://github.com/30blackbirds/resotone/commit/6714f3badc2df1ead5811e8cf92907a6c29b0c70))
* **media:** store file tags in the shared tag shape ([743396a](https://github.com/30blackbirds/resotone/commit/743396a7fad73d301d07947aa90a09dda1198869)), closes [#323](https://github.com/30blackbirds/resotone/issues/323)
* **studio:** let the shell open the media library's file picker ([6fb2d6e](https://github.com/30blackbirds/resotone/commit/6fb2d6eb0fac0fb95baec600313e2940db6d4280))
* **studio:** media library components and file picker API ([d45f9d0](https://github.com/30blackbirds/resotone/commit/d45f9d0769d23c1f12b77b3768799ff74b284f26))

# [3.12.0](https://github.com/30blackbirds/resotone/compare/v3.11.0...v3.12.0) (2026-12-20)


### Bug Fixes

* **accounts:** a new password or address ends every outstanding link ([bf6914b](https://github.com/30blackbirds/resotone/commit/bf6914bfe0e91e0743a466d429e32a86978208b6)), closes [#317](https://github.com/30blackbirds/resotone/issues/317) [#316](https://github.com/30blackbirds/resotone/issues/316)
* **accounts:** ask for the current password when the address changes ([6ecaa09](https://github.com/30blackbirds/resotone/commit/6ecaa09bd54c3135f04f3e8e13001adfa5d22a55)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **accounts:** confirming an account chooses its password ([c49e40e](https://github.com/30blackbirds/resotone/commit/c49e40e615c14dcc0dc27610fbcfebaf341ada7e)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **studio:** keep the invitation form until it has answered ([3643474](https://github.com/30blackbirds/resotone/commit/364347465e4ae586610e065c3c9f2985d5eef959)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)


### Features

* **accounts:** sign up, sign in, mailed links and sessions ([3967b57](https://github.com/30blackbirds/resotone/commit/3967b57b6d2f364c55e74e526e6e5b283c241be6)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **config:** settings for accounts and mail, checked at start-up ([f8e6c65](https://github.com/30blackbirds/resotone/commit/f8e6c65487942685c1a7304f15b889126d52afee)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **db:** tables for accounts, links, sessions, rate limits and mail ([b2d441e](https://github.com/30blackbirds/resotone/commit/b2d441ec67018ce002602b11b8d233068d7b0f62)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **deploy:** accounts and mail in compose; single sign-on optional ([85ec866](https://github.com/30blackbirds/resotone/commit/85ec866812ea756b8d53da507c3ca21c0022257f)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **mail:** a durable outbox and an SMTP sender ([96dd29c](https://github.com/30blackbirds/resotone/commit/96dd29cd4e63a6f6dfd5574867011fc1da1b0740)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **orgs:** invitation links ([ae8b426](https://github.com/30blackbirds/resotone/commit/ae8b426d542c7b417a275ef4a8c2721edc445088)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **studio:** grundtone as the design system, under the Studio theme ([c7e361b](https://github.com/30blackbirds/resotone/commit/c7e361b91da28ce6c5477058888a44a722cbc50f)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **studio:** name the support address when no reset link can be sent ([a4a8c18](https://github.com/30blackbirds/resotone/commit/a4a8c180017a6b28bdf49a240467ac42c7d2c12e)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **studio:** sign in with a Resotone account on the editor's server ([32ea77f](https://github.com/30blackbirds/resotone/commit/32ea77fbb7aad1cd455f2b42b78a152a7a6a51ad)), closes [#316](https://github.com/30blackbirds/resotone/issues/316)
* **studio:** sign-in, account and invitation screens ([99c9392](https://github.com/30blackbirds/resotone/commit/99c93923825803ed68edd6bf9ac5a6e8d7f5ad0f)), closes [#fragment](https://github.com/30blackbirds/resotone/issues/fragment) [#316](https://github.com/30blackbirds/resotone/issues/316)

# [3.11.0](https://github.com/30blackbirds/resotone/compare/v3.10.0...v3.11.0) (2026-12-19)


### Bug Fixes

* **orgs:** fail closed on an unscoped query, and let invitees read names ([5b877cd](https://github.com/30blackbirds/resotone/commit/5b877cdcbccf5ff2a9e9f3df2e0fbf758b5c4143)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)


### Features

* **api:** routes for organisations, projects, members and invitations ([d5033b0](https://github.com/30blackbirds/resotone/commit/d5033b02633b003239f1b526e41b1c7c57ee7a17)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **app:** wire organisations into the server and the admin commands ([7ed1d09](https://github.com/30blackbirds/resotone/commit/7ed1d09d2a4ffd3d91717d70865525995e1fea96)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **auth:** add the developer project role between publisher and admin ([e6c046b](https://github.com/30blackbirds/resotone/commit/e6c046be03efff1188fa6d9c7cd6117a31e07b1d)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **auth:** pick the project per request with X-Resotone-Project ([a2861f6](https://github.com/30blackbirds/resotone/commit/a2861f6112b9079c6765e149da3e1cba58d254f6)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **delivery:** serve nothing and dispatch nothing for a deleted project ([7de0e8f](https://github.com/30blackbirds/resotone/commit/7de0e8feab6ff4548a4abc7ebe7ac314df182579)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **orgs:** schema for organisations, projects, people and memberships ([b4e46db](https://github.com/30blackbirds/resotone/commit/b4e46dbc2ca148f0a3f610e9d239748f1dde088a)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **orgs:** store for organisations, projects, people and invitations ([5f89f0e](https://github.com/30blackbirds/resotone/commit/5f89f0ee4334b84e15b8c4a61502afe180e61cda)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **orgs:** upgrade existing tenants into a default organisation ([8bbab1a](https://github.com/30blackbirds/resotone/commit/8bbab1a7bba8d8a30178724ece5b1a3a4e0518eb)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **studio:** build the project picker on grundtone ([2a0b470](https://github.com/30blackbirds/resotone/commit/2a0b4703a4268d6f0d88453f8b8eb902db6d7f7e)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)
* **studio:** pick a project from your organisations ([aec790d](https://github.com/30blackbirds/resotone/commit/aec790df8e6188479a7fab174a791fc02b8acfb8)), closes [#313](https://github.com/30blackbirds/resotone/issues/313)


### ACTION REQUIRED

* **orgs:** run `resotone migrate` before starting this release. An
installation with more than one tenant gets no organisation owner from
the upgrade; name one with `resotone admin org-owner` afterwards, or
nobody can manage the organisation.

# [3.10.0](https://github.com/30blackbirds/resotone/compare/v3.9.0...v3.10.0) (2026-12-18)


### Features

* **observability:** optional Sentry error capture for the server ([#312](https://github.com/30blackbirds/resotone/issues/312)) ([133d9ba](https://github.com/30blackbirds/resotone/commit/133d9ba7f080fe6264fc6a014713aece83763e58)), closes [#311](https://github.com/30blackbirds/resotone/issues/311)

# [3.9.0](https://github.com/30blackbirds/resotone/compare/v3.8.0...v3.9.0) (2026-12-18)


### Features

* **studio:** switch project through the provider's account choice ([#310](https://github.com/30blackbirds/resotone/issues/310)) ([964fdbe](https://github.com/30blackbirds/resotone/commit/964fdbe3592649a52712c9de068ed5628df43b9a))

# [3.8.0](https://github.com/30blackbirds/resotone/compare/v3.7.1...v3.8.0) (2026-12-17)


### Features

* invite members by email with a role ([#309](https://github.com/30blackbirds/resotone/issues/309)) ([40fe72d](https://github.com/30blackbirds/resotone/commit/40fe72d149cf361b17fba36f7b8fb828d78e9152))

## [3.7.1](https://github.com/30blackbirds/resotone/compare/v3.7.0...v3.7.1) (2026-12-17)


### Bug Fixes

* **studio:** read email and name from UserInfo when the ID token lacks them ([#308](https://github.com/30blackbirds/resotone/issues/308)) ([cba9c0d](https://github.com/30blackbirds/resotone/commit/cba9c0dfa5053a3b4153979cb5ff8cac2b3f9e84)), closes [#307](https://github.com/30blackbirds/resotone/issues/307)

# [3.7.0](https://github.com/30blackbirds/resotone/compare/v3.6.6...v3.7.0) (2026-12-15)


### Bug Fixes

* **cla:** let the prose of the corporate register be edited ([#297](https://github.com/30blackbirds/resotone/issues/297)) ([fffe68e](https://github.com/30blackbirds/resotone/commit/fffe68e69df1eaddc34b8c6d9b3502af1bd39feb)), closes [#295](https://github.com/30blackbirds/resotone/issues/295)
* **compose:** mount the postgres volume at /var/lib/postgresql for postgres 18 ([#219](https://github.com/30blackbirds/resotone/issues/219)) ([fac3201](https://github.com/30blackbirds/resotone/commit/fac3201add1643b25304f2eba3d413af1e1ed65f))
* **deps:** patch net/http and mime/multipart advisories in CI and the image ([#292](https://github.com/30blackbirds/resotone/issues/292)) ([e503e2d](https://github.com/30blackbirds/resotone/commit/e503e2d44fad3d6e45d24aaeaeede119a9ce5c6c)), closes [#291](https://github.com/30blackbirds/resotone/issues/291) [#291](https://github.com/30blackbirds/resotone/issues/291) [#288](https://github.com/30blackbirds/resotone/issues/288)
* **docker:** ship the asset directory owned by nonroot ([#276](https://github.com/30blackbirds/resotone/issues/276)) ([35576a1](https://github.com/30blackbirds/resotone/commit/35576a1a6ffd8bf7b928fd6eb0eadb81ba48c073)), closes [#275](https://github.com/30blackbirds/resotone/issues/275)
* **studio:** verify the ID token signature against the provider's JWKS ([#230](https://github.com/30blackbirds/resotone/issues/230)) ([62015bc](https://github.com/30blackbirds/resotone/commit/62015bc5e23876b406e88f5c08b158321269531d))


### chore

* **deps:** bump postgres from 18-alpine to 19-alpine ([#269](https://github.com/30blackbirds/resotone/issues/269)) ([b878c75](https://github.com/30blackbirds/resotone/commit/b878c75e9f2d344b2b432e212a2dc9316480c16f))


### Code Refactoring

* **db:** rename the database roles to resotone_migrator and resotone_app ([#222](https://github.com/30blackbirds/resotone/issues/222)) ([94e8b05](https://github.com/30blackbirds/resotone/commit/94e8b0592173d986f2df25a30767b617d4c70440))


### Continuous Integration

* **release:** gate the App key in the release environment ([#301](https://github.com/30blackbirds/resotone/issues/301)) ([e2123d9](https://github.com/30blackbirds/resotone/commit/e2123d9386c2b950fcfe90572d01e092d9a3237e)), closes [#300](https://github.com/30blackbirds/resotone/issues/300)


### Documentation

* describe users, roles, standalone OIDC and personal data ([#229](https://github.com/30blackbirds/resotone/issues/229)) ([676cc5b](https://github.com/30blackbirds/resotone/commit/676cc5bf7a8be76c1095bfd7f9fabb9c10b07a26))


### Features

* **api:** add admin routes to manage users, roles and status ([#228](https://github.com/30blackbirds/resotone/issues/228)) ([77d2603](https://github.com/30blackbirds/resotone/commit/77d2603f0e8f9296d645ea3ab29aba5258c6471f))
* **api:** patch part of a document, with an optional version check ([#252](https://github.com/30blackbirds/resotone/issues/252)) ([dffb00f](https://github.com/30blackbirds/resotone/commit/dffb00f6b60ebbad6c80f6f41e463ce99bf3a8e3)), closes [#249](https://github.com/30blackbirds/resotone/issues/249)
* **auth:** add API keys for non-interactive clients of the editor API ([#255](https://github.com/30blackbirds/resotone/issues/255)) ([91a25f2](https://github.com/30blackbirds/resotone/commit/91a25f23cba370b547e80d8751f96f8f8262feb2)), closes [#253](https://github.com/30blackbirds/resotone/issues/253)
* **auth:** resolve the role from Resotone's own users at login ([#224](https://github.com/30blackbirds/resotone/issues/224)) ([8201b73](https://github.com/30blackbirds/resotone/commit/8201b73fc80ab40c8f8029b791dcc79fe1c3cd5e))
* **cmd:** add resotone admin grant to bootstrap the first admin ([#227](https://github.com/30blackbirds/resotone/issues/227)) ([1e4764e](https://github.com/30blackbirds/resotone/commit/1e4764ec5d3bffa27f4cd5102e327a888947d84c))
* **db:** add tenant-scoped users and user_roles tables ([#223](https://github.com/30blackbirds/resotone/issues/223)) ([7a8d0c7](https://github.com/30blackbirds/resotone/commit/7a8d0c7943df9e25d118672a8129741b9ec603a6))
* **delivery:** deliver asset id and field-level alt on image fields ([#251](https://github.com/30blackbirds/resotone/issues/251)) ([794f5f8](https://github.com/30blackbirds/resotone/commit/794f5f815e9caf065b362190e2f4c9839291eb73)), closes [#250](https://github.com/30blackbirds/resotone/issues/250)
* **delivery:** expand any reference field with expand= ([#246](https://github.com/30blackbirds/resotone/issues/246)) ([5b30855](https://github.com/30blackbirds/resotone/commit/5b30855c0dc9da1c084af286cedb6627fd87198a)), closes [#243](https://github.com/30blackbirds/resotone/issues/243)
* **delivery:** filter, sort, offset paging and total on the list ([#240](https://github.com/30blackbirds/resotone/issues/240)) ([b387d8b](https://github.com/30blackbirds/resotone/commit/b387d8bba43baf34cb0a2b11b22c783fe5569cf6)), closes [#238](https://github.com/30blackbirds/resotone/issues/238)
* **delivery:** select fields with fields= on lists and documents ([#242](https://github.com/30blackbirds/resotone/issues/242)) ([8d998c0](https://github.com/30blackbirds/resotone/commit/8d998c02ebead229e151f2e961ee1c1087011ccd)), closes [#241](https://github.com/30blackbirds/resotone/issues/241)
* **mcp:** add resotone mcp, an MCP server for agents over stdio ([#274](https://github.com/30blackbirds/resotone/issues/274)) ([247b9e2](https://github.com/30blackbirds/resotone/commit/247b9e291c9cc6be3f934cd340810262f43d5a9e)), closes [#273](https://github.com/30blackbirds/resotone/issues/273) [#273](https://github.com/30blackbirds/resotone/issues/273)
* **media:** accept AVIF uploads, answer an oversized file with 413 ([#278](https://github.com/30blackbirds/resotone/issues/278)) ([414dde6](https://github.com/30blackbirds/resotone/commit/414dde65d1c50b69e005add6994bbe458d05c874)), closes [#277](https://github.com/30blackbirds/resotone/issues/277)
* **media:** add a srcset hint to delivered images and document /media rewrites ([#272](https://github.com/30blackbirds/resotone/issues/272)) ([07e0dcc](https://github.com/30blackbirds/resotone/commit/07e0dcc1949181388dec8ba6fd960d7e4cb0d8e2)), closes [#271](https://github.com/30blackbirds/resotone/issues/271)
* **media:** cache image variants on disk with a size cap ([#270](https://github.com/30blackbirds/resotone/issues/270)) ([ff4658b](https://github.com/30blackbirds/resotone/commit/ff4658b1f54a30c247b1d765154a200ed722992b)), closes [#266](https://github.com/30blackbirds/resotone/issues/266)
* **media:** resize, crop and re-encode images on the public asset route ([#265](https://github.com/30blackbirds/resotone/issues/265)) ([ef9364c](https://github.com/30blackbirds/resotone/commit/ef9364c8b52c1a9a710119a800f9606c9a702782)), closes [#262](https://github.com/30blackbirds/resotone/issues/262)
* **schema:** add an opt-in demo pack (band, album, tour) and a seed script ([#282](https://github.com/30blackbirds/resotone/issues/282)) ([2f39a83](https://github.com/30blackbirds/resotone/commit/2f39a833de2c910f07ece7315a8f1ca90554580e)), closes [#281](https://github.com/30blackbirds/resotone/issues/281)
* **schema:** add date, datetime, url and enum field kinds ([#234](https://github.com/30blackbirds/resotone/issues/234)) ([732b602](https://github.com/30blackbirds/resotone/commit/732b60298704a7b428364eb3ae0994c4762a7534)), closes [#233](https://github.com/30blackbirds/resotone/issues/233)
* **schema:** add mediaEmbed field kind and media_embed block ([#248](https://github.com/30blackbirds/resotone/issues/248)) ([2516419](https://github.com/30blackbirds/resotone/commit/25164191bb059df98b14a00a79fe1f48c5c505bc)), closes [#247](https://github.com/30blackbirds/resotone/issues/247)
* **schema:** add singleton types with one document at a fixed slug ([#245](https://github.com/30blackbirds/resotone/issues/245)) ([5b2ef7f](https://github.com/30blackbirds/resotone/commit/5b2ef7f1b290f35a79aeaad14d8fcf4fc4effa8f)), closes [#244](https://github.com/30blackbirds/resotone/issues/244)
* **schema:** allow arrays of strings, optionally limited to options ([#236](https://github.com/30blackbirds/resotone/issues/236)) ([f1eed24](https://github.com/30blackbirds/resotone/commit/f1eed244277f55439545ba7c66816446326873cf)), closes [#235](https://github.com/30blackbirds/resotone/issues/235)
* **schema:** give array-of-object items a stable _key ([#239](https://github.com/30blackbirds/resotone/issues/239)) ([78bffec](https://github.com/30blackbirds/resotone/commit/78bffecce8f158e4dcf4c04bd4fb597cae456bff)), closes [#237](https://github.com/30blackbirds/resotone/issues/237)
* **studio:** rebuild the shell, editor and settings to the design prototype ([#286](https://github.com/30blackbirds/resotone/issues/286)) ([df8fac4](https://github.com/30blackbirds/resotone/commit/df8fac405df138df54857883f7e9df3098bfdc6a)), closes [#285](https://github.com/30blackbirds/resotone/issues/285)
* **webhooks:** add per-tenant webhook targets, admin only ([#257](https://github.com/30blackbirds/resotone/issues/257)) ([c21d2ae](https://github.com/30blackbirds/resotone/commit/c21d2aec354b32612fcd36b86e37fcb1d259a2c5)), closes [#254](https://github.com/30blackbirds/resotone/issues/254)
* **webhooks:** record content change events and queue their delivery ([#259](https://github.com/30blackbirds/resotone/issues/259)) ([0a87558](https://github.com/30blackbirds/resotone/commit/0a8755808ece9c90d67501a76dc2f6f02ab302b4)), closes [#258](https://github.com/30blackbirds/resotone/issues/258)
* **webhooks:** send a test event, add a repository_dispatch body, and document it ([#264](https://github.com/30blackbirds/resotone/issues/264)) ([9503922](https://github.com/30blackbirds/resotone/commit/950392260bc4d7cfca06f2f4c4a924efc810d360)), closes [#263](https://github.com/30blackbirds/resotone/issues/263)
* **webhooks:** send only to public https addresses, and start sending ([#261](https://github.com/30blackbirds/resotone/issues/261)) ([36d65c8](https://github.com/30blackbirds/resotone/commit/36d65c82c1f418684a3ae9c63f6ca68573290e7d)), closes [#260](https://github.com/30blackbirds/resotone/issues/260)


### ACTION REQUIRED

* **deps:** PostgreSQL 19 does not start on a data directory written by PostgreSQL 18. Before pulling this compose.yml onto an existing deployment, dump the database with the 18 image (pg_dump or pg_dumpall), then start 19 on an empty volume and restore the dump, or run pg_upgrade. A fresh install needs nothing.
* **release:** store SEMANTIC_RELEASE_APP_PRIVATE_KEY as an environment secret in the
`release` environment. Neither the repository nor the organization exposes it today, so the
App-token mint keeps falling back to GITHUB_TOKEN until it is there. Adding it at repository
or organization level instead would let any branch's workflow read it again.
* before upgrading, assign roles inside Resotone or set
RESONANS_ROLE_CLAIM_GRANTS=1. Until then every user, including existing
editors, has no role and gets 403. Assigning a first admin arrives in the
next change.

* test(app): let the RLS production cell use the claim opt-in

The cell measures row level security with a viewer token and no stored
assignment. Roles now come from Resotone's own users, so without the
opt-in that token is 403 and 'another tenant lists 0' would pass without
the policy being asked. Set RESONANS_ROLE_CLAIM_GRANTS=1 for the final
part of the cell and require 200 with 0 documents for the other tenant.

* feat(cmd): add `resotone admin grant` to bootstrap the first admin

No role is assigned by default and only an admin can assign one, so the
operator needs a way in that is not an open registration window. `resotone
admin grant --issuer URL --sub SUB --tenant UUID` makes that identity an
admin of the tenant, creating the user record first if they have not
logged in yet. It runs against DATABASE_URL like the other one-shots, so
whoever can run it already controls the install.

Issuer defaults to RESONANS_JWT_ISSUER and tenant to RESONANS_TENANT_ID,
so a single-tenant install passes only --sub. Idempotent: a repeat run
changes nothing and says so (userCreated/roleChanged false). It never
changes a user's status; a disabled user is reported, not re-enabled. The
subject is personal data and is not logged.

Tests: created-on-grant, idempotent repeat, login resolves the granted
role, grant stays in its tenant and issuer, disabled stays disabled,
refused inputs, and argument checks before any connection.

* feat(api): add admin routes to manage users, roles and status

Seven admin-only routes under /api/v1/users: list, get, export, assign a
role, disable, enable and erase. The reads are admin-only too, since they
carry personal data (subject, name, email); the route-table test now says
so instead of treating every GET as viewer.

The tenant is always the verified actor's, never a parameter or header; a
user of another tenant answers exactly like a nonexistent id (404).
Last-admin protection: demoting, disabling or erasing the tenant's last
active admin is 409. The check locks every active admin's role row, so two
admins demoting each other at once cannot leave none (without the lock the
concurrent cell ends with zero admins). Disabled admins do not count.

Erase pseudonymises: issuer, subject, name and email are replaced, the role
is removed and the user is disabled for good; the row stays so references
keep resolving. Idempotent. Logging in again at the provider creates a new
user without a role. Admin actions are logged by user id only.

Tests: unit (admin-only for every lower role with a positive control, the
tenant comes only from the actor, role validation, error mapping, 501
without a store) and integration against Postgres as a non-bypass role
(cross-tenant list/get/role/disable/erase, end to end over HTTP;
last-admin rules; concurrent demotions; erase leaves no trace of the
person). OpenAPI documents the routes.

* docs: describe users, roles, standalone OIDC and personal data

Resotone now stores users and assigns roles itself, so every place that
said it keeps no users is updated: the README feature list and its login
section, .env.example, the OpenAPI description, the CLAUDE.md layout, and
ADR 0001, whose section 5 is marked superseded with an amendment instead
of being rewritten (the two remaining "no users" phrases are that history).

New in the README: users and roles, the first admin command, the admin API,
the precedence rule between the assignment in Resotone and the provider's
role claim (with the opt-in and a table), what Resotone asks of any OIDC
provider (checked against the code, including the limits: JWT access
tokens only, top-level claims only, name and email often absent from the
access token), and a personal-data section: every stored field, where it
comes from, what is and is not logged or traced, disable versus erase,
export and retention. Content carries no author, which the section states.
* if you upgrade from a release that took the role only from
the token, assign roles inside Resotone (`resotone admin grant`) or set
RESONANS_ROLE_CLAIM_GRANTS=1 before upgrading; until then every editor
gets 403.

* test(app): run admin grant against a real database

The integration job's coverage floor for internal/app fell to 90.0% against
92 because AdminGrant was only exercised up to its argument checks. Run it
end to end: the first admin is created without a prior login, a repeat is a
no-op, the grant stays in its tenant, and issuer and tenant default from the
single-tenant environment.

* feat(auth): keep only a verified email; pin identity to the access token

Resotone sends no email and verifies none, so it trusts the provider: the
email claim is kept only when the token carries email_verified = true
(boolean or the string true). A missing claim counts as unverified. Exactly
RESONANS_REQUIRE_EMAIL_VERIFIED=0 turns the requirement off; the stored
address is then unverified. Role assignment is by issuer and sub and never
needs an email.

Identity (issuer, sub, name, email, tenant) is read only from the verified
access token. A comment says so and a test proves it: headers, query
parameters, a body and a forwarded ID token naming another subject change
nothing, and dev mode never consults the user store.

Also rewords comments in internal/auth that referred to other services and
internal decision labels; comments only.

* docs: explain verified email and that identity comes from the access token

* docs: put the role upgrade step first in the upgrade notes
* **api:** before upgrading, assign roles inside Resotone or set
RESONANS_ROLE_CLAIM_GRANTS=1. Until then every user, including existing
editors, has no role and gets 403. Assigning a first admin arrives in the
next change.

* test(app): let the RLS production cell use the claim opt-in

The cell measures row level security with a viewer token and no stored
assignment. Roles now come from Resotone's own users, so without the
opt-in that token is 403 and 'another tenant lists 0' would pass without
the policy being asked. Set RESONANS_ROLE_CLAIM_GRANTS=1 for the final
part of the cell and require 200 with 0 documents for the other tenant.

* feat(cmd): add `resotone admin grant` to bootstrap the first admin

No role is assigned by default and only an admin can assign one, so the
operator needs a way in that is not an open registration window. `resotone
admin grant --issuer URL --sub SUB --tenant UUID` makes that identity an
admin of the tenant, creating the user record first if they have not
logged in yet. It runs against DATABASE_URL like the other one-shots, so
whoever can run it already controls the install.

Issuer defaults to RESONANS_JWT_ISSUER and tenant to RESONANS_TENANT_ID,
so a single-tenant install passes only --sub. Idempotent: a repeat run
changes nothing and says so (userCreated/roleChanged false). It never
changes a user's status; a disabled user is reported, not re-enabled. The
subject is personal data and is not logged.

Tests: created-on-grant, idempotent repeat, login resolves the granted
role, grant stays in its tenant and issuer, disabled stays disabled,
refused inputs, and argument checks before any connection.

* feat(api): add admin routes to manage users, roles and status

Seven admin-only routes under /api/v1/users: list, get, export, assign a
role, disable, enable and erase. The reads are admin-only too, since they
carry personal data (subject, name, email); the route-table test now says
so instead of treating every GET as viewer.

The tenant is always the verified actor's, never a parameter or header; a
user of another tenant answers exactly like a nonexistent id (404).
Last-admin protection: demoting, disabling or erasing the tenant's last
active admin is 409. The check locks every active admin's role row, so two
admins demoting each other at once cannot leave none (without the lock the
concurrent cell ends with zero admins). Disabled admins do not count.

Erase pseudonymises: issuer, subject, name and email are replaced, the role
is removed and the user is disabled for good; the row stays so references
keep resolving. Idempotent. Logging in again at the provider creates a new
user without a role. Admin actions are logged by user id only.

Tests: unit (admin-only for every lower role with a positive control, the
tenant comes only from the actor, role validation, error mapping, 501
without a store) and integration against Postgres as a non-bypass role
(cross-tenant list/get/role/disable/erase, end to end over HTTP;
last-admin rules; concurrent demotions; erase leaves no trace of the
person). OpenAPI documents the routes.

* test(app): run admin grant against a real database

The integration job's coverage floor for internal/app fell to 90.0% against
92 because AdminGrant was only exercised up to its argument checks. Run it
end to end: the first admin is created without a prior login, a repeat is a
no-op, the grant stays in its tenant, and issuer and tenant default from the
single-tenant environment.

* feat(auth): keep only a verified email; pin identity to the access token

Resotone sends no email and verifies none, so it trusts the provider: the
email claim is kept only when the token carries email_verified = true
(boolean or the string true). A missing claim counts as unverified. Exactly
RESONANS_REQUIRE_EMAIL_VERIFIED=0 turns the requirement off; the stored
address is then unverified. Role assignment is by issuer and sub and never
needs an email.

Identity (issuer, sub, name, email, tenant) is read only from the verified
access token. A comment says so and a test proves it: headers, query
parameters, a body and a forwarded ID token naming another subject change
nothing, and dev mode never consults the user store.

Also rewords comments in internal/auth that referred to other services and
internal decision labels; comments only.
* **cmd:** before upgrading, assign roles inside Resotone or set
RESONANS_ROLE_CLAIM_GRANTS=1. Until then every user, including existing
editors, has no role and gets 403. Assigning a first admin arrives in the
next change.

* test(app): let the RLS production cell use the claim opt-in

The cell measures row level security with a viewer token and no stored
assignment. Roles now come from Resotone's own users, so without the
opt-in that token is 403 and 'another tenant lists 0' would pass without
the policy being asked. Set RESONANS_ROLE_CLAIM_GRANTS=1 for the final
part of the cell and require 200 with 0 documents for the other tenant.

* feat(cmd): add `resotone admin grant` to bootstrap the first admin

No role is assigned by default and only an admin can assign one, so the
operator needs a way in that is not an open registration window. `resotone
admin grant --issuer URL --sub SUB --tenant UUID` makes that identity an
admin of the tenant, creating the user record first if they have not
logged in yet. It runs against DATABASE_URL like the other one-shots, so
whoever can run it already controls the install.

Issuer defaults to RESONANS_JWT_ISSUER and tenant to RESONANS_TENANT_ID,
so a single-tenant install passes only --sub. Idempotent: a repeat run
changes nothing and says so (userCreated/roleChanged false). It never
changes a user's status; a disabled user is reported, not re-enabled. The
subject is personal data and is not logged.

Tests: created-on-grant, idempotent repeat, login resolves the granted
role, grant stays in its tenant and issuer, disabled stays disabled,
refused inputs, and argument checks before any connection.

* test(app): run admin grant against a real database

The integration job's coverage floor for internal/app fell to 90.0% against
92 because AdminGrant was only exercised up to its argument checks. Run it
end to end: the first admin is created without a prior login, a repeat is a
no-op, the grant stays in its tenant, and issuer and tenant default from the
single-tenant environment.

* feat(auth): keep only a verified email; pin identity to the access token

Resotone sends no email and verifies none, so it trusts the provider: the
email claim is kept only when the token carries email_verified = true
(boolean or the string true). A missing claim counts as unverified. Exactly
RESONANS_REQUIRE_EMAIL_VERIFIED=0 turns the requirement off; the stored
address is then unverified. Role assignment is by issuer and sub and never
needs an email.

Identity (issuer, sub, name, email, tenant) is read only from the verified
access token. A comment says so and a test proves it: headers, query
parameters, a body and a forwarded ID token naming another subject change
nothing, and dev mode never consults the user store.

Also rewords comments in internal/auth that referred to other services and
internal decision labels; comments only.
* **auth:** before upgrading, assign roles inside Resotone or set
RESONANS_ROLE_CLAIM_GRANTS=1. Until then every user, including existing
editors, has no role and gets 403. Assigning a first admin arrives in the
next change.

* test(app): let the RLS production cell use the claim opt-in

The cell measures row level security with a viewer token and no stored
assignment. Roles now come from Resotone's own users, so without the
opt-in that token is 403 and 'another tenant lists 0' would pass without
the policy being asked. Set RESONANS_ROLE_CLAIM_GRANTS=1 for the final
part of the cell and require 200 with 0 documents for the other tenant.

* feat(auth): keep only a verified email; pin identity to the access token

Resotone sends no email and verifies none, so it trusts the provider: the
email claim is kept only when the token carries email_verified = true
(boolean or the string true). A missing claim counts as unverified. Exactly
RESONANS_REQUIRE_EMAIL_VERIFIED=0 turns the requirement off; the stored
address is then unverified. Role assignment is by issuer and sub and never
needs an email.

Identity (issuer, sub, name, email, tenant) is read only from the verified
access token. A comment says so and a test proves it: headers, query
parameters, a body and a forwarded ID token naming another subject change
nothing, and dev mode never consults the user store.

Also rewords comments in internal/auth that referred to other services and
internal decision labels; comments only.
* **db:** on an existing database, rename the roles once before starting this version:
alter role resonans_migrator rename to resotone_migrator;
alter role resonans_app rename to resotone_app;
Then set both passwords again if a login fails, and point DATABASE_URL at the new names.
See Upgrading in the README.

## [3.6.6](https://github.com/30blackbirds/resotone/compare/v3.6.5...v3.6.6) (2026-11-16)


### Bug Fixes

* **deps:** bump otel family to 1.47.x ([#212](https://github.com/30blackbirds/resotone/issues/212)) ([d52d229](https://github.com/30blackbirds/resotone/commit/d52d229c9f13bec815f17fac132046e7a7ac6d89))

## [3.6.5](https://github.com/30blackbirds/resotone/compare/v3.6.4...v3.6.5) (2026-11-12)


### Bug Fixes

* **deps:** bump golang.org/x/crypto to v0.59.0 ([#208](https://github.com/30blackbirds/resotone/issues/208)) ([6b0dc00](https://github.com/30blackbirds/resotone/commit/6b0dc00275b25f767c423fcb0fde16e8b8a94c3d))

## [3.6.4](https://github.com/30blackbirds/resotone/compare/v3.6.3...v3.6.4) (2026-11-12)


### Bug Fixes

* **deps:** pin build images to golang 1.27.4-alpine ([c5378f4](https://github.com/30blackbirds/resotone/commit/c5378f4117f448c599065056bbadf3690fae8706))

## [3.6.3](https://github.com/30blackbirds/resotone/compare/v3.6.2...v3.6.3) (2026-11-12)


### Bug Fixes

* **seed:** reuse assets on re-run and store sanitized bodies ([31ce866](https://github.com/30blackbirds/resotone/commit/31ce866266193b09ca7248cdc2695319dcf54faf))

## [3.6.2](https://github.com/30blackbirds/resotone/compare/v3.6.1...v3.6.2) (2026-11-11)


### Bug Fixes

* **delivery:** hash the served body into the ETag, so a binned or restored asset revalidates ([cb00d0d](https://github.com/30blackbirds/resotone/commit/cb00d0db37c3765d557eaeb0c6c6d18e4f6028c7))

## [3.6.1](https://github.com/30blackbirds/resotone/compare/v3.6.0...v3.6.1) (2026-11-11)


### Bug Fixes

* **deps:** build on go 1.26.11 for the net/http fix in GO-2026-6859 ([45b444c](https://github.com/30blackbirds/resotone/commit/45b444c239b6cacbbcd030a919f7a966439f4b49))

# [3.6.0](https://github.com/30blackbirds/resotone/compare/v3.5.0...v3.6.0) (2026-11-10)


### Features

* **delivery:** give catalog pages a weak ETag and answer If-None-Match with 304 ([55b22f0](https://github.com/30blackbirds/resotone/commit/55b22f07e2484708715b646ed0e6f1b89257fe0f))

# [3.5.0](https://github.com/30blackbirds/resotone/compare/v3.4.0...v3.5.0) (2026-11-10)


### Features

* **delivery:** serve a published document by id at /delivery/v1/by-id/{type}/{id} ([f859956](https://github.com/30blackbirds/resotone/commit/f859956cbc833b0aa3bffcac27745c74220c0e22))

# [3.4.0](https://github.com/30blackbirds/resotone/compare/v3.3.1...v3.4.0) (2026-11-10)


### Bug Fixes

* **delivery:** pick the same locale on every request when both are missing ([7fcc975](https://github.com/30blackbirds/resotone/commit/7fcc97545131c9de6de9fe3a4c35c5fef4261d33))


### Features

* **delivery:** page the catalog with ?limit and an opaque nextCursor ([347343b](https://github.com/30blackbirds/resotone/commit/347343bdc8e05e53df01d90c7f8e48152e285c96))

## [3.3.1](https://github.com/30blackbirds/resotone/compare/v3.3.0...v3.3.1) (2026-11-09)


### Bug Fixes

* **auth:** pin and harden the delivery auth gate ([70171ba](https://github.com/30blackbirds/resotone/commit/70171baf6448880af6f6377a9f97e4d52fc54f62))

# [3.3.0](https://github.com/30blackbirds/resotone/compare/v3.2.2...v3.3.0) (2026-11-08)


### Features

* **studio:** add a setting that makes logout fail when the provider offers no logout ([e9e6cdf](https://github.com/30blackbirds/resotone/commit/e9e6cdf4045857f436ce0f67f9597c454fc462f6))

## [3.2.2](https://github.com/30blackbirds/resotone/compare/v3.2.1...v3.2.2) (2026-11-08)


### Bug Fixes

* **studio:** end the provider session on logout, and say so when it does not ([#178](https://github.com/30blackbirds/resotone/issues/178)) ([7edc032](https://github.com/30blackbirds/resotone/commit/7edc032eb676b96a9a0592117d0c98b184c80daf))

## [3.2.1](https://github.com/30blackbirds/resotone/compare/v3.2.0...v3.2.1) (2026-11-08)


### Bug Fixes

* **studio:** resolve the post-login redirect target against the editor origin ([#176](https://github.com/30blackbirds/resotone/issues/176)) ([ed5d82e](https://github.com/30blackbirds/resotone/commit/ed5d82e8f554e936fafe5ac0d50b1e6958152878))

# [3.2.0](https://github.com/30blackbirds/resotone/compare/v3.1.0...v3.2.0) (2026-11-03)


### Bug Fixes

* **compose:** wait for Postgres over TCP, and test the published images ([5a52e21](https://github.com/30blackbirds/resotone/commit/5a52e2120d8497fa489226e17a83386751902e9e))
* **deps:** nuxt 4.6.4 and node-forge 1.4.2 close 32 of 42 Dependabot alerts ([024ea81](https://github.com/30blackbirds/resotone/commit/024ea812dce8ad5856742e465344c3dba2a3ffae))


### Features

* **delivery:** make the default locale configurable ([307b556](https://github.com/30blackbirds/resotone/commit/307b55611c18ba66b9f89558efd370d314c64de1))
* **studio:** default the editor to English and drop 30blackbirds' defaults ([9684669](https://github.com/30blackbirds/resotone/commit/968466914b77dec5dff23039a858a578afeef6fc))


### ACTION REQUIRED

* **studio:** the editor's interface is now English. To keep Danish, set
EDITOR_LOCALE=da, or NUXT_PUBLIC_EDITOR_LOCALE=da outside compose.yml.
* **delivery:** to keep existing dashboards and alerts on the old telemetry
names, set OTEL_SERVICE_NAME=30blackbirds-resotone and OTEL_SERVICE_NAMESPACE=30blackbirds.

# [3.1.0](https://github.com/30blackbirds/resotone/compare/v3.0.2...v3.1.0) (2026-11-03)


### Features

* **compose:** boot the quickstart from source and prove the login on Dex ([#168](https://github.com/30blackbirds/resotone/issues/168)) ([b8f2308](https://github.com/30blackbirds/resotone/commit/b8f2308f2dbf3e522bb7dd8955fe825d735992b5))


### ACTION REQUIRED

* **compose:** compose.yml now publishes on 127.0.0.1. If a proxy on another host
reaches these ports, set BIND_ADDRESS=0.0.0.0.

## [3.0.2](https://github.com/30blackbirds/resotone/compare/v3.0.1...v3.0.2) (2026-10-29)


### Bug Fixes

* **deps:** golang.org/x/net v0.62.0 for GO-2026-6860 and GO-2026-6866 ([183d406](https://github.com/30blackbirds/resotone/commit/183d40625892bbad8a0adf094dac1a648f34bb59))

## [3.0.1](https://github.com/30blackbirds/resotone/compare/v3.0.0...v3.0.1) (2026-10-27)


### Bug Fixes

* **httpapi:** log the cause when the asset list fails ([ada0c6a](https://github.com/30blackbirds/resotone/commit/ada0c6a5dab32cb1ec96f98f2b06e0d621d4dc7a))

# [3.0.0](https://github.com/30blackbirds/resotone/compare/v2.3.0...v3.0.0) (2026-10-26)


* fix(app)!: refuse to serve in production as a role that bypasses RLS ([ee56718](https://github.com/30blackbirds/resotone/commit/ee567183f3399d24fe09861541a9f5e9e74f9ff7))


### ACTION REQUIRED

* before upgrading, check the role in DATABASE_URL with
`select rolsuper, rolbypassrls from pg_roles where rolname = current_user`.
Both must be false; otherwise connect as a role created like
deploy/initdb/10-app-role.sql.

### BREAKING CHANGES

* with NODE_ENV=production, Resonans no longer starts
when DATABASE_URL connects as a SUPERUSER or BYPASSRLS role.

# [2.3.0](https://github.com/30blackbirds/resotone/compare/v2.2.1...v2.3.0) (2026-10-24)


### Features

* **studio:** send an RFC 8707 resource indicator when configured ([cc0ee96](https://github.com/30blackbirds/resotone/commit/cc0ee96c764132b175fe7721c34321947dd3ddc3))

## [2.2.1](https://github.com/30blackbirds/resotone/compare/v2.2.0...v2.2.1) (2026-10-23)


### Bug Fixes

* **deps:** upgrade studio to nuxt 4.6.2 to clear 17 Dependabot alerts ([00c436b](https://github.com/30blackbirds/resotone/commit/00c436b7621657b912b17b64136fe104247366fa))

# [2.2.0](https://github.com/30blackbirds/resotone/compare/v2.1.0...v2.2.0) (2026-10-23)


### Bug Fixes

* **examples:** the 30blackbirds preview drops DOMPurify; Resonans sends live previews already clean ([15e666e](https://github.com/30blackbirds/resotone/commit/15e666e2d1039ebc6606b25731ad1dafdbb73150))
* **sanitize:** one own HTML policy — the API cleans live previews, the editor drops DOMPurify ([48d17fa](https://github.com/30blackbirds/resotone/commit/48d17fa17ba38eeb072ec323f5abd9a7bc927d91))


### Features

* **examples:** live preview in the editor for the 30blackbirds.dk example ([bdded61](https://github.com/30blackbirds/resotone/commit/bdded61b113e50deeafe43c709682fa6e68b7913))

# [2.1.0](https://github.com/30blackbirds/resotone/compare/v2.0.0...v2.1.0) (2026-10-22)


### Bug Fixes

* **settings:** qualify tenant_settings with its schema ([208354d](https://github.com/30blackbirds/resotone/commit/208354d73706909e29d8049ff0200480e53b1f1b))


### Features

* **examples:** 30blackbirds.dk on Resonans, with landing pages and a blog ([db7ad00](https://github.com/30blackbirds/resotone/commit/db7ad00238e63cb8df93c15f2ae58a98a1836841))
* **schema:** landing-page sections — section_header, hero extras, variants ([198bb51](https://github.com/30blackbirds/resotone/commit/198bb51e59c085f2ea43abfcf3932197aa80615b))

# [2.0.0](https://github.com/30blackbirds/resotone/compare/v1.21.8...v2.0.0) (2026-10-22)


* feat(auth)!: log in to the editor with standard OIDC, and enforce roles in the API ([78dcf34](https://github.com/30blackbirds/resotone/commit/78dcf3485dcc2e81951fb679f75c4f6a0fc89929))


### ACTION REQUIRED

* before upgrading, register the editor as a confidential OIDC
client at your provider (redirect URI <editor URL>/auth/callback), make the
provider put an audience and a role into access tokens, and set
RESONANS_JWT_AUDIENCE, RESONANS_ROLE_CLAIM / RESONANS_ROLE_MAP and the editor's
NUXT_OIDC_* values (see .env.example). Upgrading the image alone leaves every
editor locked out with 403.

### BREAKING CHANGES

* the API refuses to start with JWT configured but no
RESONANS_JWT_AUDIENCE, and refuses every request whose token carries no
recognised role. The editor's NUXT_PUBLIC_AUTH_BASE is gone; it now needs
NUXT_OIDC_* settings and a client registered at the provider.

## [1.21.8](https://github.com/30blackbirds/resotone/compare/v1.21.7...v1.21.8) (2026-10-22)


### Bug Fixes

* **deps:** lift npm bundled by the release chain to 11.21.1, closing five advisories ([29a1b64](https://github.com/30blackbirds/resotone/commit/29a1b6466ef42863e0e25fbbff97ea95a2be60ef))
* **go:** move to go 1.26.10 for GO-2026-6809 in crypto/x509 ([07dd52e](https://github.com/30blackbirds/resotone/commit/07dd52e558f137bd3a6e276bd3658b3a7d5b883f))

## [1.21.7](https://github.com/30blackbirds/resotone/compare/v1.21.6...v1.21.7) (2026-10-10)


### Bug Fixes

* **ci:** pin base images as tag@digest so Dependabot lifts the right variant ([#116](https://github.com/30blackbirds/resotone/issues/116)) ([1c7b176](https://github.com/30blackbirds/resotone/commit/1c7b1768cd7680cc20b34b64f2b5e520bb05ca60))

## [1.21.6](https://github.com/30blackbirds/resotone/compare/v1.21.5...v1.21.6) (2026-10-10)


### Bug Fixes

* **studio:** drop the simple-git override that broke the image build on main ([#112](https://github.com/30blackbirds/resotone/issues/112)) ([f26be31](https://github.com/30blackbirds/resotone/commit/f26be318a69389ac9c5b92a82a460cac4449215d))

## [1.21.5](https://github.com/30blackbirds/resotone/compare/v1.21.4...v1.21.5) (2026-10-10)


### Bug Fixes

* **studio:** bump serialize-javascript to 7.1.2, the last reachable advisory ([#109](https://github.com/30blackbirds/resotone/issues/109)) ([8c8f852](https://github.com/30blackbirds/resotone/commit/8c8f852b936e72deb924f3c860bc40109532fc71))

## [1.21.4](https://github.com/30blackbirds/resotone/compare/v1.21.3...v1.21.4) (2026-10-10)


### Bug Fixes

* **studio:** close three critical dev advisories via shell-quote and simple-git 4.0.2 ([#108](https://github.com/30blackbirds/resotone/issues/108)) ([4322410](https://github.com/30blackbirds/resotone/commit/43224105334f8204304b4f942662c4915d19765d))

## [1.21.3](https://github.com/30blackbirds/resotone/compare/v1.21.2...v1.21.3) (2026-10-10)


### Bug Fixes

* **studio:** force source-map-js to 1.2.2, closing a HIGH runtime event-loop DoS ([#107](https://github.com/30blackbirds/resotone/issues/107)) ([d2d21a9](https://github.com/30blackbirds/resotone/commit/d2d21a9493f68b0fdf8ff8647d00d182e3298755))

## [1.21.2](https://github.com/30blackbirds/resotone/compare/v1.21.1...v1.21.2) (2026-10-07)


### Bug Fixes

* **app:** log the NODE_ENV source in every entry point, not just the server ([#103](https://github.com/30blackbirds/resotone/issues/103)) ([33bee53](https://github.com/30blackbirds/resotone/commit/33bee535ddfee4ddb0793a9621b502138d4abb1c))

## [1.21.1](https://github.com/30blackbirds/resotone/compare/v1.21.0...v1.21.1) (2026-10-07)


### Bug Fixes

* **config:** say whether NODE_ENV was declared or defaulted at boot ([#102](https://github.com/30blackbirds/resotone/issues/102)) ([b654f2e](https://github.com/30blackbirds/resotone/commit/b654f2e5663232a8ce0969af9bfa33d2c8b9d4c3))

# [1.21.0](https://github.com/30blackbirds/resotone/compare/v1.20.0...v1.21.0) (2026-10-03)


### Features

* **ci:** arm the two integration cells, and fix the Jenkinsfile that did not compile ([#88](https://github.com/30blackbirds/resotone/issues/88)) ([3405768](https://github.com/30blackbirds/resotone/commit/3405768a2a529b800f59f88f328e2c2a0232b4a6))

# [1.20.0](https://github.com/30blackbirds/resotone/compare/v1.19.0...v1.20.0) (2026-10-03)


### Features

* **build:** fetch the pinned api-reference renderer into the image ([#98](https://github.com/30blackbirds/resotone/issues/98)) ([f813475](https://github.com/30blackbirds/resotone/commit/f8134754a4c119091f7beba1b995b5595dce9fce)), closes [resotone#97](https://github.com/resotone/issues/97) [#97](https://github.com/30blackbirds/resotone/issues/97)

# [1.19.0](https://github.com/30blackbirds/resotone/compare/v1.18.9...v1.19.0) (2026-10-02)


### Features

* **api:** serve the OpenAPI document and a page that renders it ([#97](https://github.com/30blackbirds/resotone/issues/97)) ([328463c](https://github.com/30blackbirds/resotone/commit/328463ca0437b61bb101be15dd0da46c8e16d473)), closes [resotone#93](https://github.com/resotone/issues/93)

## [1.18.9](https://github.com/30blackbirds/resotone/compare/v1.18.8...v1.18.9) (2026-10-02)


### Bug Fixes

* **api:** declare the path parameters the spec templated but never defined ([#89](https://github.com/30blackbirds/resotone/issues/89)) ([e8b1e74](https://github.com/30blackbirds/resotone/commit/e8b1e7423edc0334a000e7771c2f991cebbeee9b))

## [1.18.8](https://github.com/30blackbirds/resotone/compare/v1.18.7...v1.18.8) (2026-10-02)


### Bug Fixes

* **studio:** label a new rich_text block as HTML, because that is what it holds ([#91](https://github.com/30blackbirds/resotone/issues/91)) ([c16256f](https://github.com/30blackbirds/resotone/commit/c16256f0b3ff3373252824a2ee7366dd012de941))

## [1.18.7](https://github.com/30blackbirds/resotone/compare/v1.18.6...v1.18.7) (2026-10-02)


### Bug Fixes

* **backfill:** label and sanitize rich_text stored as HTML without a format ([#93](https://github.com/30blackbirds/resotone/issues/93)) ([3bba597](https://github.com/30blackbirds/resotone/commit/3bba597f035cddfe3e9b53fff3d4560cf37d135b)), closes [#92](https://github.com/30blackbirds/resotone/issues/92)

## [1.18.6](https://github.com/30blackbirds/resotone/compare/v1.18.5...v1.18.6) (2026-10-02)


### Bug Fixes

* **schema:** fail closed on an unrecognized rich_text format, and reject it at the door ([#92](https://github.com/30blackbirds/resotone/issues/92)) ([b95556f](https://github.com/30blackbirds/resotone/commit/b95556f40306e97249fd1d1d96cf261045a01150))

## [1.18.5](https://github.com/30blackbirds/resotone/compare/v1.18.4...v1.18.5) (2026-09-30)


### Bug Fixes

* **release:** drop the version-print step that broke the release chain on its first run ([#87](https://github.com/30blackbirds/resotone/issues/87)) ([151b35f](https://github.com/30blackbirds/resotone/commit/151b35ffb3589e1801b4a0ce1ecf3ce997622806)), closes [#84](https://github.com/30blackbirds/resotone/issues/84)
* **release:** publish operator actions in the release notes, and guard that they stay there ([#84](https://github.com/30blackbirds/resotone/issues/84)) ([7af65b1](https://github.com/30blackbirds/resotone/commit/7af65b182c84529456d9b3c6b7959b65281930a2))

## [1.18.4](https://github.com/30blackbirds/resotone/compare/v1.18.3...v1.18.4) (2026-09-30)


### Bug Fixes

* **deps:** bump the otel log family together, not sdk/log alone ([#85](https://github.com/30blackbirds/resotone/issues/85)) ([807d8f2](https://github.com/30blackbirds/resotone/commit/807d8f2ba5c3df08bf68e8d640d6d0ead8476862)), closes [#83](https://github.com/30blackbirds/resotone/issues/83)

## [1.18.3](https://github.com/30blackbirds/resotone/compare/v1.18.2...v1.18.3) (2026-09-28)


### Bug Fixes

* **deploy:** stop echoing the app password into the container log; add a copy-safe setup ([#82](https://github.com/30blackbirds/resotone/issues/82)) ([f84f67a](https://github.com/30blackbirds/resotone/commit/f84f67a26253e988769bd8cb4b9bbc63a0265f5f))


### ACTION REQUIRED

* **deploy:** if you already run Resonans, recreate your postgres container — `docker compose down -v`, then start again with a NEW app password. Before this release `deploy/initdb/10-app-role.sql` wrote the app-role password in cleartext to that container's log. **Upgrading the image does not remove it; the log already has it.** Added by hand after publication: the instruction was in the commit body, which the notes generator drops — the gap this release's successor fixes.

## [1.18.2](https://github.com/30blackbirds/resotone/compare/v1.18.1...v1.18.2) (2026-09-28)


### Bug Fixes

* **persistence:** migrate without CREATE on the database when the schema exists ([#81](https://github.com/30blackbirds/resotone/issues/81)) ([2221e36](https://github.com/30blackbirds/resotone/commit/2221e3653c2dc2f8ce4cb84d4b14cfccac65c5c2))

## [1.18.1](https://github.com/30blackbirds/resotone/compare/v1.18.0...v1.18.1) (2026-09-28)


### Bug Fixes

* **legal:** say who holds the copyright rather than who we want to ([#80](https://github.com/30blackbirds/resotone/issues/80)) ([64bfc78](https://github.com/30blackbirds/resotone/commit/64bfc7896c695b1d7522715b34ff037cd451f498)), closes [#77](https://github.com/30blackbirds/resotone/issues/77)

# [1.18.0](https://github.com/30blackbirds/resotone/compare/v1.17.0...v1.18.0) (2026-09-24)


### Features

* **docs:** describe the API, and a cell that keeps the description true ([#78](https://github.com/30blackbirds/resotone/issues/78)) ([993d985](https://github.com/30blackbirds/resotone/commit/993d9850899d616000d282da5849b074f6587268))

# [1.17.0](https://github.com/30blackbirds/resotone/compare/v1.16.0...v1.17.0) (2026-09-24)


### Features

* **auth:** production must fetch the JWKS over https ([#76](https://github.com/30blackbirds/resotone/issues/76)) ([01928ce](https://github.com/30blackbirds/resotone/commit/01928cefc71ad7fe317fddc2441ca2fa0dbee5be))

# [1.16.0](https://github.com/30blackbirds/resotone/compare/v1.15.2...v1.16.0) (2026-09-24)


### Features

* **media:** an editor can delete an upload, and undo it ([#73](https://github.com/30blackbirds/resotone/issues/73)) ([63fd68f](https://github.com/30blackbirds/resotone/commit/63fd68f0ce5f92428d9f402323f017f9139e5f49))

## [1.15.2](https://github.com/30blackbirds/resotone/compare/v1.15.1...v1.15.2) (2026-09-24)


### Bug Fixes

* **deploy:** grant the app role in resonans_app, not public ([#72](https://github.com/30blackbirds/resotone/issues/72)) ([c445a83](https://github.com/30blackbirds/resotone/commit/c445a83d7441d7630463fec728fb5fd8b72c18fa)), closes [#69](https://github.com/30blackbirds/resotone/issues/69)

## [1.15.1](https://github.com/30blackbirds/resotone/compare/v1.15.0...v1.15.1) (2026-09-24)


### Bug Fixes

* **studio:** stop the image build when the lockfile disagrees ([#71](https://github.com/30blackbirds/resotone/issues/71)) ([dd68e01](https://github.com/30blackbirds/resotone/commit/dd68e011a341d07a46a2a776cc4e7056be51d6a3)), closes [#70](https://github.com/30blackbirds/resotone/issues/70)

# [1.15.0](https://github.com/30blackbirds/resotone/compare/v1.14.1...v1.15.0) (2026-09-24)


### Features

* make Resonans publishable as open source under AGPL-3.0 ([#69](https://github.com/30blackbirds/resotone/issues/69)) ([a940ebd](https://github.com/30blackbirds/resotone/commit/a940ebd21352c3a23c0e3e1d78634af65665b9df))

## [1.14.1](https://github.com/30blackbirds/resotone/compare/v1.14.0...v1.14.1) (2026-09-24)


### Bug Fixes

* **studio:** drop the one vulnerable brace-expansion resolution ([#70](https://github.com/30blackbirds/resotone/issues/70)) ([39a78da](https://github.com/30blackbirds/resotone/commit/39a78da5f17432c164546756efaa0c3e0eb6b4c2))

# [1.14.0](https://github.com/30blackbirds/resotone/compare/v1.13.0...v1.14.0) (2026-09-23)


### Features

* **media:** a disk backend so Resonans self-hosts without a CDN account ([#68](https://github.com/30blackbirds/resotone/issues/68)) ([68b967b](https://github.com/30blackbirds/resotone/commit/68b967beed0cabb1197846e4975f4048d1829f43))

# [1.13.0](https://github.com/30blackbirds/resotone/compare/v1.12.0...v1.13.0) (2026-09-23)


### Features

* soft delete — an editor can finally remove a document, and undo it ([#67](https://github.com/30blackbirds/resotone/issues/67)) ([2a81176](https://github.com/30blackbirds/resotone/commit/2a81176e52d9f22e3c4bae78f476aae9a4dcdc23))

# [1.12.0](https://github.com/30blackbirds/resotone/compare/v1.11.1...v1.12.0) (2026-09-20)


### Bug Fixes

* **ci:** release gate needs checks:read — 403 killed the release on main ([#64](https://github.com/30blackbirds/resotone/issues/64)) ([2176aa6](https://github.com/30blackbirds/resotone/commit/2176aa68a307d5e5b4027274c943df53f11ab08e)), closes [#62](https://github.com/30blackbirds/resotone/issues/62) [resotone#62](https://github.com/resotone/issues/62)


### Features

* **studio:** log in against BetterAuth and send the JWT the API requires ([#63](https://github.com/30blackbirds/resotone/issues/63)) ([f8abf34](https://github.com/30blackbirds/resotone/commit/f8abf3451d3e234d03e993cfa86b58369bcd592f))

## [1.11.1](https://github.com/30blackbirds/resotone/compare/v1.11.0...v1.11.1) (2026-09-19)


### Bug Fixes

* **studio:** make nuxt typecheck green (9 errors on main, 0 after) ([#61](https://github.com/30blackbirds/resotone/issues/61)) ([77b4878](https://github.com/30blackbirds/resotone/commit/77b4878fc1949d239e3395b8969841879b37a892))

# [1.11.0](https://github.com/30blackbirds/resotone/compare/v1.10.1...v1.11.0) (2026-09-19)


### Features

* **studio:** generisk fallback-preview + fuldskærm i visuel redigering ([#58](https://github.com/30blackbirds/resotone/issues/58)) ([435ed42](https://github.com/30blackbirds/resotone/commit/435ed42b54dcde711bc2af1b0c374c95d66728a0)), closes [#4](https://github.com/30blackbirds/resotone/issues/4) [#54](https://github.com/30blackbirds/resotone/issues/54)

## [1.10.1](https://github.com/30blackbirds/resotone/compare/v1.10.0...v1.10.1) (2026-09-17)


### Bug Fixes

* allow only [a-z0-9] slugs with single hyphens; add read-only slug-audit ([#54](https://github.com/30blackbirds/resotone/issues/54)) ([65ea6d0](https://github.com/30blackbirds/resotone/commit/65ea6d0751d31715dd948ab2e821c9a8777961b9))

# [1.10.0](https://github.com/30blackbirds/resotone/compare/v1.9.2...v1.10.0) (2026-09-17)


### Features

* sanitize-backfill for rich text stored before save-side sanitizing ([#53](https://github.com/30blackbirds/resotone/issues/53)) ([b734329](https://github.com/30blackbirds/resotone/commit/b7343296aa45ae06656f8ed7fcf2d8ab3b1492e4))

## [1.9.2](https://github.com/30blackbirds/resotone/compare/v1.9.1...v1.9.2) (2026-09-17)


### Bug Fixes

* stored XSS in Studio rich text — sanitize at render and at save ([#52](https://github.com/30blackbirds/resotone/issues/52)) ([0c2a034](https://github.com/30blackbirds/resotone/commit/0c2a034de6a9b928379d48520831097956108e7e)), closes [#39](https://github.com/30blackbirds/resotone/issues/39) [#39](https://github.com/30blackbirds/resotone/issues/39)

## [1.9.1](https://github.com/30blackbirds/resotone/compare/v1.9.0...v1.9.1) (2026-09-17)


### Bug Fixes

* dev auth requires RESONANS_DEV_AUTH=1; upload type is sniffed from content ([#51](https://github.com/30blackbirds/resotone/issues/51)) ([af29fd3](https://github.com/30blackbirds/resotone/commit/af29fd32c3d849b625932d4b4f10a11ca463e880))

# [1.9.0](https://github.com/30blackbirds/resotone/compare/v1.8.2...v1.9.0) (2026-09-17)


### Features

* visual editing — live preview in the Studio with two-way selection ([#50](https://github.com/30blackbirds/resotone/issues/50)) ([4558a6d](https://github.com/30blackbirds/resotone/commit/4558a6d671da0208b352154c1ddefdaa0a640af6))

## [1.8.2](https://github.com/30blackbirds/resotone/compare/v1.8.1...v1.8.2) (2026-09-16)


### Bug Fixes

* **ci:** declare and verify the go toolchain Jenkins fetches ([#48](https://github.com/30blackbirds/resotone/issues/48)) ([d5956d3](https://github.com/30blackbirds/resotone/commit/d5956d31ebeb8da1940bbd8c5e84574990d37415))

## [1.8.1](https://github.com/30blackbirds/resotone/compare/v1.8.0...v1.8.1) (2026-09-16)


### Bug Fixes

* **deps:** bump grpc to 1.83.2 and pin govulncheck to v1.7.0 ([#49](https://github.com/30blackbirds/resotone/issues/49)) ([67052dd](https://github.com/30blackbirds/resotone/commit/67052ddc3973db544ffc267126a7b4a05eff1b2d)), closes [#42](https://github.com/30blackbirds/resotone/issues/42)

# [1.8.0](https://github.com/30blackbirds/resotone/compare/v1.7.5...v1.8.0) (2026-09-08)


### Features

* **ci:** thin Jenkinsfile with a test stage ([#47](https://github.com/30blackbirds/resotone/issues/47)) ([64a7106](https://github.com/30blackbirds/resotone/commit/64a710673fd4a504ff70167899a23f48f59162c9)), closes [#34](https://github.com/30blackbirds/resotone/issues/34)

## [1.7.5](https://github.com/30blackbirds/resotone/compare/v1.7.4...v1.7.5) (2026-09-08)


### Bug Fixes

* **ci:** markér en udgivelse der kørte under fallback-identiteten (kur b + pipefail + tag-skelnen) ([#45](https://github.com/30blackbirds/resotone/issues/45)) ([dfd87e4](https://github.com/30blackbirds/resotone/commit/dfd87e4221dcaa28c7ebccc4c51a0fb33031776e)), closes [#38](https://github.com/30blackbirds/resotone/issues/38) [#46](https://github.com/30blackbirds/resotone/issues/46)

## [1.7.4](https://github.com/30blackbirds/resotone/compare/v1.7.3...v1.7.4) (2026-09-08)


### Bug Fixes

* **ci:** stop metadata-action i selv at sætte `latest` (ufuldstændig kur i [#43](https://github.com/30blackbirds/resotone/issues/43)) ([#46](https://github.com/30blackbirds/resotone/issues/46)) ([2869576](https://github.com/30blackbirds/resotone/commit/286957675a95dc820af2beacb10d4452fd88f20f))

## [1.7.3](https://github.com/30blackbirds/resotone/compare/v1.7.2...v1.7.3) (2026-09-07)


### Bug Fixes

* **ci:** derive image tags from the checkout, not the caller's context ([#43](https://github.com/30blackbirds/resotone/issues/43)) ([9aeaceb](https://github.com/30blackbirds/resotone/commit/9aeacebf87b7d847e68c3edb286826cd7771e2d7))

## [1.7.2](https://github.com/30blackbirds/resotone/compare/v1.7.1...v1.7.2) (2026-09-07)


### Bug Fixes

* **ci:** pin gofumpt to v0.11.0 — a floating tag broke CI without a commit ([#44](https://github.com/30blackbirds/resotone/issues/44)) ([1c6d90e](https://github.com/30blackbirds/resotone/commit/1c6d90ebdf4b1d730644f975314dd6de6c41620b))

## [1.7.1](https://github.com/30blackbirds/resotone/compare/v1.7.0...v1.7.1) (2026-08-24)


### Bug Fixes

* **ci:** derive semver tags from the called ref, not the caller's ([#40](https://github.com/30blackbirds/resotone/issues/40)) ([1673809](https://github.com/30blackbirds/resotone/commit/16738097d422f22d8af719e88ac3146d23408a3f)), closes [#39](https://github.com/30blackbirds/resotone/issues/39)

# [1.7.0](https://github.com/30blackbirds/resotone/compare/v1.6.2...v1.7.0) (2026-08-18)


### Features

* **ops:** build-identitet fra /healthz + release-kæden kalder buildet ([#38](https://github.com/30blackbirds/resotone/issues/38)) ([fde83e3](https://github.com/30blackbirds/resotone/commit/fde83e3b664531a1dd498d338df9e208f0a3a557)), closes [#37](https://github.com/30blackbirds/resotone/issues/37)

## [1.6.2](https://github.com/30blackbirds/resotone/compare/v1.6.1...v1.6.2) (2026-08-16)


### Bug Fixes

* **ci:** govulncheck must scan the toolchain we ship ([#36](https://github.com/30blackbirds/resotone/issues/36)) ([d5c0df9](https://github.com/30blackbirds/resotone/commit/d5c0df95f88b25b93a1be64cd83a95397c5e3e83)), closes [#35](https://github.com/30blackbirds/resotone/issues/35)

## [1.6.1](https://github.com/30blackbirds/resotone/compare/v1.6.0...v1.6.1) (2026-08-14)


### Bug Fixes

* **ci:** align Go toolchain — test and ship the same stdlib ([#34](https://github.com/30blackbirds/resotone/issues/34)) ([988ebd4](https://github.com/30blackbirds/resotone/commit/988ebd4dd5dd9452e92c4cb3ab06015eea3e9674)), closes [#2](https://github.com/30blackbirds/resotone/issues/2) [#33](https://github.com/30blackbirds/resotone/issues/33)

# [1.6.0](https://github.com/30blackbirds/resotone/compare/v1.5.0...v1.6.0) (2026-07-29)


### Bug Fixes

* space creation on insecure origins (crypto.randomUUID fallback) ([#26](https://github.com/30blackbirds/resotone/issues/26)) ([93d16bb](https://github.com/30blackbirds/resotone/commit/93d16bbb743c7d8e951e299566dcc258a7a0a452)), closes [#25](https://github.com/30blackbirds/resotone/issues/25)


### Features

* unified Content nav — types chosen at creation, not nav items ([#28](https://github.com/30blackbirds/resotone/issues/28)) ([33440a1](https://github.com/30blackbirds/resotone/commit/33440a1f6d819a3bb9047f59643392059bdc12a7)), closes [#27](https://github.com/30blackbirds/resotone/issues/27)

# [1.5.0](https://github.com/30blackbirds/resotone/compare/v1.4.0...v1.5.0) (2026-07-29)


### Features

* rail-polish mod designer-forlaeg — ikon-rail, rail-tokens, profil-badges ([#24](https://github.com/30blackbirds/resotone/issues/24)) ([cac566a](https://github.com/30blackbirds/resotone/commit/cac566a7b177cc8767d446fe5ca6ce43c1ad27dc)), closes [#23](https://github.com/30blackbirds/resotone/issues/23)

# [1.4.0](https://github.com/30blackbirds/resotone/compare/v1.3.0...v1.4.0) (2026-07-29)


### Features

* Storyblok-style Studio-skal — Spaces-forside + org m/ space-oprettelse ([#22](https://github.com/30blackbirds/resotone/issues/22)) ([93ea76f](https://github.com/30blackbirds/resotone/commit/93ea76f3bd896b927f0f5c9ed822eac410080005)), closes [#21](https://github.com/30blackbirds/resotone/issues/21)

# [1.3.0](https://github.com/30blackbirds/resotone/compare/v1.2.0...v1.3.0) (2026-07-28)


### Features

* per-tenant content profile — enable/disable doc-types in Settings ([#20](https://github.com/30blackbirds/resotone/issues/20)) ([5862316](https://github.com/30blackbirds/resotone/commit/586231650a8835a339730fc859cd46d372b5fd9c)), closes [#19](https://github.com/30blackbirds/resotone/issues/19)

# [1.2.0](https://github.com/30blackbirds/resotone/compare/v1.1.0...v1.2.0) (2026-07-28)


### Features

* ship Studio as its own image (resotone-studio) for staging deploy ([#18](https://github.com/30blackbirds/resotone/issues/18)) ([6a84295](https://github.com/30blackbirds/resotone/commit/6a84295faffbc233eb1bf255f2f40bdec57afc8e)), closes [#17](https://github.com/30blackbirds/resotone/issues/17)
* visuel blok-editor i Studio (Fase 4 core) ([#16](https://github.com/30blackbirds/resotone/issues/16)) ([d986c62](https://github.com/30blackbirds/resotone/commit/d986c62eae2a03f080ba2624eef6b307df68287e)), closes [#96](https://github.com/30blackbirds/resotone/issues/96) [#15](https://github.com/30blackbirds/resotone/issues/15)

# [1.1.0](https://github.com/30blackbirds/resotone/compare/v1.0.1...v1.1.0) (2026-07-28)


### Bug Fixes

* JWKS boot-priming is non-fatal (degrade-not-fail) ([#14](https://github.com/30blackbirds/resotone/issues/14)) ([7462b65](https://github.com/30blackbirds/resotone/commit/7462b6503bf99c8884df5bc3fd994d2530eb1116)), closes [#13](https://github.com/30blackbirds/resotone/issues/13)


### Features

* blog delivery-summary fields + idempotent seed + Journal posts ([#12](https://github.com/30blackbirds/resotone/issues/12)) ([c5152c5](https://github.com/30blackbirds/resotone/commit/c5152c5654a112df8f54ebf9ccf43d745c7eacc0)), closes [#11](https://github.com/30blackbirds/resotone/issues/11)

## [1.0.1](https://github.com/30blackbirds/resotone/compare/v1.0.0...v1.0.1) (2026-07-27)


### Bug Fixes

* sort delivery catalog by publishedAt desc ([#10](https://github.com/30blackbirds/resotone/issues/10)) ([b61410c](https://github.com/30blackbirds/resotone/commit/b61410c5409f121f6add81381cc8be06ecfd2bca)), closes [#9](https://github.com/30blackbirds/resotone/issues/9)

# 1.0.0 (2026-07-27)


### Bug Fixes

* **deps:** bump grpc 1.82.1 + x/text 0.39.0 (govulncheck GO-2026-6061 + 5970) ([87e5e1f](https://github.com/30blackbirds/resotone/commit/87e5e1fbd3dc38a6ebe8f059e02a7258f9b16468))


### Features

* `resotone migrate` one-shot subcommand (deploy-wiring) ([8e4b8b1](https://github.com/30blackbirds/resotone/commit/8e4b8b186ca0b379283ffa0432a0b96025b354bd)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* **delivery:** §F block-shaping + quiz doc-type + /schema + ETag (Commit B) ([ad562ad](https://github.com/30blackbirds/resotone/commit/ad562adee66e0b227c05c24ed7426c61c493a7ab)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* **delivery:** course-tree expand (?expand=modules.lessons) — kontrakt komplet ([3af95e3](https://github.com/30blackbirds/resotone/commit/3af95e312f7275a5296f8b8b106a9314f9b2f892)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* **delivery:** envelope + locale + asset-resolution (Fase 2.1, consumer contract) ([43de582](https://github.com/30blackbirds/resotone/commit/43de58249bf77d9784546506e2f4dfbe7255d3a2)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* media pipeline — assets + Bunny storage + Vimeo plugin (Fase 3) ([1a5d836](https://github.com/30blackbirds/resotone/commit/1a5d836c2bc04726c5712e0284886a01f77d12da)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* multi-tenant foundation — RLS + JWT auth (Fase 0) ([d857d1c](https://github.com/30blackbirds/resotone/commit/d857d1c9bf2f33ee6988277f20e60165260689d5)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* scaffold Resonans Go headless CMS ([c64e6aa](https://github.com/30blackbirds/resotone/commit/c64e6aae2119cfb0319b8a3c571216d00597f037)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* schema-registry + body-validering + schema-API (Fase 1) ([b0bd287](https://github.com/30blackbirds/resotone/commit/b0bd287c5fdfb471f0984963541327655b14b17a)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* **seed:** explainers demo dataset + `resotone seed` subcommand ([b19def0](https://github.com/30blackbirds/resotone/commit/b19def02ea03da4e46576e23819154ee7b60dd9d)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* **studio:** schema-driven editor-shell (Fase 4) ([b8eda31](https://github.com/30blackbirds/resotone/commit/b8eda31b89fecd7b7923d81bbf287468795833aa))
* tenant-scoped read/delivery-API (Fase 2 — M5) ([bbcafb5](https://github.com/30blackbirds/resotone/commit/bbcafb51e250aa6ccbce5bc08fef3c80a2415d81)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* version-history + rollback + preview (Fase 5 workflow+preview) ([71b6723](https://github.com/30blackbirds/resotone/commit/71b67231ccc82156a2921d3bf3c371b6fe6a6b07)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
* Vimeo oEmbed metadata — video-heavy authoring (Fase 3 deepening) ([05f1c10](https://github.com/30blackbirds/resotone/commit/05f1c10136b95473f9ce1f66a79ed4c8ee4db228)), closes [#1](https://github.com/30blackbirds/resotone/issues/1)
