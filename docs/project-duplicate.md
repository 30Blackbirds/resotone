# Duplicate a project

An Admin of a project who may also create projects in its organisation can make a new project from
it: **Project settings > Danger zone > Duplicate**, or `POST /api/v1/projects/{projectId}/duplicates`
([API reference](api/openapi.yaml)). The new project is in the same organisation, and the person who
made it is its Admin. An API key cannot duplicate a project.

## What is copied

| | |
| --- | --- |
| Always | Components, content types and their fields, lists, tags, global settings, languages, media rules, and the other settings that shape content: the content types in use, the default type, the time zone, the rule for addresses, and Require approval |
| With **Copy the content too** | Pages, navigations, folders, and the media with their folders and files |
| Never | Members, API keys, webhooks, preview addresses, every secret, earlier versions, comments and approvals, planned publishing, what is in the bin, redirects, the entries of Activity, usage, the marks in Getting started: the copy starts its own guide |

- A page is copied as the editor shows it: its draft when it has one, else what is published.
- Every page arrives as a draft. Nothing in the new project is live until somebody publishes it.
- Everything in the copy has a new id, and every link, reference and use of a file points at the
  copy. Without the content, a global setting that points at a page or a file is empty.
- Nothing is sent because of a copy: no webhook, no mail, no notification.

## While it runs

The new project is in the list from the start and shows **Copying** with how far it is. Until it is
ready nobody can open, change or delete it, the API answers `409` with the code `project_copying`,
and a site gets `404`. The first project works as usual, but cannot be deleted. One copy of a
project runs at a time.

A copy that fails leaves nothing behind: no project and no files. The danger zone of the first
project says why, and **Try again** opens the dialog with what was asked for. A server that stops
hands the copy to the next one; after three attempts it has failed.

The copy is of one moment. Media files are copied after it, so a file that is deleted for good
meanwhile, or that the storage did not have, is not in the copy. Studio says how many there were.

## For the operator

- The media files are stored twice: a copy with content needs as much room as the media of the first
  project. When the storage is full, the copy fails and what was written is deleted.
- **Bunny** storage cannot read its files back, so a project there is duplicated without its content
  only. Studio says so, and the API answers `501` with the code `content_unavailable`.
- When several servers share a database, duplicate no project until every one of them runs a version
  that has this. An older one shows the new project as if it were ready.
- The log has `project.copy.started`, `project.copy.finished`, `project.copy.failed`, and
  `project.copy.file_missing` with the id of the file. None of them has content or names.
