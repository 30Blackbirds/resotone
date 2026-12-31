# Export of a project

An Admin of a project can download everything in it as one zip archive: **Project settings >
Danger zone > Export**, or `POST /api/v1/exports` ([API reference](api/openapi.yaml)). It is a copy
to keep or to read with your own tools. Resotone cannot import it.

The archive is made in the background. Only the Admin who asked for it can download it, while they
are an Admin of the project. It is deleted after seven days, when the same person makes a new one,
and when the project is purged. One export runs at a time in a project, and the project cannot be
deleted meanwhile.

## What is in it

```
manifest.json            what the archive is and holds
project.json             name, address, languages, time zone, content types, media rules
components.json          components, content types and their fields
lists.json               lists with their entries
tags.json
folders.json             folders of documents
documents.json           every document as it is now, with its draft; pages, global settings, navigations
document-versions.json   every earlier version of them
media-folders.json
media.json               the details of every media file
media/                   the files
```

Every JSON file but `manifest.json` is one array, with one object on each line, in UTF-8. A time is
ISO 8601. The names of the fields are those of the editor API where it has the same field.

- `manifest.json` has `format` (`resotone-project`), `formatVersion` (now `1`), `createdAt`,
  `projectId`, `files` (each `path` with the `count` of its rows) and `media` (`count`, and
  `missing`). `formatVersion` goes up when a reader of the earlier form would misread the new one. A
  new field alone does not raise it.
- `file` in `media.json` is the path of the file in the archive. A file that the storage did not
  have is in `media.missing`.
- `draft` in `documents.json` is what is not published yet, or null. `publishAt` is a planned
  publishing. `earlierSlugs` are addresses the document had before.
- What is in the bin is in the archive, with `deletedAt`.

All JSON is from the same moment. Media files are copied after it, so a file that is deleted for
good meanwhile is listed as missing.

## What is never in it

Comments and approvals, the entries of Activity, usage, the marks in Getting started, members and invitations, and the names, email addresses and ids of people.
API keys, webhooks and their calls, preview addresses, and every secret. Text that somebody wrote in
a document is in the archive as they wrote it.

## For the operator

- The archives are in the storage of the media files, under `exports/`. They are never served at a
  public address, and count as much room as the media of the project and its text for up to seven
  days: one for each Admin who made one.
- **Bunny** storage makes every file public, so exports are not available with it. Studio says so,
  and the API answers `501` with the code `export_unavailable`.
- When the storage is full, the export fails and what was written is deleted. Studio tells the Admin
  to ask you.
- The log has `project.export.started`, `project.export.finished` with a rough size, and
  `project.export.failed`. None of them has content or names.
- Measured on a laptop, with the database and the storage on its own disk: 5,000 documents with
  25,000 versions and 500 MB of media took 3 seconds, the same with 2 GB of media 4 seconds. The
  server used under 10 MB of memory for it, whatever the size.
