// @ts-check

/**
 * @typedef {{ x: number, z: number }} Place
 * @typedef {{ id: string, launcherId: string | null }} Newcomer
 */

const RINGS = 8;
const ORIGIN = { x: 0, z: 0 };
const SPOKES = 12;

/**
 * @param {Place} at
 * @param {Place} other
 * @returns {number}
 */
function distance(at, other) {
  return Math.hypot(at.x - other.x, at.z - other.z);
}

/**
 * @param {Place} at
 * @param {Map<string, Place>} placed
 * @param {number} gap
 * @returns {boolean} whether every place given is at least the gap away
 */
function clearOf(at, placed, gap) {
  for (const p of placed.values()) if (distance(at, p) < gap) return false;
  return true;
}

/**
 * @param {Place} near
 * @param {Map<string, Place>} placed
 * @param {number} gap the least distance between two places
 * @returns {Place | null} the first free place around the one given, nearest rings first
 */
export function freeNear(near, placed, gap) {
  for (let ring = 1; ring <= RINGS; ring++) {
    for (let spoke = 0; spoke < SPOKES; spoke++) {
      const a = (2 * Math.PI * spoke) / SPOKES;
      const at = { x: near.x + Math.cos(a) * gap * ring, z: near.z + Math.sin(a) * gap * ring };
      if (clearOf(at, placed, gap)) return at;
    }
  }
  return null;
}

/**
 * @param {Map<string, Place>} kept the places already given: they never move
 * @param {Newcomer[]} newcomers the sessions without a place, in order of arrival
 * @param {Map<string, Place>} fallback the places the crown gives, used without a launcher
 * @param {number} gap
 * @returns {Map<string, Place>} the kept places, with every newcomer placed: near its launcher, else at the crown's place when it is free, else the free place nearest to it, else near the origin
 */
export function keepPlaces(kept, newcomers, fallback, gap) {
  /** @type {Map<string, Place>} */
  const out = new Map(kept);
  for (const n of newcomers) {
    if (out.has(n.id)) continue;
    const launcher = n.launcherId ? out.get(n.launcherId) : undefined;
    const crown = fallback.get(n.id);
    const place = (launcher && freeNear(launcher, out, gap))
      || (crown && (clearOf(crown, out, gap) ? crown : freeNear(crown, out, gap)))
      || freeNear(ORIGIN, out, gap);
    if (place) out.set(n.id, place);
  }
  return out;
}

/**
 * @param {Map<string, Place>} kept
 * @param {string[][]} lineages the session codes of each column, oldest first
 */
export function adoptPlaces(kept, lineages) {
  const out = new Map(kept);
  for (const [root, ...later] of lineages) {
    if (out.has(root)) continue;
    const code = later.find((c) => out.has(c));
    if (code === undefined) continue;
    out.set(root, /** @type {Place} */ (out.get(code)));
    out.delete(code);
  }
  return out;
}

/**
 * @param {Map<string, Place>} kept the places kept so far, the only ones saved
 * @param {{ give: boolean, save: boolean }} placing what the lives read allows, see placingOf
 * @param {Newcomer[]} newcomers
 * @param {Map<string, Place>} fallback
 * @param {number} gap
 * @returns {{ shown: Map<string, Place>, kept: Map<string, Place> }} the places drawn now, and the places kept: the drawn ones once the lives have answered, else the ones before
 */
export function placesStep(kept, placing, newcomers, fallback, gap) {
  const shown = placing.give ? keepPlaces(kept, newcomers, fallback, gap) : kept;
  return { shown, kept: placing.save ? shown : kept };
}

/**
 * @param {boolean} crown whether the crown has given its places
 * @param {'none' | 'ok' | 'failed'} lives the answer of the lives read
 * @returns {{ give: boolean, save: boolean }} whether places may be given now, and whether they may be saved
 */
export function placingOf(crown, lives) {
  return { give: crown && lives !== 'none', save: lives === 'ok' };
}

/**
 * @param {Map<string, Place>} places
 * @returns {string} the places as text, for the browser's storage
 */
export function placesToText(places) {
  return JSON.stringify([...places].map(([id, p]) => [id, p.x, p.z]));
}

/**
 * @param {string | null} text
 * @returns {Map<string, Place>} the places read back; an unreadable text gives none
 */
export function placesOfText(text) {
  /** @type {Map<string, Place>} */
  const out = new Map();
  let rows = [];
  try {
    rows = JSON.parse(text || '[]');
  } catch {
    return out;
  }
  if (!Array.isArray(rows)) return out;
  for (const row of rows) {
    if (Array.isArray(row) && typeof row[0] === 'string' && Number.isFinite(row[1]) && Number.isFinite(row[2])) {
      out.set(row[0], { x: row[1], z: row[2] });
    }
  }
  return out;
}
