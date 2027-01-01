# Webhooks

A webhook tells another system that content changed, so it can act: rebuild a static site,
start a workflow, clear a cache. Resotone sends a small request that says **what** changed.
It never sends the content. The receiver reads the document through the delivery API, which
is the only place that decides what is published.

- [Set one up](#set-one-up)
- [Events](#events)
- [The request](#the-request)
- [Verifying a request](#verifying-a-request)
- [Delivery and retries](#delivery-and-retries)
- [Where a webhook may be sent](#where-a-webhook-may-be-sent)
- [Example: a Vercel deploy hook](#example-a-vercel-deploy-hook)
- [Example: GitHub repository_dispatch](#example-github-repository_dispatch)
- [Sending a call by hand](#sending-a-call-by-hand)
- [Preview from a site](#preview-from-a-site)
- [What is not there](#what-is-not-there)

## Set one up

A webhook target belongs to one project and is managed by its Developers and Admins, in the Studio
under **Project settings > Webhooks** or through the editor API (`/api/v1/webhooks`, described in the
[API reference](api/openapi.yaml)).

```json
{
  "name": "Site rebuild",
  "url": "https://hooks.example.org/build",
  "enabled": true,
  "events": ["published", "unpublished", "deleted"],
  "contentTypes": ["post"],
  "bodyMode": "json",
  "secret": "at least 16 characters",
  "headerName": "Authorization",
  "headerValue": "Bearer ..."
}
```

| Field | Meaning |
| --- | --- |
| `url` | Where the request goes. `https`, a host, no credentials, no fragment. See [Where a webhook may be sent](#where-a-webhook-may-be-sent). |
| `events` | At least one of `published`, `unpublished`, `deleted`, `draft_saved`. |
| `contentTypes` | Only events for these types. Empty or left out: every type. |
| `bodyMode` | What the target is. `empty`: a build hook, a plain POST. `json` (default): the change as signed JSON. `github_dispatch`: the same JSON as GitHub wants it. See [The request](#the-request). |
| `secret` | Signs every request. Write-only. A new `json` target always has one: leave it out and Resotone makes it. Optional for the others. |
| `headerName`, `headerValue` | Optional. One extra request header, for a hook that wants a token. The value is write-only. |

The `secret` and the `headerValue` are encrypted before they are stored and are never
returned: a target shows `hasSecret` and a hint of the last four characters. Storing either
needs `RESONANS_WEBHOOK_KEY` on the server, so without it no `json` target can be added. A deploy
hook's `url` often carries its token, so targets are readable by Developers and Admins only, and the
URL is never written to the log.

A **secret that Resotone makes** is in the answer to the request that made it, as `secret`, and in no
other. `POST /api/v1/webhooks/{id}/secret` makes a new one; the old one signs nothing from then on. A
`json` target from before secrets were made may have none. It keeps working and Studio shows it as
"Not signed".

The `headerValue` belongs to the server it was given for. When the scheme, host or port of the `url`
changes, it has to be sent again; another path keeps it.

A project can have 20 targets.

## Events

An event is a change to **what the delivery API serves**. The one exception is `draft_saved`, which
tells that someone is working on a page. A target hears about drafts only when it asks for that
event: no target gets it by itself, and it is not ticked in a new one.

| Event | When |
| --- | --- |
| `published` | A document is published. A published document is edited (`PUT` or `PATCH`): an edit of a published document is live at once, so it is a publication. |
| `unpublished` | A published document goes back to a draft (rollback). |
| `deleted` | A published document is put in the bin. Deleting it there for good sends nothing more. A published [navigation](../README.md#content-model) that is removed in Global settings sends it too: it does not go through the bin. |
| `draft_saved` | A draft is saved in the editor, renamed, moved or restored from History, or a document that is not published is edited (`PUT` or `PATCH`). The first save of a global component sends it too, though it makes the document. See [Saved drafts](#saved-drafts). |
| `test`, `run` | Somebody sent [a call by hand](#sending-a-call-by-hand). A target cannot subscribe to them. |

An event names the document that changed and no other. The delivery API also gives other answers
then: a page that [links or refers](api/links-and-references.md) to the document has its new address, or no longer has the
link. A receiver that rebuilds or clears single pages has to include those; `previousSlug` tells it
that an address changed. A target limited to some `contentTypes` hears nothing about a page of
another type that its pages link to.

Creating or deleting a draft, discarding changes and changing only the tags of a draft send nothing.
Restoring a document from the bin sends
nothing either: it comes back as a draft.

A change of the content model sends nothing, also when it changes what the site is served, as a
renamed field or one that [takes several files instead of one](../README.md) does. Rebuild the
site after it. The same goes for a list or a tag that is renamed or deleted: a renamed tag is on
every document at once, and a site that asks for the old one finds nothing.

### Saved drafts

`draft_saved` is for a system that follows the work, as a preview that is built from drafts. Do not
rebuild a public site on it.

- It has the same fields as the other events, and nothing of the draft: `slug` and `version` are the
  draft's. The delivery API still answers with what is published, or 404 when nothing is. The draft
  itself is read as described in [Preview from a site](#preview-from-a-site).
- It waits 10 seconds before it is sent. When the document is published in that time, the event is
  dropped: a save that publishes sends `published` and nothing else.
- When the publish is refused, the draft was saved all the same, and the event is sent.
- Each save is an event of its own. A build hook gets them [combined](#build-hooks-get-one-call-a-minute),
  as it does all others.

The event is stored in the same database transaction as the change. A change that happened
has its event, and an event exists only for a change that happened.

## The request

`POST` to the target's `url`.

### Headers

| Header | Value |
| --- | --- |
| `X-Resotone-Event` | The event type. |
| `X-Resotone-Event-Id` | The event's id. The same for every target that gets this event. |
| `X-Resotone-Delivery` | The delivery's id: this event for this target. The same on every attempt. |
| `Idempotency-Key` | The delivery id again, under the name receivers look for. |
| `X-Resotone-Timestamp` | Unix seconds when this attempt was sent. |
| `X-Resotone-Signature` | Only for a target with a `secret`. See [Verifying a request](#verifying-a-request). |
| `User-Agent` | `Resotone-Webhook/1` |
| `Content-Type` | `application/json`, when there is a body. |

plus the target's own extra header, if it has one. It can never replace one of the above.

### Body: `json`

```json
{
  "id": "4b8f6c1e-0d0a-4a52-9a53-0f2a3a1f4c11",
  "type": "published",
  "tenant": "11111111-1111-1111-1111-111111111111",
  "contentType": "post",
  "documentId": "0d9c2a7b-5c1e-4f6b-8a55-2c1f9d6d3e10",
  "slug": "hello",
  "locales": ["da", "en"],
  "version": 7,
  "editor": "5f0e2c9a-7b1d-4c3e-9f10-6a2b8c4d1e77",
  "occurredAt": "2026-01-02T03:04:05Z",
  "status": "published"
}
```

| Field | Meaning |
| --- | --- |
| `id` | The event's id (`X-Resotone-Event-Id`). |
| `type` | `published`, `unpublished`, `deleted`, `draft_saved` or `test`. |
| `tenant` | The tenant the document belongs to. |
| `contentType`, `documentId`, `slug` | The document. `documentId` is `null` for a test. |
| `previousSlug` | Only when a publish changed the live address: the one the document had until now. It redirects to the new one, so refresh both. |
| `locales` | The languages the document has text in after the change. Not a list of what this change touched. |
| `version` | The document's version after the change. |
| `editor` | Who made the change: the user's id in Resotone, or the token's subject where there is no user record. Never a name or an email. |
| `occurredAt` | When the change happened. |
| `status` | What the document is after the change: `published`, `draft`, `changed` (published, with a newer draft) or `deleted`. Left out for a call by hand. |

These twelve fields are the whole payload, and `previousSlug` is left out when the address is the same. There is no title, no body and no field value in it.
Treat it as a hint about where to look, and read the document through the delivery API
(`GET /delivery/v1/by-id/{type}/{id}`, or by slug). For `unpublished` and `deleted` that read
answers 404, which is the fact you are being told.

### Body: `empty`

A build hook: no body at all, since a deploy hook ignores it or refuses one. The headers are the
same, and a request with a secret is still signed.

### Body: `github_dispatch`

The same payload, wrapped the way GitHub's `repository_dispatch` endpoint requires. It has no
`previousSlug` and no `status`, because GitHub takes at most ten fields:

```json
{
  "event_type": "resotone_published",
  "client_payload": { "id": "4b8f6c1e-...", "type": "published", "...": "the other eight" }
}
```

`event_type` is `resotone_` followed by the event type.

## Verifying a request

A target with a `secret` gets

```
X-Resotone-Signature: v1=<64 hex characters>
```

which is HMAC-SHA256, keyed with the secret, over

```
<X-Resotone-Timestamp value> "." <the exact body bytes>
```

For an empty body there is nothing after the dot. To verify:

1. Read the **raw** body bytes, before any JSON parsing.
2. Compute the signature from the timestamp header and those bytes.
3. Compare with the header in constant time.
4. Refuse a timestamp more than a few minutes from your clock. Without this step a captured
   request can be sent to you again later.
5. Remember the `Idempotency-Key` values you have handled, and do nothing for one you have
   seen. Delivery is at least once.

Node.js:

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

// rawBody: a Buffer of the bytes received. headers: lower-cased header names.
export function verify(secret, headers, rawBody, toleranceSeconds = 300) {
  const timestamp = headers['x-resotone-timestamp'] ?? ''
  const given = headers['x-resotone-signature'] ?? ''
  if (!/^\d+$/.test(timestamp)) return false
  if (Math.abs(Date.now() / 1000 - Number(timestamp)) > toleranceSeconds) return false
  const mac = createHmac('sha256', secret).update(timestamp).update('.').update(rawBody)
  const expected = Buffer.from('v1=' + mac.digest('hex'))
  const actual = Buffer.from(given)
  return expected.length === actual.length && timingSafeEqual(expected, actual)
}
```

Go: `webhooks.Verify` in `internal/webhooks/send.go` is the same check.

To check an implementation, this input must give this output:

| | |
| --- | --- |
| secret | `an-example-signing-value` |
| timestamp | `1767323045` |
| body | `{"id":"x"}` |
| signature | `v1=a4aca206f45aef250c6d29efa3ca88646d8e30a73ec143ad733417b1b5e82e70` |

```bash
printf '%s' '1767323045.{"id":"x"}' | openssl dgst -sha256 -hmac 'an-example-signing-value'
```

A signature proves the request came from someone who holds the secret, and that the body
and timestamp were not changed. It is still only a notification: what is published is what
the delivery API answers.

## Delivery and retries

| | |
| --- | --- |
| Guarantee | At least once. Never exactly once: use the `Idempotency-Key`. |
| Success | A `2xx` answer. |
| Failure | Anything else: another status (a `3xx` included, no redirect is followed), no answer within 10 seconds, a connection error, a refused address. |
| Retries | After 15 s, 30 s, 1 min, 2 min, 4 min, 8 min and 15 min, each give or take a fifth. 8 attempts in all, over roughly half an hour, then the delivery is `failed` and is not tried again. |
| Concurrency | At most 4 requests in flight for the whole server. |
| Order | None. Two events for one document can arrive in either order; compare `version`. |
| Response | Read up to 64 KiB and discarded. Nothing a target answers is stored or acted on. |
| Latency | The queue is read once a second, so a delivery normally leaves within about a second of the change. A [saved draft](#saved-drafts) waits 10 seconds more, and a [build hook](#build-hooks-get-one-call-a-minute) a minute. |

### Build hooks get one call a minute

A build reads the whole site again, so a target with `bodyMode: "empty"` gets **one call for all that
happened within a minute**. The minute begins with the first change and the call is sent when it ends;
the next one is sent a minute later at the earliest. However many servers run on the database, the
hook gets one call. In the log it is one row, with the last of the changes and how many there were
(`changes`).

A call that fails is tried again as above, as one call. When the next call is due before it went
through, that one takes its place. The other kinds are never combined: a receiver that refreshes
single pages has to hear of each.

A target that is disabled after an event was recorded is not sent that event. Deleting a
target removes its pending deliveries and its log. Deleting a project fails its pending
deliveries with `project deleted`, and restoring it sends none of them; one that was on its
way at that moment may still arrive once.

The **delivery log** of a target (`GET /api/v1/webhooks/{id}/deliveries`, or More > Show calls in
the Studio) has one row per event for that target: state (`pending`, `succeeded`, `failed`),
attempts, the last status code, the last error, how many changes it tells of, and timestamps. It holds no request or
response body and never the target's URL. Rows are kept for 30 days. Each target also has its `lastCall`: when, the state, the status code, the
error and how many attempts it took. It is not cleared with the log, only when the `url` changes.

The server that changes the content also sends the webhooks. When it is down nothing is
sent, and nothing is lost: pending deliveries are in the database and are sent when it is
back. A request that was in flight when the server stopped is sent again.

## Where a webhook may be sent

A target is written by a project's Developer or Admin, who is not the operator of the network the
server runs in. So the server sends a webhook to a public address over https, and to nothing
else: not to itself, its database, a neighbour on a private network, or a cloud metadata
endpoint.

| Rule | What is refused |
| --- | --- |
| Scheme | Anything but `https`. |
| Credentials | A URL with `user:password@`. Use the extra header for a token. |
| Address | Loopback (`127.0.0.0/8`, `::1`), private (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-local (`169.254.0.0/16`, which holds the cloud metadata endpoints, and `fe80::/10`), carrier-grade NAT (`100.64.0.0/10`), multicast, unspecified, reserved, documentation and benchmarking ranges, and any IPv6 address outside `2000::/3`. An IPv4 address inside an IPv6 one (`::ffff:a.b.c.d`, NAT64 `64:ff9b::/96`, 6to4 `2002::/16`) is judged by the IPv4 address. |
| Redirects | None is followed. A `3xx` answer is a failed attempt. |
| Proxy | None is used, whatever `HTTPS_PROXY` says. |
| Response | Headers above 16 KiB fail the attempt. |

The address rule is applied to the address the connection actually goes to, at the moment it
connects, on every attempt. The host name is not resolved once and trusted afterwards, so a
name that answers a public address to a check and a private one to the connection gains
nothing. A URL whose host is written as an address is also refused when the target is saved.
A refused attempt is in the delivery log as `address not allowed: <rule>`.

There is no allow-list of hosts and no restriction on the port.

For local development only, `RESONANS_WEBHOOK_ALLOW_PRIVATE=1` admits every address and plain
`http`, so a hook can reach a receiver on your own machine. Only the exact value `1` turns it
on, every boot logs a warning while it is on, and the server refuses to start with it in
production.

## Example: a Vercel deploy hook

A deploy hook is a URL that starts a build when it receives a `POST`. Create one in the
Vercel project (Settings → Git → Deploy Hooks) and use it as the target:

```json
{
  "name": "Rebuild the site",
  "url": "https://api.vercel.com/v1/integrations/deploy/prj_XXXXXXXX/YYYYYYYY",
  "events": ["published", "unpublished", "deleted"],
  "bodyMode": "empty"
}
```

- The URL **is** the credential. No secret and no header are needed, and whoever can read
  the target can start a build, which is why only Developers and Admins see the
  address. A Publisher can [start one by hand](#sending-a-call-by-hand) without seeing it.
- `bodyMode: "empty"`: the hook does not read a body.
- The build reads the content through the delivery API, so it publishes what is published
  when it runs, whatever the event said.
- Several changes within a minute start [one build](#build-hooks-get-one-call-a-minute).

## Example: GitHub repository_dispatch

To start a workflow in a repository instead of deploying directly, for example a workflow
that only fetches the content and opens a pull request:

```json
{
  "name": "Start the content workflow",
  "url": "https://api.github.com/repos/OWNER/REPO/dispatches",
  "events": ["published", "unpublished", "deleted"],
  "bodyMode": "github_dispatch",
  "headerName": "Authorization",
  "headerValue": "Bearer <a fine-grained token for that one repository>"
}
```

- `bodyMode: "github_dispatch"` sends `{"event_type": "resotone_published", "client_payload": {...}}`,
  which is the body that endpoint requires.
- The token goes in the extra header. Give it access to that one repository and only what
  the endpoint asks for (for a fine-grained token: repository permission **Contents**, read
  and write).
- GitHub answers `204` when it accepts the dispatch. `401`, `403`, `404` and `422` are in
  the delivery log as `http <status>`.

The workflow:

```yaml
on:
  repository_dispatch:
    types: [resotone_published, resotone_unpublished, resotone_deleted]

jobs:
  content:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      # The payload says where to look. It is not the content, and it is not
      # trusted as the content: read the document from the delivery API.
      - name: Fetch what is published now
        env:
          RESOTONE_URL: ${{ vars.RESOTONE_URL }}
          RESOTONE_DELIVERY_KEY: ${{ secrets.RESOTONE_DELIVERY_KEY }}
          CONTENT_TYPE: ${{ github.event.client_payload.contentType }}
          DOCUMENT_ID: ${{ github.event.client_payload.documentId }}
        run: |
          curl --fail-with-body -sS \
            -H "Authorization: Bearer $RESOTONE_DELIVERY_KEY" \
            "$RESOTONE_URL/delivery/v1/by-id/$CONTENT_TYPE/$DOCUMENT_ID" -o document.json
```

Two things to know about this route:

- **GitHub does not pass the request headers to the workflow.** The signature cannot be
  checked there. What authenticates the call is the token, to GitHub; what protects the
  site is that the workflow reads from the delivery API with its own credentials and never
  builds from `client_payload`. Pass payload values to a script through `env:`, as above,
  not by pasting `${{ ... }}` into the script.
- A `repository_dispatch` runs the workflow file on the repository's default branch.

If you need the signature checked, put a small receiver of your own in front: it verifies
the request as [above](#verifying-a-request) and then calls GitHub.

## Sending a call by hand

All three are in the Studio and are answered with `202` and the call's row of the delivery log; read
the log or `lastCall` a moment later for the outcome. The calls have the same headers, signing and
address rules as any other.

| Studio | Request | What it does |
| --- | --- | --- |
| **Run now** | `POST /api/v1/webhooks/{id}/run` | Sends a build hook its call at once, beside the changes that wait for their minute, as an event of type `run`. It is not tried again by itself. For a build hook that is on; otherwise `409`. |
| **Retry** | `POST /api/v1/webhooks/{id}/retry` | Sends the last call again when it failed for good: the same event under the same delivery id. `409` when it did not fail or is being tried again. |
| **Send a test** | `POST /api/v1/webhooks/{id}/test` | Queues an event of type `test`, whether the target is enabled or not and whatever it subscribes to, with the usual retries. While one is waiting the next is refused with `409`. |

A call that failed for good is in [Activity](../README.md#activity) as `webhook.failed`, with the
pages it told of. A build hook then waits under **Waiting** in Studio's Activity, and in
`GET /api/v1/activity/waiting`, until a later call
succeeds or somebody retries it, runs it, disables it, deletes it or gives it another address. A
failed test does not wait.

**Run now** is also for Publishers. They see a webhook by its name, when it was last called and whether
that worked (`GET /api/v1/webhook-status`), and never its address, its header or what the receiver
answered; their **Run now** is answered with an empty `202`. An API key cannot start a build.

**Run now** and **Retry** are taken once every ten seconds for a target. A second **Run now** within
them starts nothing and is answered with the first one; anything else gets `429` with `Retry-After`.

A call by hand has its own `type`, `"documentId": null`, an empty `slug` and no `status`. With
`github_dispatch` a test's `event_type` is `resotone_test`: list it in the workflow's `types` if
a test should start it, and leave it out if not.

## Preview from a site

A webhook never carries content, not even for a saved draft. Showing a **draft** on a site is a different
mechanism that already exists, and a site opts into it by itself:

1. An editor asks for a preview token: `POST /api/v1/preview-token` with
   `{"type": "post", "slug": "hello"}`. It is valid for 15 minutes and for that one document.
2. The site reads the draft with it:
   `GET /delivery/v1/preview/{type}/{slug}?token=<token>`, sent with a delivery key with
   access **Preview**. The answer has the same shape as a published document and is
   `no-store`. [`@resotone/client`](client.md#the-preview-page) does this for a site.
3. A wrong document or a changed token is refused, with the code `invalid_preview_token`.

The Studio does this for you when a preview address is set under **Project settings > Preview**:
it opens the site's preview page with `{token}` filled in. The server needs `RESONANS_PREVIEW_SECRET`. A preview
token is for a person looking at a draft; do not use it in a build.

The **JSON** tab of the editor shows what the delivery API returns. For **Draft** that is what a
delivery key with access **Preview** gets with `?draft=true`, or a site with a preview token. A key
with access **Published** gets the published page only.

## What is not there

- No ordering, and no combining of changes except for a build hook.
- No per-target retry settings, and no "send again" for an older delivery than the last.
- No event for assets, users or settings, and none for a draft that is created, deleted or discarded.
- No signature a GitHub workflow can check (see above).
- No rate limit per target beyond a build hook's minute and the 4 requests in flight for the whole
  server.
