/*
 * Odea v2 — the user's interface, network-sieve.js:
 * the quick filters of the Network view, as the scene reads them: the current filter result
 * (`sieve`, owner), who is shown, which links pass, hiding an object. The frame-by-frame
 * application stays in the scene.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */



/**
 * @typedef {object} SieveState
 * @property {Map<string, number>} memory session shown -> the time of its last match (ms)
 * @property {Map<string, number>} seated the same, for the sessions shown for a wake-up
 * @property {Map<string, number>} armed the same, for the threads with a wake-up
 * @property {Set<string>|null} kept ids drawn; null: everything
 * @property {Map<string, number>} shown id -> 0..1, what is hidden or fading
 * @property {Map<string, number>} repos repository -> 0..1, its most visible session
 * @property {Map<string, number>|null} decks repository -> sessions matching, the number of its plate
 * @property {string} decksSig
 * @property {Set<string>|null} chosen the filters chosen at the last frame (null before the first)
 * @property {number} t
 * @property {boolean} [veiling] set while a veil or a fade is still being lifted
 */

// -- the quick filters -------------------------------------------------
//
// "Working", "Background job", "Scheduled" (network-filter.js): what does not match fades out in place.
// The layout and the camera do not know about it: nothing moves.
/** @type {SieveState} */
export const sieve = {
  memory: new Map(),   // session shown -> its last match (`heldSessions`)
  seated: new Map(),   // the same, for the sessions shown for a wake-up
  armed: new Map(),    // and for the threads with a wake-up
  kept: null,          // ids drawn; null: everything
  shown: new Map(),    // id -> 0..1, what is hidden or fading
  repos: new Map(),    // repository -> 0..1, its most visible session
  decks: null,         // repository -> sessions matching, the number of its plate
  decksSig: 'all',
  chosen: null,
  t: 0,
};

/**
 * How visible a node is under the filter, 0 to 1.
 * @param {string} id
 * @returns {number}
 */
export function shownOf(id) {
  const shown = sieve.shown.get(id);
  return shown !== undefined ? shown : (passes(id) ? 1 : 0);
}

/**
 * False for what the filter hides: no label, no hover, no click.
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
 * Takes an object out of what the camera and the pointer see. Not `visible`: the rays of the
 * pointer ignore it, and a hidden ball would still catch the hover of what is behind.
 * @param {{ traverse: (fn: (o: { layers: { mask: number } }) => void) => void }} obj a three.js
 *   object (its `traverse` visits the objects under it, each with its layers)
 * @param {boolean} hidden
 */
export function veil(obj, hidden) {
  obj.traverse((o) => { o.layers.mask = hidden ? 0 : 1; });
}
