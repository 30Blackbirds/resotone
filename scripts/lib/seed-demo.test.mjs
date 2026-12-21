import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { parseOptions, seed } from '../seed-demo.mjs';
import {
  albumDocument,
  albumSlug,
  bandDocument,
  bandSlug,
  decadeTag,
  distinct,
  listsFor,
  plan,
  projectTags,
  slugify,
  tagsFor,
  tourDocument,
} from './seed-demo.mjs';

// Two bands, the first band's album and its tour, from the rockfaker fixture every test reads.
const fixture = JSON.parse(readFileSync(new URL('../../internal/testfake/rockfaker.seed-42.json', import.meta.url), 'utf8'));
const sample = { bands: fixture.bands.slice(0, 2), albums: fixture.albums.slice(0, 1), tours: fixture.tours.slice(0, 1) };
const [band] = sample.bands;

test('slugify folds Danish letters and keeps slugs storable', () => {
  assert.equal(slugify('Æble Ørken'), 'aeble-orken');
  assert.equal(slugify('Blå  Åen!'), 'blaa-aaen');
  assert.equal(slugify("Lil' Bass & Co."), 'lil-bass-co');
  assert.match(slugify('x'.repeat(300)), /^[a-z0-9]+(-[a-z0-9]+)*$/);
  assert.throws(() => slugify('!!!'));
});

test('band maps to a document with one bio per locale', () => {
  const doc = bandDocument(sample.bands[0]);
  assert.equal(doc.type, 'band');
  assert.equal(doc.slug, slugify(band.name));
  assert.equal(doc.title, band.name);
  assert.deepEqual(Object.keys(doc.body.bio), ['da', 'en']);
  assert.equal(doc.body.origin, `${band.origin.city}, ${band.origin.country}`);
  assert.equal(doc.body.members.length, band.members.length);
  assert.deepEqual(Object.keys(doc.body.members[0]), ['name', 'stageName', 'instrument']);
});

test('album and tour carry the artist id and only fields the schema has', () => {
  const [source] = sample.albums;
  const album = albumDocument(source, 'band-id');
  assert.equal(album.body.artist, 'band-id');
  assert.equal(album.slug, `${slugify(band.name)}-${slugify(source.title)}-${source.year}`);
  assert.equal('timeSignature' in album.body.tracks[0], false);
  const tour = tourDocument(sample.tours[0], 'band-id');
  assert.equal(tour.body.artist, 'band-id');
  assert.equal(tour.body.dates[0].date, sample.tours[0].dates[0].date);
});

test('plan refuses an album of an unknown band and duplicate slugs', () => {
  assert.throws(() => plan({ bands: [], albums: sample.albums }), /no band named/);
  assert.throws(() => plan({ bands: [sample.bands[0], sample.bands[0]] }), /share the slug/);
});

test('options come from flags or environment, and a token is needed to write', () => {
  const env = { RESOTONE_API_URL: 'https://demo.example/', RESOTONE_TOKEN: 't' };
  const o = parseOptions(['--input', 'x.json'], env);
  assert.equal(o.url, 'https://demo.example');
  assert.equal(o.token, 't');
  assert.throws(() => parseOptions(['--input', 'x.json'], { RESOTONE_API_URL: 'https://a' }), /token/);
  assert.doesNotThrow(() => parseOptions(['--input', 'x.json', '--dry-run'], { RESOTONE_API_URL: 'https://a' }));
  assert.throws(() => parseOptions(['--input', 'x.json'], { RESOTONE_TOKEN: 't' }), /URL/);
  assert.throws(() => parseOptions([], env), /--rockfaker/);
  assert.throws(() => parseOptions(['--input', 'x', '--bands=-1'], env), /whole number/);
});

// An in-memory stand-in for the endpoints the script uses.
function fakeApi({ rejectWith } = {}) {
  const docs = [];
  const lists = new Map(); // name -> values
  const tags = [];
  const calls = [];
  const json = (status, body) => new Response(JSON.stringify(body), { status });
  async function fetchImpl(url, init) {
    const { pathname, searchParams } = new URL(url);
    calls.push(`${init.method} ${pathname}`);
    assert.equal(init.headers.Authorization, 'Bearer tok');
    if (rejectWith) return json(rejectWith, { error: 'no' });
    const body = init.body ? JSON.parse(init.body) : undefined;
    const entries = pathname.match(/^\/api\/v1\/lists\/([^/]+)\/entries$/);
    if (entries) {
      const values = lists.get(decodeURIComponent(entries[1]));
      if (init.method === 'GET') return json(200, { entries: values.map((value) => ({ value, names: {} })), total: values.length });
      values.push(...body.entries.map((e) => e.value));
      return json(201, { entries: body.entries });
    }
    if (pathname === '/api/v1/lists') {
      if (init.method === 'GET') return json(200, { lists: [...lists.keys()].map((name) => ({ name })) });
      lists.set(body.name, []);
      return json(201, body);
    }
    if (pathname === '/api/v1/tags') {
      if (init.method === 'GET') return json(200, { tags });
      tags.push(body);
      return json(201, body);
    }
    if (init.method === 'GET') {
      return json(200, { documents: docs.filter((d) => d.type === searchParams.get('type')) });
    }
    if (init.method === 'PATCH') {
      const d = docs.find((x) => pathname.endsWith(`/${x.id}`));
      for (const t of body.tags) assert.ok(tags.some((x) => x.name === t), `tag ${t} must exist first`);
      d.tags = body.tags;
      return json(200, d);
    }
    if (pathname.endsWith('/publish')) {
      const d = docs.find((x) => pathname.includes(x.id));
      d.status = 'published';
      return json(200, d);
    }
    const d = { id: `id-${docs.length + 1}`, status: 'draft', tags: [], ...body };
    docs.push(d);
    return json(201, d);
  }
  return { fetchImpl, docs, lists, tags, calls };
}

const opts = { url: 'https://demo.example', token: 'tok', dryRun: false };

test('a run creates and publishes everything, a second run creates nothing', async () => {
  const api = fakeApi();
  const first = await seed(opts, sample, api.fetchImpl, () => {});
  assert.deepEqual(first.band, { created: 2, existing: 0, published: 2 });
  assert.deepEqual(first.album, { created: 1, existing: 0, published: 1 });
  assert.deepEqual(first.tour, { created: 1, existing: 0, published: 1 });
  assert.equal(api.docs.length, 4);
  assert.ok(api.docs.every((d) => d.status === 'published'));
  const album = api.docs.find((d) => d.type === 'album');
  assert.equal(album.body.artist, api.docs.find((d) => d.slug === slugify(band.name)).id);

  const again = await seed(opts, sample, api.fetchImpl, () => {});
  assert.equal(again.band.created + again.album.created + again.tour.created, 0);
  assert.equal(again.band.existing, 2);
  assert.equal(api.docs.length, 4);
});

test('an existing band is reused as the artist of a new album', async () => {
  const api = fakeApi();
  await seed(opts, { bands: sample.bands }, api.fetchImpl, () => {});
  const counts = await seed(opts, sample, api.fetchImpl, () => {});
  assert.equal(counts.band.created, 0);
  assert.equal(counts.album.created, 1);
  assert.equal(api.docs.find((d) => d.type === 'album').body.artist, api.docs[0].id);
});

test('dry run writes nothing', async () => {
  const api = fakeApi();
  const counts = await seed({ ...opts, dryRun: true }, sample, api.fetchImpl, () => {});
  assert.equal(counts.band.created, 2);
  assert.equal(api.docs.length, 0);
  assert.ok(api.calls.every((c) => c.startsWith('GET ')));
});

test('an API refusal stops the run with the status in the message', async () => {
  const api = fakeApi({ rejectWith: 401 });
  await assert.rejects(seed(opts, sample, api.fetchImpl, () => {}), /401/);
});

test('distinct redraws repeats and gives up when the generator cannot vary', () => {
  const names = ['a', 'a', 'b', 'a', 'c'];
  const got = distinct(3, () => ({ name: names.shift() }), (x) => x.name);
  assert.deepEqual(got.map((x) => x.name), ['a', 'b', 'c']);
  assert.throws(() => distinct(2, () => ({ name: 'same' }), (x) => x.name), /repeating/);
});

// The sample's facts the list and tag tests check against: its touring band, the band that does
// not tour, the genres and labels its documents store, and the decades they were made in.
const [touring, settled] = sample.bands;
const [album] = sample.albums;
const uniq = (xs) => [...new Set(xs)].sort();
const genres = uniq([...sample.bands.map((b) => b.genre), album.genre]);
const decades = uniq([...sample.bands.map((b) => decadeTag(b.formedYear)), decadeTag(album.year)]);
const touringTags = uniq([decadeTag(touring.formedYear), 'on-tour']);

test('decade tags and the touring tag follow the data', () => {
  assert.equal(decadeTag(1977), '1970s');
  assert.equal(decadeTag(2004), '2000s');
  assert.throws(() => decadeTag('1977'), /no decade/);
  assert.equal(sample.tours[0].artist, touring.name, 'fixture: the sample tour is the first band\'s');
  const tags = tagsFor(sample);
  assert.deepEqual(tags.get(`band/${bandSlug(touring)}`), touringTags);
  assert.deepEqual(tags.get(`band/${bandSlug(settled)}`), [decadeTag(settled.formedYear)]);
  assert.deepEqual(tags.get(`album/${albumSlug(album)}`), [decadeTag(album.year)]);
  assert.deepEqual([...tags.keys()].filter((k) => k.startsWith('tour/')).map((k) => tags.get(k)), [['on-tour']]);
  assert.deepEqual(projectTags(tags), [
    ...decades.map((d) => ({ name: d, label: d })),
    { name: 'on-tour', label: 'On tour' },
  ]);
  for (const t of projectTags(tags)) assert.match(t.name, /^[a-z0-9][a-z0-9_-]{0,62}$/);
});

test('the lists hold exactly the values the documents store', () => {
  const lists = listsFor(sample);
  assert.deepEqual(lists.map((l) => l.name), ['genres', 'labels']);
  assert.deepEqual(lists[0].values, genres);
  assert.deepEqual(lists[1].values, [album.label]);
  for (const l of lists) assert.match(l.name, /^[a-z][a-z0-9_]{0,62}$/);
  assert.deepEqual(listsFor({ bands: [] }), []);
});

test('a run makes the lists and tags, tags the documents, and a second run adds nothing', async () => {
  const api = fakeApi();
  const first = await seed(opts, sample, api.fetchImpl, () => {});
  assert.deepEqual(first.list, { created: 2, existing: 0, entries: genres.length + 1 });
  assert.deepEqual(first.tag, { created: decades.length + 1, existing: 0 });
  assert.equal(first.tagged, 4);
  assert.deepEqual(api.lists.get('genres'), genres);
  assert.deepEqual(api.docs.find((d) => d.slug === bandSlug(touring)).tags, touringTags);

  const again = await seed(opts, sample, api.fetchImpl, () => {});
  assert.deepEqual(again.list, { created: 0, existing: 2, entries: 0 });
  assert.deepEqual(again.tag, { created: 0, existing: decades.length + 1 });
  assert.equal(again.tagged, 0);
});

test('a re-run keeps a tag put on by hand and fills a value added to the data', async () => {
  const api = fakeApi();
  await seed(opts, sample, api.fetchImpl, () => {});
  api.tags.push({ name: 'favourite', label: 'favourite' });
  const doc = api.docs.find((d) => d.slug === bandSlug(settled));
  doc.tags = ['favourite'];
  const more = structuredClone(sample);
  const newGenre = fixture.tags.find((g) => !genres.includes(g));
  more.albums[0].genre = newGenre;
  const counts = await seed(opts, more, api.fetchImpl, () => {});
  assert.deepEqual(doc.tags, uniq([decadeTag(settled.formedYear), 'favourite']));
  assert.equal(counts.list.entries, 1);
  assert.ok(api.lists.get('genres').includes(newGenre));
});

test('dry run names the lists, tags and tagging it would do', async () => {
  const api = fakeApi();
  const lines = [];
  await seed({ ...opts, dryRun: true }, sample, api.fetchImpl, (l) => lines.push(l));
  assert.ok(lines.includes('would create list genres'));
  assert.ok(lines.includes('would create tag on-tour'));
  assert.ok(lines.includes(`would tag band ${bandSlug(touring)}: ${touringTags.join(', ')}`));
  assert.equal(api.lists.size + api.tags.length, 0);
});
