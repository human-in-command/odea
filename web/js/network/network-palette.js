/*
 * Odea v2 — the user's interface, network-palette.js:
 * scene color palette read from `--scene-*` CSS tokens in `odea.css` (with Halo dark
 * fallbacks in `SCENE_FOLD`), repository/agent/human/guest/thread color resolvers, shared
 * scene constants (`SLOT_COLORS`, `HALO_K`, `STATE_THREAD`, `LINK_OP`, `REDUCED`), and
 * integer formatting (`fmtNum`).
 *
 * Leaf module: never imports `network.js`, `network-scene.js` or sibling `network-*.js`
 * modules.
 */

import { formatInteger } from '../core/formats-pure.js';
import { freeColor, nearGold, SLOT_COLORS, sceneTint } from '../core/tints-pure.js';
import { buildScenePalette } from './network-palette-pure.js';

export { SLOT_COLORS };

/**
 * A node of the scene, of which only the guest fields are read here.
 * `any`: they are read by their names in the node record, which this module does not own.
 * @typedef {Record<string, any>} GuestNode
 */
/**
 * What `buildScenePalette` gives, its account colors read by name too.
 * @typedef {ReturnType<typeof buildScenePalette> & {comptes: Record<string, string>}} ScenePalette
 */

export const REDUCED = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
export const HALO_K = 1.75; // halo radius of a ball, in radii

// -- the scene palette, read from CSS tokens -----------------------------------------------
//
// No more hard-coded scene color: like the rest of the theme, the scene reads its colors in
// odea.css (`--scene-*`, one set per theme: `:root` for Halo dark, `[data-theme="clair"]`
// for Halo light). Lazy read, kept until the theme changes (`forgetPalette`, on
// `odea:theme`). Fallback of each token (`SCENE_FOLD` in `network-palette-pure.js`): the
// Halo dark value, so that a missing sheet does not leave the scene without color.

/** @type {ScenePalette|null} */
let colorPalette = null;
let paletteVersion = 0;

/** The scene palette (frozen object until the next `forgetPalette`). */
export function paletteScene() {
  if (colorPalette) return colorPalette;
  let cs = null;
  try { cs = getComputedStyle(document.documentElement); } catch (e) { /* outside the browser */ }
  colorPalette = buildScenePalette(
    (k) => (cs ? cs.getPropertyValue(`--scene-${k}`).trim() : ''),
    () => (cs ? cs.getPropertyValue('--muted').trim() : ''),
    {
      version: ++paletteVersion,
      clair: document.documentElement.dataset.theme === 'clair',
      editorial: document.documentElement.dataset.palette === 'editorial',
    },
  );
  return colorPalette;
}

/** The theme changed: the palette will be reread at next use. */
export function forgetPalette() { colorPalette = null; }

/**
 * The color of a palette slot in the scene: modulo the palette size (a slot set beyond comes
 * back into the colors), grey without a slot. The color comes from the theme token
 * `--scene-depot-<slot>`: one slot, two variants (light on ink, darkened on pearl).
 * @param {number|null|undefined} slot
 */
export function repoSlot(slot) {
  const P = paletteScene();
  if (slot === null || slot === undefined) return P.gris;
  return P.depots[slot % P.depots.length] || P.gris;
}

/**
 * The color of a repository in the scene: its free color, adjusted to the theme backgrounds
 * (the darkened variant in light, like a slot token), unless it is near gold; else that of its slot.
 * @param {number|null|undefined} slot @param {unknown} [hex]
 */
export function repoColor(slot, hex) {
  const own = freeColor(hex);
  // gold is the human's; `sceneTint` answers null only for a value `freeColor` refuses
  return own && !nearGold(own) ? /** @type {string} */ (sceneTint(hex, paletteScene().clair)) : repoSlot(slot);
}

/**
 * Color of a human in the scene: the human is light: warm white core, ring in a violet ->
 * cyan gradient (like their bubbles in threads).
 * @param {GuestNode|null|undefined} [n]
 */
export function colorsHuman(n) {
  const P = paletteScene();
  // a guest, in amber; their access closed (revoked, expired), pale: still seen while the
  // period covers their messages, like an ended session.
  if (n && n.invite) return openGuest(n) ? P.invite : P.inviteClos;
  return P.humain;
}

/**
 * is this guest's gateway active? (the node carries their line of `window.invites` in
 * `humain`).
 * @param {GuestNode|null|undefined} n
 */
export function openGuest(n) {
  return !!(n && n.invite && (n.humain || {}).active);
}

/** @param {{color_slot?: number|null, color_hex?: unknown}|null|undefined} s */
export function agentColor(s) {
  return repoColor(s && s.color_slot, s && s.color_hex);
}

// The state of a thread, 3 notches: the thresholds of its liveliness (`threadLiveliness`,
// `network-pure.LIVELINESS`). active = crystal of light (cyan edges, violet heart), paused =
// tarnished violet, off = grey; colors come from the palette (`colorsThread`), sparkle and
// fill follow liveliness (`network-pure.threadDressing`), STATE_THREAD only keeps the target radii.
export const STATE_THREAD = {
  actif: { rCible: 0 },
  pause: { rCible: 75 },
  eteint: { rCible: 160 },
};

/**
 * Edges and heart of a thread according to its state; an open one stays legible when silent.
 * @param {string} state @param {boolean} [closed]
 */
export function colorsThread(state, closed = false) {
  const f = paletteScene().fil;
  if (state === 'eteint' && !closed) return { aretes: paletteScene().repos, coeur: paletteScene().repos };
  if (state === 'actif') return { aretes: f.actif, coeur: f.coeur };
  if (state === 'pause') return { aretes: f.pause, coeur: f.pause };
  return { aretes: f.eteint, coeur: f.eteint };
}

/**
 * Line opacity according to the thread state (tokens `--scene-trait-*`: fuller on pearl,
 * where a 55% line gets lost).
 */
export const LINK_OP = {
  get vif() { return paletteScene().trait.vif; },
  get eteint() { return paletteScene().trait.eteint; },
};

/** @param {number} n */
export function fmtNum(n) { return formatInteger(n); }
