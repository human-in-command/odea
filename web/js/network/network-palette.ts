
import { formatInteger } from '../core/formats-pure.ts';
import { freeColor, nearGold, projectTone, SLOT_COLORS, sceneTint } from '../core/tints-pure.ts';
import { buildScenePalette } from './network-palette-pure.ts';
import { viewFinish, type ViewFinish } from './network-view-finish-pure.ts';

export { SLOT_COLORS };

export type GuestNode = {
  invite?: boolean;
  humain?: { active?: boolean } | null;
} & Record<string, unknown>;
export type ScenePalette = ReturnType<typeof buildScenePalette> & { comptes?: Record<string, string>; finish: ViewFinish };

export const REDUCED = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
export const HALO_K = 1.75;

let colorPalette: ScenePalette | null = null;
let paletteVersion = 0;

export function paletteScene(): ScenePalette {
  if (colorPalette) return colorPalette;
  let cs: CSSStyleDeclaration | null = null;
  try { cs = getComputedStyle(document.documentElement); } catch (e) {}
  const clair = document.documentElement.dataset.theme === 'clair';
  const scene = buildScenePalette(
    (k) => (cs ? cs.getPropertyValue(`--scene-${k}`).trim() : ''),
    () => (cs ? cs.getPropertyValue('--muted').trim() : ''),
    {
      version: ++paletteVersion,
      clair,
      editorial: document.documentElement.dataset.palette === 'editorial',
    },
  );
  const finish = viewFinish((name) => (cs ? cs.getPropertyValue(name).trim() : ''), clair);
  colorPalette = { ...scene, depots: scene.depots.map((hex) => projectTone(hex, finish.tone, clair)), finish };
  return colorPalette;
}

export function forgetPalette() { colorPalette = null; }

export function repoSlot(slot: number | null | undefined) {
  const P = paletteScene();
  if (slot === null || slot === undefined) return P.gris;
  return P.depots[slot % P.depots.length] || P.gris;
}

// Gold is reserved for humans; fall back to slot when custom hex is near gold.
export function repoColor(slot: number | null | undefined, hex?: unknown) {
  const own = freeColor(hex);
  const { clair, finish } = paletteScene();
  return own && !nearGold(own) ? projectTone(sceneTint(hex, clair) as string, finish.tone, clair) : repoSlot(slot);
}

// Revoked/expired guests render pale while their messages stay in the period.
export function colorsHuman(n?: GuestNode | null) {
  const P = paletteScene();
  if (n && n.invite) return openGuest(n) ? P.invite : P.inviteClos;
  return P.humain;
}

export function openGuest(n: GuestNode | null | undefined) {
  return !!(n && n.invite && (n.humain || {}).active);
}

export function agentColor(s: { color_slot?: number | null; color_hex?: unknown } | null | undefined) {
  return repoColor(s && s.color_slot, s && s.color_hex);
}

export const STATE_THREAD = {
  actif: { rCible: 0 },
  pause: { rCible: 75 },
  eteint: { rCible: 160 },
};

// Open idle threads use muted --muted tint so they remain legible.
export function colorsThread(state: string, closed = false) {
  const f = paletteScene().fil;
  if (state === 'eteint' && !closed) return { aretes: paletteScene().repos, coeur: paletteScene().repos };
  if (state === 'actif') return { aretes: f.actif, coeur: f.coeur };
  if (state === 'pause') return { aretes: f.pause, coeur: f.pause };
  return { aretes: f.eteint, coeur: f.eteint };
}

export function fmtNum(n: number) { return formatInteger(n); }
