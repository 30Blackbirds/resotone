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
| `RESOTONE_DELIVERY_TOKEN` | for `query` and `count` | A read-only key for the delivery API with access **Published**, of the same project as the API key ([how to make one](../README.md#read-only-keys-for-the-delivery-api)). Without it the two tools answer with what is missing. |
| `RESOTONE_TENANT_ID` | with the delivery token | The tenant's id, sent as `X-Scope-OrgID` on published reads. Use the tenant the API key belongs to. |
| `RESOTONE_UPLOAD_DIR` | for `upload_asset` | The one directory `upload_asset` may read files from. Unset, the tool is off. |

The key and the token can each come from a file instead: set `RESOTONE_API_KEY_FILE` or
`RESOTONE_DELIVERY_TOKEN_FILE` to its path. Setting both forms of one is an error.

The key and the token are never written to the log (stderr), to a tool result or to an
error message.

A key is not a person, so an agent keeps working where people need a
[second sign-in step](second-sign-in-step.md). Making the key takes a person who used it.

Give the agent the lowest role that does its job:

| Role | Can |
| --- | --- |
| viewer | `schema_get`, `get`, `query`, `count` |
| editor | the above, and `create`, `patch_fields`, `array_insert`, `array_patch`, `upload_asset` |
| publisher | the above on published documents too, and `publish`, `unpublish`, `delete` |

A key cannot be a reviewer, and no tool approves a page: an approval belongs to a person.

## Add it to an agent

Every client below starts `resotone mcp` as a local process, so the `resotone` binary
must be on the machine the agent runs on (or give its full path as `command`). Create
the API key first, with the lowest role the agent needs.

### Claude Code

```bash
claude mcp add resotone --scope user \
  --env RESOTONE_URL=https://cms.example.com \
  --env RESOTONE_API_KEY=rsk_... \
  -- resotone mcp
claude mcp list        # the server should show as connected
```

`--scope user` keeps the key in your own Claude Code settings. To share the server with a
team, put it in the project's `.mcp.json` instead and read the key from the environment,
so the file holds no secret:

```json
{
  "mcpServers": {
    "resotone": {
      "command": "resotone",
      "args": ["mcp"],
      "env": {
        "RESOTONE_URL": "https://cms.example.com",
        "RESOTONE_API_KEY": "${RESOTONE_API_KEY}"
      }
    }
  }
}
```

Claude Code asks you to approve a project server the first time it sees it. A session that
cannot answer that prompt (a scripted run, a background session) does not load the server
and the tools are simply missing; approve it once interactively, or use `--scope user`.

The tools are named `mcp__resotone__<tool>`, for example `mcp__resotone__query`. In a
non-interactive run (`-p`) only the tools you allow can be called, so allow just the
reading tools to make the run read-only:

```bash
claude -p "List the draft posts" \
  --allowedTools "mcp__resotone__schema_get,mcp__resotone__get,mcp__resotone__query,mcp__resotone__count"
```

### Claude Desktop

Add the same `mcpServers` block as above to `claude_desktop_config.json` (on macOS
`~/Library/Application Support/Claude/`, on Windows `%APPDATA%\Claude\`), with the key
written out (do not assume `${...}` is expanded there), then restart the app. Keep that
file private.

### Other agents

Any client that can start a stdio MCP server works. Clients that take the `mcpServers`
shape as above (Cursor in `.cursor/mcp.json` or `~/.cursor/mcp.json`, Gemini CLI in
`~/.gemini/settings.json`, Windsurf) need the same block. Two use their own shape:

VS Code, `.vscode/mcp.json`:

```json
{
  "inputs": [
    { "id": "resotone-key", "type": "promptString", "description": "Resotone API key", "password": true }
  ],
  "servers": {
    "resotone": {
      "type": "stdio",
      "command": "resotone",
      "args": ["mcp"],
      "env": {
        "RESOTONE_URL": "https://cms.example.com",
        "RESOTONE_API_KEY": "${input:resotone-key}"
      }
    }
  }
}
```

Codex CLI, `~/.codex/config.toml`:

```toml
[mcp_servers.resotone]
command = "resotone"
args = ["mcp"]
env = { RESOTONE_URL = "https://cms.example.com", RESOTONE_API_KEY = "rsk_..." }
```

Client configuration formats change; if one of these no longer matches, the client's own
MCP documentation wins. What stays the same is the command (`resotone mcp`) and the
environment variables above.

Web chat apps that only accept a remote MCP server URL cannot use this version, because
there is no HTTP transport yet (see [What to know](#what-to-know)).

### The generic shape

The block most clients accept:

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

Keep the key out of files that are committed. Tell the agent it is working on live content:
the tool descriptions say so too, but an instruction such as "never publish or delete
without asking" in the agent's own rules is cheap insurance.

## Tools

Names and argument schemas are stable; a test fails if they change by accident.

| Tool | What it does |
| --- | --- |
| `schema_get` | The content types: fields, kinds, enums, reference targets, singleton flags. Call it first. |
| `query` | List documents of a type: `filter`, multi-field `sort`, `limit`/`offset`, `fields`, `expand` (up to 4 references deep), `total`. Reads published documents (delivery API); `scope: "all"` lists drafts too, by `type` and `status` only. See [the query reference](api/delivery-query.md). |
| `get` | One document with its body, status and `version`: by `id`, by `type` + `slug` (the whole address, as `releases/midnat-havn`; a draft is found too), or by `type` alone for a singleton. |
| `count` | How many published documents match a filter. |
| `create` | A new draft. A `slug` with a folder in it, as `releases/midnat-havn`, puts it in that folder, which must exist. |
| `patch_fields` | Set or unset single fields or one key inside a nested object (`headline.en`, `links[k3f9].label`) without replacing the rest. |
| `array_insert` | Insert an item into a list, at the start or end or before/after an item's `_key`. A generated `_key` is returned. |
| `array_patch` | Replace or remove one list item by its `_key`. |
| `publish`, `unpublish` | Put a draft live; take a document back to a draft, content unchanged. |
| `delete` | Move a document to the bin (restored, or deleted for good, in the editor and not with these tools). |
| `upload_asset` | Upload a file from `RESOTONE_UPLOAD_DIR`. The server judges the type from the bytes. A file that is in the library already is stored again. |

## What to know

- **Rich text is Portable Text**, an array of blocks, never HTML or Markdown; a string is refused
  with an answer that says so. See [rich text](api/rich-text.md).
- **Edits of a published document are live.** The patch tools change what is served at once
  and fire the `published` webhook, so on a published document they need a publisher key,
  and an edit that breaks a rule of the type is refused (HTTP 422). With an editor key they
  change drafts only. `create` makes a draft; it is not served until `publish`.
- **Approval.** A project can require that pages are approved before they are published.
  `publish` and edits of a published document are then refused (HTTP 409,
  `approval_required`) unless someone other than the last person who changed the page has
  approved it. Leave a draft, and ask a person to send it for review in Studio.
- **Versions.** `get` returns `version`. Pass it as `ifVersion` to the patch tools and a
  change made by someone else in between is refused as a conflict (HTTP 409) instead of
  mixed in. Read the document again, then redo the change.
- **The content model can change.** An administrator can give a field another type, let it
  take several values instead of one, or have it translated or not; stored values are converted.
  A write made for the model before that is refused (HTTP 409, code `model_changed`): call `schema_get` again. The
  tools here cannot change the model.
- **A choice can go away.** An administrator can delete a value from a list that documents use.
  They keep it and stay published, but a write that publishes is refused until the field has
  another value.
- **Errors are tool errors, not crashes.** 401 (key wrong, revoked or expired), 403 (role
  too low, or the type is disabled for the tenant), 409 (conflict, binned, slug taken) and
  429 each come back as a message that says what to do. A 429 is retried once after the
  server's `Retry-After` (at most 10 s).
- **Limits.** A patch holds at most 50 changes; a result is cut at 200 KiB with a notice;
  an upload is at most what the project allows (Project settings > Media); requests are answered one at a time, in order.
- **Transport.** stdio only. An HTTP transport, for an agent that cannot start a local
  process, is not part of this version.
