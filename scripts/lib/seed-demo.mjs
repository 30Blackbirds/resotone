// Pure helpers for scripts/seed-demo.mjs: turn rockfaker's music-industry objects into Resotone
// documents, and decide which of them still have to be created. No network, no clock, no
// randomness, so every function here is testable with plain values.

export const LOCALES = ['da', 'en'];

const SLUG_MAX = 80;

/** A URL slug: lower-case ASCII letters, digits and single hyphens. */
export function slugify(text) {
  const folded = String(text)
    .toLowerCase()
    .replaceAll('æ', 'ae')
    .replaceAll('ø', 'o')
    .replaceAll('å', 'aa')
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '');
  const slug = folded
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, SLUG_MAX)
    .replace(/-+$/g, '');
  if (!slug) throw new Error(`cannot make a slug from ${JSON.stringify(text)}`);
  return slug;
}

const BIO = {
  da: (b) => `${b.name} er et ${b.genre}-band fra ${b.origin.city}, dannet i ${b.formedYear}.`,
  en: (b) => `${b.name} is a ${b.genre} band from ${b.origin.city}, formed in ${b.formedYear}.`,
};

const ALBUM_TEXT = {
  da: (a) => `${a.title} udkom i ${a.year} på ${a.label} og har ${a.tracks.length} numre.`,
  en: (a) => `${a.title} came out in ${a.year} on ${a.label} and has ${a.tracks.length} tracks.`,
};

const TOUR_TEXT = {
  da: (t) => `${t.name}: ${t.dates.length} koncerter, fra ${t.dates[0]?.date} til ${t.dates.at(-1)?.date}.`,
  en: (t) => `${t.name}: ${t.dates.length} shows, from ${t.dates[0]?.date} to ${t.dates.at(-1)?.date}.`,
};

function perLocale(table, value) {
  return Object.fromEntries(LOCALES.map((l) => [l, table[l](value)]));
}

export function bandSlug(band) {
  return slugify(band.name);
}

export function albumSlug(album) {
  return slugify(`${album.artist} ${album.title} ${album.year}`);
}

export function tourSlug(tour) {
  return slugify(`${tour.artist} ${tour.name}`);
}

/** The create-document request for a band. */
export function bandDocument(band) {
  return {
    type: 'band',
    slug: bandSlug(band),
    title: band.name,
    body: {
      bio: perLocale(BIO, band),
      genre: band.genre,
      formedYear: band.formedYear,
      origin: `${band.origin.city}, ${band.origin.country}`,
      members: band.members.map((m) => ({ name: m.name, stageName: m.stageName, instrument: m.instrument })),
    },
  };
}

/** The create-document request for an album; `artistId` is the band document's id. */
export function albumDocument(album, artistId) {
  return {
    type: 'album',
    slug: albumSlug(album),
    title: album.title,
    body: {
      artist: artistId,
      description: perLocale(ALBUM_TEXT, album),
      year: album.year,
      label: album.label,
      genre: album.genre,
      tracks: album.tracks.map((t) => ({
        number: t.number,
        title: t.title,
        durationSec: t.durationSec,
        bpm: t.bpm,
        key: t.key,
        isrc: t.isrc,
      })),
    },
  };
}

/** The create-document request for a tour; `artistId` is the band document's id. */
export function tourDocument(tour, artistId) {
  return {
    type: 'tour',
    slug: tourSlug(tour),
    title: tour.name,
    body: {
      artist: artistId,
      description: perLocale(TOUR_TEXT, tour),
      dates: tour.dates.map((d) => ({
        date: d.date,
        venue: d.venue,
        city: d.city,
        country: d.country,
        ticketPrice: d.ticketPrice,
      })),
    },
  };
}

/**
 * `count` items from `make()` with distinct slugs. The generator draws names from a small word
 * list, so a repeat is normal; it is redrawn, up to 50 times per item, and then it is an error.
 */
export function distinct(count, make, slugOf) {
  const out = [];
  const seen = new Set();
  for (let i = 0; i < count; i++) {
    for (let attempt = 0; ; attempt++) {
      if (attempt === 50) throw new Error('the generator keeps repeating itself; ask for fewer items');
      const item = make();
      if (!seen.has(slugOf(item))) {
        seen.add(slugOf(item));
        out.push(item);
        break;
      }
    }
  }
  return out;
}

/** Two documents of one type must not share a slug, or the second would be skipped as "existing". */
export function assertUniqueSlugs(kind, slugs) {
  const seen = new Set();
  for (const s of slugs) {
    if (seen.has(s)) throw new Error(`two ${kind} documents would share the slug ${s}`);
    seen.add(s);
  }
}

/**
 * Build the whole plan from generated data. Albums and tours whose artist is not among the
 * bands are an input error, not something to skip silently.
 */
export function plan(data) {
  const { bands = [], albums = [], tours = [] } = data;
  const names = new Set(bands.map((b) => b.name));
  for (const item of [...albums, ...tours]) {
    if (!names.has(item.artist)) throw new Error(`no band named ${JSON.stringify(item.artist)} for ${item.title ?? item.name}`);
  }
  assertUniqueSlugs('band', bands.map(bandSlug));
  assertUniqueSlugs('album', albums.map(albumSlug));
  assertUniqueSlugs('tour', tours.map(tourSlug));
  return { bands, albums, tours };
}

/** slug -> existing document, from an API list response. */
export function indexBySlug(documents) {
  return new Map(documents.map((d) => [d.slug, d]));
}

/** Count of what a run did, printed at the end. */
export function newCounts() {
  const kinds = ['band', 'album', 'tour'];
  return Object.fromEntries(kinds.map((k) => [k, { created: 0, existing: 0, published: 0 }]));
}
