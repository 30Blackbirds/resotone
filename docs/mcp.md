# MCP server

`resotone mcp` lets an AI agent read and write Resotone content through the
[Model Context Protocol](https://modelcontextprotocol.io). It is a subcommand of the
normal binary: no extra service, no extra runtime. It speaks MCP over stdin/stdout and
turns each tool call into a call on the HTTP API, authenticated with an
[API key](../README.md#api-keys-for-scripts-and-agents). It holds no content and
enforces no rules of its own: the API checks the key's role, validates every document
against its type and refuses a change made on a stale version.

## Run it

```bash
export RESOTONE_URL=https://cms.example.com   # the Resotone origin; https unless localhost
export RESOTONE_API_KEY=rsk_...               # an API key; its role limits every write
resotone mcp
```

| Variable | Required | Meaning |
| --- | --- | --- |
| `RESOTONE_URL` | yes | The Resotone origin. `http://` is accepted only for `localhost`, `127.0.0.1` and `::1`, so a key is never sent in clear. |
| `RESOTONE_API_KEY` | yes | A Resotone API key. The key belongs to one tenant, which is the tenant every tool acts in. |
| `RESOTONE_DELIVERY_TOKEN` | for `query` and `count` | The server's delivery credential (`RESONANS_DELIVERY_TOKEN` on the server). Without it the two tools answer with what is missing. |
| `RESOTONE_TENANT_ID` | with the delivery token | The tenant's id, sent as `X-Scope-OrgID` on published reads. Use the tenant the API key belongs to. |
| `RESOTONE_UPLOAD_DIR` | for `upload_asset` | The one directory `upload_asset` may read files from. Unset, the tool is off. |

The key and the token are never written to the log (stderr), to a tool result or to an
error message.

Give the agent the lowest role that does its job:

| Role | Can |
| --- | --- |
| viewer | `schema_get`, `get`, `query`, `count` |
| editor | the above, and `create`, `patch_fields`, `array_insert`, `array_patch`, `upload_asset` |
| publisher | the above, and `publish`, `unpublish`, `delete` |

## Add it to an agent

Claude Code:

```bash
claude mcp add resotone --env RESOTONE_URL=https://cms.example.com --env RESOTONE_API_KEY=rsk_... -- resotone mcp
```

Or in an MCP configuration file (`.mcp.json`, Claude Desktop and others use this shape):

```json
{
  "mcpServers": {
    "resotone": {
      "command": "resotone",
      "args": ["mcp"],
      "env": {
        "RESOTONE_URL": "https://cms.example.com",
        "RESOTONE_API_KEY": "rsk_..."
      }
    }
  }
}
```

Keep the key out of files that are committed; most agents can read it from the
environment instead.

## Tools

Names and argument schemas are stable; a test fails if they change by accident.

| Tool | What it does |
| --- | --- |
| `schema_get` | The content types: fields, kinds, enums, reference targets, singleton flags. Call it first. |
| `query` | List documents of a type: `filter`, multi-field `sort`, `limit`/`offset`, `fields`, `expand` (up to 4 references deep), `total`. Reads published documents (delivery API); `scope: "all"` lists drafts too, by `type` and `status` only. See [the query reference](api/delivery-query.md). |
| `get` | One document with its body, status and `version`: by `id`, by `type` + `slug` (a draft is found too), or by `type` alone for a singleton. |
| `count` | How many published documents match a filter. |
| `create` | A new draft. |
| `patch_fields` | Set or unset single fields or one key inside a nested object (`headline.en`, `links[k3f9].label`) without replacing the rest. |
| `array_insert` | Insert an item into a list, at the start or end or before/after an item's `_key`. A generated `_key` is returned. |
| `array_patch` | Replace or remove one list item by its `_key`. |
| `publish`, `unpublish` | Put a draft live; take a document back to a draft, content unchanged. |
| `delete` | Move a document to the bin (restorable in the editor, not with these tools). |
| `upload_asset` | Upload a file from `RESOTONE_UPLOAD_DIR`. The server judges the type from the bytes. |

## What to know

- **Writes are live.** An edit of a published document is served at once and fires the
  `published` webhook; there is no draft layer on top of a published document. `create`
  makes a draft; it is not served until `publish`.
- **Versions.** `get` returns `version`. Pass it as `ifVersion` to the patch tools and a
  change made by someone else in between is refused as a conflict (HTTP 409) instead of
  mixed in. Read the document again, then redo the change.
- **Errors are tool errors, not crashes.** 401 (key wrong, revoked or expired), 403 (role
  too low, or the type is disabled for the tenant), 409 (conflict, binned, slug taken) and
  429 each come back as a message that says what to do. A 429 is retried once after the
  server's `Retry-After` (at most 10 s).
- **Limits.** A patch holds at most 50 changes; a result is cut at 200 KiB with a notice;
  an upload is at most 25 MiB; requests are answered one at a time, in order.
- **Transport.** stdio only. An HTTP transport, for an agent that cannot start a local
  process, is not part of this version.
