
/**
 * @typedef {object} SieveState
 * @property {Map<string, number>} memory
 * @property {Map<string, number>} seated
 * @property {Map<string, number>} armed
 * @property {Set<string>|null} kept
 * @property {Map<string, number>} shown
 * @property {Map<string, number>} repos
 * @property {Map<string, number>|null} decks
 * @property {string} decksSig
 * @property {Set<string>|null} chosen
 * @property {number} t
 * @property {boolean} [veiling]
 */

/** @type {SieveState} */
export const sieve = {
  memory: new Map(),
  seated: new Map(),
  armed: new Map(),
  kept: null,
  shown: new Map(),
  repos: new Map(),
  decks: null,
  decksSig: 'all',
  chosen: null,
  t: 0,
};

/**
 * @param {string} id
 * @returns {number}
 */
export function shownOf(id) {
  const shown = sieve.shown.get(id);
  return shown !== undefined ? shown : (passes(id) ? 1 : 0);
}

/**
 * @param {string} id
 * @returns {boolean}
 */
export function passes(id) { return !sieve.kept || sieve.kept.has(id); }

/**
 * @param {{ source: { id: string }, target: { id: string } }} l
 * @returns {number}
 */
export function linkShown(l) {
  if (!sieve.kept && !sieve.shown.size) return 1;
  return Math.min(shownOf(l.source.id), shownOf(l.target.id));
}

/**
 * Clear layer mask instead of visible=false so hidden spheres do not block raycasts.
 * @param {{ traverse: (fn: (o: { layers: { mask: number } }) => void) => void }} obj
 * @param {boolean} hidden
 */
export function veil(obj, hidden) {
  obj.traverse((o) => { o.layers.mask = hidden ? 0 : 1; });
}
