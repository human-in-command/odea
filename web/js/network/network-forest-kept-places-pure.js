// @ts-check

/**
 * @typedef {{ x: number, z: number }} Place
 * @typedef {{ id: string, launcherId: string | null }} Newcomer
 */

const RINGS = 8;
const ORIGIN = { x: 0, z: 0 };
const SPOKES = 12;
const FOREST_TARGET_RADIUS = 2000;
const FOREST_MAX_RADIUS = 2200;
const COMPACT_COUNT = 20;
const MIN_NN_FLOOR = 10;

/**
 * @param {Map<string, Place>} places
 * @param {number} gap
 * @returns {Map<string, Place>} places coherently dilated around the origin to Forest scale with spacing at least gap
 */
export function scaleForestPlaces(places, gap) {
  const entries = [...places.entries()];
  if (entries.length === 0) return new Map();
  if (entries.length === 1) return new Map([[entries[0][0], { x: 0, z: 0 }]]);
  let minX = Infinity, maxX = -Infinity, minZ = Infinity, maxZ = -Infinity;
  for (const [, p] of entries) {
    if (p.x < minX) minX = p.x;
    if (p.x > maxX) maxX = p.x;
    if (p.z < minZ) minZ = p.z;
    if (p.z > maxZ) maxZ = p.z;
  }
  const cx = (minX + maxX) / 2, cz = (minZ + maxZ) / 2;
  let rMax = 0;
  for (const [, p] of entries) rMax = Math.max(rMax, Math.hypot(p.x - cx, p.z - cz));
  if (!(rMax > 1e-6)) return new Map(entries.map(([id]) => [id, { x: 0, z: 0 }]));
  /** @type {number[]} */
  const nns = [];
  for (let i = 0; i < entries.length; i++) {
    let best = Infinity;
    for (let j = 0; j < entries.length; j++) {
      if (i === j) continue;
      const d = Math.hypot(entries[i][1].x - entries[j][1].x, entries[i][1].z - entries[j][1].z);
      if (d > 1e-3 && d < best) best = d;
    }
    if (Number.isFinite(best)) nns.push(best);
  }
  nns.sort((a, b) => a - b);
  const nn = nns.length ? nns[Math.floor(nns.length * 0.2)] : rMax;
  const kGap = gap / Math.max(MIN_NN_FLOOR, nn);
  const targetR = entries.length >= COMPACT_COUNT ? FOREST_TARGET_RADIUS : rMax;
  const k = rMax >= FOREST_MAX_RADIUS ? 1 : Math.min(FOREST_MAX_RADIUS / rMax, Math.max(1, kGap, targetR / rMax));
  if (k === 1 && Math.hypot(cx, cz) < gap) return new Map(entries);
  return new Map(entries.map(([id, p]) => [id, { x: (p.x - cx) * k, z: (p.z - cz) * k }]));
}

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
