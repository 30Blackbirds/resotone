import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { parseOptions, seed } from '../seed-demo.mjs';
import { albumDocument, bandDocument, distinct, plan, slugify, tourDocument } from './seed-demo.mjs';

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

// An in-memory stand-in for the three endpoints the script uses.
function fakeApi({ rejectWith } = {}) {
  const docs = [];
  const calls = [];
  const json = (status, body) => new Response(JSON.stringify(body), { status });
  async function fetchImpl(url, init) {
    const { pathname, searchParams } = new URL(url);
    calls.push(`${init.method} ${pathname}`);
    assert.equal(init.headers.Authorization, 'Bearer tok');
    if (rejectWith) return json(rejectWith, { error: 'no' });
    if (init.method === 'GET') {
      return json(200, { documents: docs.filter((d) => d.type === searchParams.get('type')) });
    }
    if (pathname.endsWith('/publish')) {
      const d = docs.find((x) => pathname.includes(x.id));
      d.status = 'published';
      return json(200, d);
    }
    const body = JSON.parse(init.body);
    const d = { id: `id-${docs.length + 1}`, status: 'draft', ...body };
    docs.push(d);
    return json(201, d);
  }
  return { fetchImpl, docs, calls };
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
