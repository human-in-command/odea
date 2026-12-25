
import { formatInteger } from '../core/formats-pure.js';
import { freeColor, nearGold, SLOT_COLORS, sceneTint } from '../core/tints-pure.js';
import { buildScenePalette } from './network-palette-pure.js';

export { SLOT_COLORS };

/**
 * @typedef {Record<string, any>} GuestNode
 */
/**
 * @typedef {ReturnType<typeof buildScenePalette> & {comptes: Record<string, string>}} ScenePalette
 */

export const REDUCED = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
export const HALO_K = 1.75;

/** @type {ScenePalette|null} */
let colorPalette = null;
let paletteVersion = 0;

export function paletteScene() {
  if (colorPalette) return colorPalette;
  let cs = null;
  try { cs = getComputedStyle(document.documentElement); } catch (e) {}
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

export function forgetPalette() { colorPalette = null; }

/**
 * @param {number|null|undefined} slot
 */
export function repoSlot(slot) {
  const P = paletteScene();
  if (slot === null || slot === undefined) return P.gris;
  return P.depots[slot % P.depots.length] || P.gris;
}

/**
 * Gold is reserved for humans; fall back to slot when custom hex is near gold.
 * @param {number|null|undefined} slot @param {unknown} [hex]
 */
export function repoColor(slot, hex) {
  const own = freeColor(hex);
  return own && !nearGold(own) ? /** @type {string} */ (sceneTint(hex, paletteScene().clair)) : repoSlot(slot);
}

/**
 * Revoked/expired guests render pale while their messages stay in the period.
 * @param {GuestNode|null|undefined} [n]
 */
export function colorsHuman(n) {
  const P = paletteScene();
  if (n && n.invite) return openGuest(n) ? P.invite : P.inviteClos;
  return P.humain;
}

/**
 * @param {GuestNode|null|undefined} n
 */
export function openGuest(n) {
  return !!(n && n.invite && (n.humain || {}).active);
}

/** @param {{color_slot?: number|null, color_hex?: unknown}|null|undefined} s */
export function agentColor(s) {
  return repoColor(s && s.color_slot, s && s.color_hex);
}

export const STATE_THREAD = {
  actif: { rCible: 0 },
  pause: { rCible: 75 },
  eteint: { rCible: 160 },
};

/**
 * Open idle threads use muted --muted tint so they remain legible.
 * @param {string} state @param {boolean} [closed]
 */
export function colorsThread(state, closed = false) {
  const f = paletteScene().fil;
  if (state === 'eteint' && !closed) return { aretes: paletteScene().repos, coeur: paletteScene().repos };
  if (state === 'actif') return { aretes: f.actif, coeur: f.coeur };
  if (state === 'pause') return { aretes: f.pause, coeur: f.pause };
  return { aretes: f.eteint, coeur: f.eteint };
}

/** @param {number} n */
export function fmtNum(n) { return formatInteger(n); }
