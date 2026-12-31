import { ROUNDINGS, nameAt, placesOf } from './names-hidden-words-pure.ts';
import type { NameKind } from './names-hidden-words-pure.ts';

export type KnownPlaces = Partial<Record<NameKind, [real: string, place: number][]>>;

export interface NameBook {
  learn: (kind: NameKind, reals: Iterable<string>) => void;
  shown: (kind: NameKind, real: string) => string;
  places: () => KnownPlaces;
}

// A handle compares with its '@', which sorts after the digits and before every letter.
const ENDING: Partial<Record<NameKind, string>> = { who: '@' };
const SPREAD = 0.618;

const byText = (one: string, two: string): number => (one < two ? -1 : one > two ? 1 : 0);

function pickPlace(kind: NameKind, target: number, low: number, high: number, avoided: Set<string>): number {
  const roundings = ROUNDINGS[kind === 'code' ? 'code' : 'word'];
  const fits = (place: number) => place > low && place < high && !avoided.has(nameAt(kind, place).toLowerCase());
  for (const rounding of roundings) {
    const place = Math.round(target / rounding) * rounding;
    if (fits(place)) return place;
  }
  for (let place = low + 1; place < high; place++) if (fits(place)) return place;
  return -1;
}

/** Gives every real name an invented one that sorts in the same place among the others of its kind. */
export function createNameBook(known: KnownPlaces = {}): NameBook {
  const books = new Map<NameKind, Map<string, number>>();
  const reals = new Set<string>();
  const bookOf = (kind: NameKind) => {
    let book = books.get(kind);
    if (!book) books.set(kind, book = new Map());
    return book;
  };
  for (const [kind, entries] of Object.entries(known) as [NameKind, [string, number][]][]) {
    for (const [real, place] of entries) { bookOf(kind).set(real, place); reals.add(real.toLowerCase()); }
  }

  function anyPlace(kind: NameKind, target: number): number {
    const taken = new Set(bookOf(kind).values()), all = placesOf(kind);
    for (let step = 0; step < all; step++) {
      const place = (target + step) % all;
      if (!taken.has(place) && !reals.has(nameAt(kind, place).toLowerCase())) return place;
    }
    return target;
  }

  function seat(kind: NameKind, newcomers: string[], low: number, high: number) {
    const book = bookOf(kind), step = (high - low) / (newcomers.length + 1);
    let before = low;
    newcomers.forEach((real, rank) => {
      const swing = kind === 'code' ? (((rank + 1) * SPREAD) % 1 - 0.5) * 0.6 : 0;
      const place = pickPlace(kind, low + step * (rank + 1 + swing), before, Math.ceil(high - (newcomers.length - rank - 1)), reals);
      book.set(real, place < 0 ? anyPlace(kind, Math.max(0, before)) : place);
      if (place >= 0) before = place;
    });
  }

  function learn(kind: NameKind, names: Iterable<string>) {
    const book = bookOf(kind), ending = ENDING[kind] || '';
    const compare = (one: string, two: string) => byText(one + ending, two + ending);
    const newcomers = [...new Set(names)].filter((real) => !book.has(real)).sort(compare);
    if (!newcomers.length) return;
    for (const real of newcomers) reals.add(real.toLowerCase());
    const seated = [...book].sort((one, two) => one[1] - two[1]);
    let from = 0, low = -1;
    for (const [real, place] of [...seated, [null, placesOf(kind)] as const]) {
      const start = from;
      while (from < newcomers.length && (real === null || compare(newcomers[from], real) < 0)) from += 1;
      if (from > start) seat(kind, newcomers.slice(start, from), low, place);
      low = place;
    }
  }

  return {
    learn,
    shown(kind, real) {
      if (!bookOf(kind).has(real)) learn(kind, [real]);
      return nameAt(kind, bookOf(kind).get(real) as number);
    },
    places: () => Object.fromEntries([...books].map(([kind, book]) => [kind, [...book]])),
  };
}
