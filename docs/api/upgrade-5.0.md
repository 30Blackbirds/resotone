# Upgrading a site to 5.0

**5.0 breaks a site that shows rich text.** A rich text value was a string of HTML; it is now
[Portable Text](rich-text.md), an array of blocks. Everything else in the delivery API is as in 4.x.

| | 4.x | 5.0 |
| --- | --- | --- |
| A rich text field | `"<p>Hello <strong>you</strong></p>"` | `[{"_type": "block", …}]` |
| An empty one | left out, or `""` | left out |
| `format` on the `rich_text` component | `"html"` | `"portable_text"` |
| A link to a page | an address typed by hand | `page: {id, type, slug}`, always the current one |

## What to change in a site

1. Find every place a rich text is shown: `v-html`, `dangerouslySetInnerHTML`, `{@html}`,
   `set:html`. Each becomes a Portable Text component
   ([example](rich-text.md#showing-it)). A sanitizer that was there for this is no longer needed.
2. Find code that treats the value as text, such as a summary or a reading time. Take the words with
   `toPlainText` from `@portabletext/toolkit`.
3. Let the site take both for as long as it runs against 4.x:

   ```js
   const isHtml = typeof value === 'string'
   ```

4. Deploy the site, then upgrade Resotone.
5. Anything that writes through the API or MCP must send Portable Text. HTML is a 422.

## What to do on the server

1. Take a backup.
2. Upgrade to 5.0. Every older text is converted when it is read, so the site, the preview, Studio
   and History are right at once.
3. `resotone richtext-backfill` says what it would change, and changes nothing. It gives ids and
   counts, never content. Run it as the role `resotone migrate` runs as: it reads every project, and
   stops with an error as the role of the server. With `compose.yml`:
   `docker compose run --rm migrate richtext-backfill`.
4. `resotone richtext-backfill --apply` stores the converted texts: published pages, drafts, planned
   versions and the bin. It can run while people work: a page somebody saves meanwhile is skipped,
   so run it again until it changes nothing. A row it cannot convert is named and left alone.

Steps 2 to 4 can be days apart, and the command is safe to run twice. Published addresses, versions
and dates do not change. History keeps what it holds, and is converted when a version is shown or
restored.

What is kept: paragraphs, line breaks, headings, bold, italic, underline, strikethrough, code, lists
inside lists, quotes and links. The words are always kept, also of HTML that is broken. Scripts,
styles, frames and unsafe addresses are not, as in 4.x.

## Going back to 4.x

4.x delivers a Portable Text value as it is, but its editor cannot show one, and saving the field
there replaces the text. This is true of anything saved in 5.0, whether the command has run or not.
To go back, restore the backup; if that is not possible, do not edit rich text in 4.x.
