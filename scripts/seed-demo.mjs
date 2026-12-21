#!/usr/bin/env node
// seed-demo.mjs — fill a Resotone project that has the demo components (band, album, tour;
// see the README) with fake music-industry content, through its own HTTP API.
// It also makes the lists the documents' values come from (genres, labels) and project tags
// (the decade, `on-tour`), and puts those tags on the documents.
//
//   RESOTONE_API_URL=https://demo.example RESOTONE_TOKEN=... \
//     node scripts/seed-demo.mjs --rockfaker ../rockfaker
//
// Data: either `--rockfaker <dir>`, a checkout of rockfaker with `dist/` built, which is only
// imported (nothing in it is written), or `--input <file>`, JSON shaped
// {"bands": [...], "albums": [...], "tours": [...]} as rockfaker's industry module produces.
// The data is generated and fake; no real person or band is in it.
//
// Safe to run again: a document is looked up by type and slug first, and one that exists is left
// as it is, except that a missing seed tag is added (its other tags stay). Lists, values and tags
// that exist are left alone. New documents are published, so the delivery API serves them. The URL and the token
// come from the flags or the environment, never from a file in this repository.

import { readFile } from 'node:fs/promises';
import { parseArgs } from 'node:util';
import { pathToFileURL } from 'node:url';
import { resolve } from 'node:path';
import {
  albumDocument,
  albumSlug,
  bandDocument,
  bandSlug,
  distinct,
  indexBySlug,
  listsFor,
  newCounts,
  plan,
  projectTags,
  tagsFor,
  tourDocument,
} from './lib/seed-demo.mjs';

const USAGE = `usage: seed-demo.mjs [--url URL] [--token TOKEN] (--rockfaker DIR | --input FILE)
                    [--seed N] [--bands N] [--albums N] [--tours N] [--locale da|en] [--dry-run]

  --url        API base URL (or RESOTONE_API_URL)
  --token      bearer token with the admin role (lists and tags need it) (or RESOTONE_TOKEN); prefer the variable, a flag shows in ps
  --rockfaker  rockfaker checkout with dist/ built (or ROCKFAKER_DIR)
  --input      JSON file of bands, albums and tours instead of rockfaker
  --seed       rockfaker seed (default 42)
  --bands      bands to generate (default 8)
  --albums     albums per band (default 2)
  --tours      tours, for the first N bands (default 4)
  --locale     rockfaker locale (default da)
  --dry-run    print what would be created and change nothing`;

export function parseOptions(argv, env) {
  const { values } = parseArgs({
    args: argv,
    options: {
      url: { type: 'string' },
      token: { type: 'string' },
      rockfaker: { type: 'string' },
      input: { type: 'string' },
      seed: { type: 'string', default: '42' },
      bands: { type: 'string', default: '8' },
      albums: { type: 'string', default: '2' },
      tours: { type: 'string', default: '4' },
      locale: { type: 'string', default: 'da' },
      'dry-run': { type: 'boolean', default: false },
      help: { type: 'boolean', default: false },
    },
  });
  const opts = {
    help: values.help,
    url: (values.url ?? env.RESOTONE_API_URL ?? '').replace(/\/+$/, ''),
    token: values.token ?? env.RESOTONE_TOKEN ?? '',
    rockfaker: values.rockfaker ?? env.ROCKFAKER_DIR ?? '',
    input: values.input ?? '',
    seed: Number(values.seed),
    bands: Number(values.bands),
    albums: Number(values.albums),
    tours: Number(values.tours),
    locale: values.locale,
    dryRun: values['dry-run'],
  };
  if (opts.help) return opts;
  for (const k of ['seed', 'bands', 'albums', 'tours']) {
    if (!Number.isInteger(opts[k]) || opts[k] < 0) throw new Error(`--${k} must be a whole number, 0 or more`);
  }
  if (!opts.url) throw new Error('an API base URL is required (--url or RESOTONE_API_URL)');
  if (!/^https?:\/\//.test(opts.url)) throw new Error('the API base URL must start with http:// or https://');
  if (!opts.dryRun && !opts.token) throw new Error('a bearer token is required (--token or RESOTONE_TOKEN)');
  if (!opts.rockfaker && !opts.input) throw new Error('give --rockfaker DIR or --input FILE');
  return opts;
}

/** Generate the data with rockfaker's industry module. The checkout is read, never written. */
export async function generate(opts) {
  const mod = await import(pathToFileURL(resolve(opts.rockfaker, 'dist/index.js')).href);
  const faker = mod.createRockstarFaker({ locale: opts.locale, seed: opts.seed });
  const bands = distinct(opts.bands, () => faker.industry.band(), bandSlug);
  const albums = bands.flatMap((b) => distinct(opts.albums, () => faker.industry.album(b.name), albumSlug));
  const tours = bands.slice(0, opts.tours).map((b) => faker.industry.tour({ artist: b.name }));
  return { bands, albums, tours };
}

async function loadData(opts) {
  if (opts.input) return JSON.parse(await readFile(opts.input, 'utf8'));
  return generate(opts);
}

function client(opts, fetchImpl) {
  async function call(method, path, body) {
    const res = await fetchImpl(`${opts.url}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${opts.token}`,
        Accept: 'application/json',
        ...(body ? { 'Content-Type': 'application/json' } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    const text = await res.text();
    if (!res.ok) throw new Error(`${method} ${path} -> ${res.status} ${text.slice(0, 300)}`);
    return text ? JSON.parse(text) : null;
  }
  return {
    // All documents of a type, drafts and published; the bin is not listed, so a binned slug is free.
    async list(type) {
      return (await call('GET', `/api/v1/documents?type=${encodeURIComponent(type)}`)).documents ?? [];
    },
    create: (doc) => call('POST', '/api/v1/documents', doc),
    publish: (id) => call('POST', `/api/v1/documents/${id}/publish`),
    // Tags apply at once, outside the draft, so a PATCH is all it takes.
    setTags: (id, tags) => call('PATCH', `/api/v1/documents/${id}`, { tags }),
    lists: async () => (await call('GET', '/api/v1/lists')).lists ?? [],
    createList: (name, label) => call('POST', '/api/v1/lists', { name, label }),
    entries: async (list) =>
      (await call('GET', `/api/v1/lists/${encodeURIComponent(list)}/entries?limit=500`)).entries ?? [],
    addEntries: (list, values) =>
      call('POST', `/api/v1/lists/${encodeURIComponent(list)}/entries`, {
        entries: values.map((value) => ({ value, names: {} })),
      }),
    tags: async () => (await call('GET', '/api/v1/tags')).tags ?? [],
    createTag: (name, label) => call('POST', '/api/v1/tags', { name, label }),
  };
}

/** Run the plan against the API. Returns counts per type. */
export async function seed(opts, data, fetchImpl = fetch, log = console.log) {
  const { bands, albums, tours } = plan(data);
  const counts = newCounts();
  const api = client(opts, fetchImpl);
  const wantTags = tagsFor({ bands, albums, tours });

  // Lists and tags first: a document can only carry a tag the project has.
  const haveLists = new Set((await api.lists()).map((l) => l.name));
  for (const list of listsFor({ bands, albums })) {
    const fresh = !haveLists.has(list.name);
    const have = fresh ? new Set() : new Set((await api.entries(list.name)).map((e) => e.value));
    const missing = list.values.filter((v) => !have.has(v));
    counts.list[fresh ? 'created' : 'existing']++;
    counts.list.entries += missing.length;
    if (opts.dryRun) {
      if (fresh) log(`would create list ${list.name}`);
      if (missing.length) log(`would add ${missing.length} values to list ${list.name}`);
      continue;
    }
    if (fresh) await api.createList(list.name, list.label);
    if (missing.length) await api.addEntries(list.name, missing);
  }
  const haveTags = new Set((await api.tags()).map((t) => t.name));
  for (const tag of projectTags(wantTags)) {
    if (haveTags.has(tag.name)) {
      counts.tag.existing++;
      continue;
    }
    counts.tag.created++;
    if (opts.dryRun) log(`would create tag ${tag.name}`);
    else await api.createTag(tag.name, tag.label);
  }

  // Adds the seed's tags to a document and keeps any it already has: a re-run never takes
  // away a tag someone put on by hand.
  async function tag(doc, slug) {
    const want = wantTags.get(`${doc.type}/${slug}`) ?? [];
    const has = doc.tags ?? [];
    const all = [...new Set([...has, ...want])].sort();
    if (all.length === has.length) return;
    counts.tagged++;
    if (opts.dryRun) log(`would tag ${doc.type} ${slug}: ${want.join(', ')}`);
    else await api.setTags(doc.id, all);
  }

  async function ensure(doc) {
    const existing = indexBySlug(await listOnce(doc.type)).get(doc.slug);
    if (existing) {
      counts[doc.type].existing++;
      await tag({ ...existing, type: doc.type }, doc.slug);
      return existing;
    }
    if (opts.dryRun) {
      counts[doc.type].created++;
      log(`would create ${doc.type} ${doc.slug}`);
      const ghost = { id: `dry-run:${doc.slug}`, status: 'draft', type: doc.type };
      await tag(ghost, doc.slug);
      return ghost;
    }
    const made = await api.create(doc);
    counts[doc.type].created++;
    const live = await api.publish(made.id);
    counts[doc.type].published++;
    await tag({ ...live, type: doc.type }, doc.slug);
    return live;
  }

  const lists = new Map();
  async function listOnce(type) {
    if (!lists.has(type)) lists.set(type, await api.list(type));
    return lists.get(type);
  }

  const bandIds = new Map();
  for (const b of bands) bandIds.set(b.name, (await ensure(bandDocument(b))).id);
  for (const a of albums) await ensure(albumDocument(a, bandIds.get(a.artist)));
  for (const t of tours) await ensure(tourDocument(t, bandIds.get(t.artist)));
  return counts;
}

async function main() {
  let opts;
  try {
    opts = parseOptions(process.argv.slice(2), process.env);
  } catch (err) {
    console.error(`${err.message}\n\n${USAGE}`);
    process.exit(2);
  }
  if (opts.help) {
    console.log(USAGE);
    return;
  }
  const data = await loadData(opts);
  const counts = await seed(opts, data);
  console.log(opts.dryRun ? 'dry run, nothing written' : 'done');
  for (const type of ['band', 'album', 'tour']) {
    const c = counts[type];
    console.log(`${type}: created ${c.created}, already there ${c.existing}, published ${c.published}`);
  }
  console.log(`lists: created ${counts.list.created}, already there ${counts.list.existing}, values added ${counts.list.entries}`);
  console.log(`tags: created ${counts.tag.created}, already there ${counts.tag.existing}; documents tagged ${counts.tagged}`);
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  main().catch((err) => {
    console.error(err.message);
    process.exit(1);
  });
}
