#!/usr/bin/env node
// gen-testdata.mjs — write the fake data every Resotone test reads, from rockfaker with a fixed seed.
//
//   node scripts/gen-testdata.mjs --rockfaker ../rockfaker           # rewrite the fixture
//   node scripts/gen-testdata.mjs --rockfaker ../rockfaker --check   # fail if it drifted
//
// rockfaker (MIT, github.com/30Blackbirds/rockfaker) is a checkout with `dist/` built; it is only
// imported, nothing in it is written. The output is one committed JSON file that the Go helper
// (internal/testfake) embeds and the Studio helper (studio/test/fake.ts) imports, so CI never
// needs the checkout. Same seed and same rockfaker give the same bytes: there is no clock in it.

import { readFile, writeFile } from 'node:fs/promises';
import { parseArgs } from 'node:util';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { resolve } from 'node:path';

export const FIXTURE = fileURLToPath(new URL('../internal/testfake/rockfaker.seed-42.json', import.meta.url));

const USAGE = `usage: gen-testdata.mjs (--rockfaker DIR) [--check] [--out FILE]

  --rockfaker  rockfaker checkout with dist/ built (or ROCKFAKER_DIR)
  --check      compare with the committed fixture and exit 1 if it differs; writes nothing
  --out        where to write (default internal/testfake/rockfaker.seed-42.json)`;

// Changing any of these changes every test's data: regenerate and commit the fixture with it.
const SEED = 42;
const LOCALE = 'da';
const ORGANISATIONS = 3;
const MEMBERS = { admins: 1, teachers: 2, learners: 5 };
const BANDS = 6;
const VENUES = 6;
const TOURS = 2;
const TAGS = 8;
const TEXTS = 6;

const NORDIC = /[æøåÆØÅ]/;

/** `count` distinct values of `make()`, compared by `key`; throws rather than loop forever. */
function distinct(count, make, key = (v) => v) {
  const seen = new Map();
  for (let tries = 0; seen.size < count; tries++) {
    if (tries > count * 50) throw new Error(`rockfaker gave fewer than ${count} distinct values`);
    const v = make();
    if (!seen.has(key(v))) seen.set(key(v), v);
  }
  return [...seen.values()];
}

/** Build the fixture from a rockfaker module. Pure apart from the faker's own seeded state. */
export function build(rockfaker) {
  const faker = rockfaker.createRockstarFaker({ locale: LOCALE, seed: SEED });
  const organisations = faker.education.organisations(ORGANISATIONS);
  const names = new Set();
  const people = organisations
    .flatMap((org) =>
      faker.education.members(org, MEMBERS, { names: 'locale' }).map((m) => ({ ...m, organisation: org.slug })),
    )
    .filter((p) => !names.has(p.name) && names.add(p.name));
  const bands = distinct(BANDS, () => faker.industry.band(), (b) => b.name);
  const albums = bands.map((b) => faker.industry.album(b.name));
  const venues = distinct(VENUES, () => faker.industry.venue(), (v) => v.name);
  const tours = bands.slice(0, TOURS).map((b) => faker.industry.tour({ artist: b.name }));
  const tags = distinct(TAGS, () => faker.band.genre());
  const texts = distinct(TEXTS, () => faker.industry.term().definition);

  const data = {
    source: { name: 'rockfaker', license: 'MIT', seed: SEED, locale: LOCALE },
    organisations,
    people,
    bands,
    albums,
    venues,
    tours,
    tags,
    texts,
  };
  check(data);
  return data;
}

/** The promises the helpers make to tests; a rockfaker change that breaks one fails here, not there. */
function check(data) {
  const emails = new Set(data.people.map((p) => p.email));
  if (emails.size !== data.people.length) throw new Error('two people share an email');
  for (const p of data.people) {
    if (!/^[a-z0-9.]+@[a-z0-9-]+\.example\.test$/.test(p.email)) throw new Error(`unexpected email ${p.email}`);
  }
  if (!data.people.some((p) => NORDIC.test(p.name))) throw new Error('no person with æ, ø or å in the name');
  if (!data.people.some((p) => !NORDIC.test(p.name))) throw new Error('every person has æ, ø or å in the name');
  if (data.people.length < 16) throw new Error(`only ${data.people.length} distinct people`);
}

export function serialise(data) {
  return `${JSON.stringify(data, null, 2)}\n`;
}

async function main(argv) {
  const { values } = parseArgs({
    args: argv,
    options: {
      rockfaker: { type: 'string' },
      check: { type: 'boolean', default: false },
      out: { type: 'string', default: FIXTURE },
      help: { type: 'boolean', default: false },
    },
  });
  if (values.help) return console.log(USAGE);
  const dir = values.rockfaker ?? process.env.ROCKFAKER_DIR;
  if (!dir) throw new Error(`give --rockfaker DIR\n\n${USAGE}`);
  const rockfaker = await import(pathToFileURL(resolve(dir, 'dist/index.js')).href);
  const text = serialise(build(rockfaker));
  if (values.check) {
    const committed = await readFile(values.out, 'utf8');
    if (committed !== text) {
      console.error(`${values.out} differs from rockfaker; run without --check and commit it`);
      process.exitCode = 1;
      return;
    }
    return console.log(`${values.out} matches rockfaker`);
  }
  await writeFile(values.out, text);
  console.log(`wrote ${values.out}`);
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2)).catch((err) => {
    console.error(err.message);
    process.exitCode = 1;
  });
}
