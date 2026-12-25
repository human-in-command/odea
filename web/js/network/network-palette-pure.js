// @ts-check
/*
 * Odea v2 — network-palette-pure.js:
 * Pure fallback tokens and resolvers for the Network 3D scene palette (`SCENE_FOLD`,
 * `buildScenePalette`) and the Editorial PBR metallic configuration
 * (`EDITORIAL_METAL_DEFAULTS`, `resolveEditorialMetalConfig`).
 * Zero DOM, zero browser globals.
 */

import { SLOT_COLORS } from '../core/tints-pure.js';

/**
 * Halo dark fallback for every `--scene-*` CSS token read by the 3D scene.
 * Frozen single source of truth shared between `network-palette.js` and theme parity checks.
 */
export const SCENE_FOLD = Object.freeze({
  fond: '#03050b', brume: '0.0011',
  'aurore-1': 'rgba(96,110,255,.17)', 'aurore-2': 'rgba(40,190,255,.10)', 'aurore-3': 'rgba(60,70,220,.11)',
  'depot-0': '#79afff', 'depot-1': '#a3ec7f', 'depot-2': '#1acaa4',
  'depot-3': '#c194ff', 'depot-4': '#18c1e8', 'depot-5': '#fa7fb3',
  'depot-6': '#90c045', 'depot-7': '#ff8482', 'depot-8': '#e586de', 'depot-9': '#8174fc',
  'depot-10': '#18c6c6', 'depot-11': '#97a7fd', 'depot-12': '#5bc971', 'depot-13': '#fd55a0',
  gris: '#5a6592', 'session-eteinte': '#3d4874', vif: '#ffffff', 'vif-part': '0.3',
  'chaleur-0': '#232b4e', 'chaleur-1': '#4257c8', 'chaleur-2': '#8f9bff',
  'chaleur-3': '#3fd9ff', 'chaleur-4': '#9af3ff',
  'fil-actif': '#3fd9ff', 'fil-actif-coeur': '#8f9bff', 'fil-pause': '#6470c0', 'fil-eteint': '#3a4468',
  'humain-coeur': '#fff6dc', 'humain-1': '#f3d48a', 'humain-2': '#e0a93f', 'humain-maille': '#f7e2a8',
  message: '#ffffff', 'message-shade': '#000000',
  'electron-tete': '#e8fbff', 'electron-lueur': '#3fd9ff', 'electron-trainee': '#8f9bff',
  'invite-coeur': '#fff1cc', 'invite-1': '#ffb020', 'invite-2': '#ff7a1a',
  'invite-electron-tete': '#fff4d6', 'invite-electron-lueur': '#ffb020', 'invite-electron-trainee': '#ff7a1a',
  voisin: '#b1b8ff', hors: '#141a30', equipe: '#8f9bff',
  lueur: '0.6 0.35 0.45', melange: 'additif',
  'compte-claude': '#f0936a', 'compte-glm': '#6f9bff', 'compte-groupe': '#c9d36a', 'compte-autre': '#9aa0c4',
  'compte-openai': '#e07ad8', 'compte-google': '#4fd1a5',
});

export const CIRCUIT_FLASH = { dark: '#ffffff', light: '#7b8494' };
export const CIRCUIT_GOLD_HOT = '#ffb830';
export const CIRCUIT_GOLD_LIT = '#ffd25a';
export const CIRCUIT_CROSS = { dark: '#a8fadb', light: '#386e58' };

export const EDITORIAL_DARK_SLOTS = ['#6fb6ff', '#b79bff', '#ff8fbf', '#70d08f', '#4fd3e6', '#a9b9d6', '#add76a',
  '#548fee', '#8f7bfc', '#ee70cc', '#fd7f84', '#3cb2a7', '#a4e7d1', '#d48bf0'];

/**
 * Builds the resolved scene palette object from a `--scene-*` reader, a `--muted` reader,
 * and theme flags. Pure counterpart of `paletteScene()` in `network-palette.js`.
 * @param {(key: string) => string} readSceneVar
 * @param {() => string} readMuted
 * @param {{ version: number, clair: boolean, editorial: boolean }} flags
 */
export function buildScenePalette(readSceneVar, readMuted, { version, clair, editorial }) {
  const fold = /** @type {Record<string, string>} */ (SCENE_FOLD);
  /** @param {string} k @returns {string} */
  const v = (k) => (readSceneVar(k) || fold[k]);
  /** @param {string} k @returns {number[]} */
  const numbers = (k) => v(k).split(/\s+/).map(Number).filter(Number.isFinite);
  const gleam = numbers('lueur');
  return {
    version,
    clair,
    editorial,
    fond: v('fond'),
    brume: Number(v('brume')) || 0,
    aurore: [v('aurore-1'), v('aurore-2'), v('aurore-3')],
    depots: SLOT_COLORS.map((_, i) => v(`depot-${i}`)),
    gris: v('gris'),
    sessionEteinte: v('session-eteinte'),
    repos: readMuted() || SCENE_FOLD['compte-autre'],
    vif: v('vif'),
    vifPart: Number(v('vif-part')) || 0,
    chaleur: [0, 1, 2, 3, 4].map((i) => v(`chaleur-${i}`)),
    fil: { actif: v('fil-actif'), coeur: v('fil-actif-coeur'), pause: v('fil-pause'), eteint: v('fil-eteint') },
    humain: { coeur: v('humain-coeur'), de: v('humain-1'), a: v('humain-2'), maille: v('humain-maille') },
    message: { heart: v('message'), shade: v('message-shade') },
    electron: { tete: v('electron-tete'), lueur: v('electron-lueur'), trainee: v('electron-trainee') },
    invite: {
      coeur: v('invite-coeur'), de: v('invite-1'), a: v('invite-2'), maille: v('invite-1'),
      electron: {
        tete: v('invite-electron-tete'), lueur: v('invite-electron-lueur'),
        trainee: v('invite-electron-trainee'),
      },
    },
    inviteClos: {
      coeur: v('session-eteinte'), de: v('session-eteinte'), a: v('gris'),
      maille: v('session-eteinte'),
    },
    voisin: v('voisin'),
    hors: v('hors'),
    equipe: v('equipe'),
    lueur: gleam.length === 3 && gleam[0] > 0 ? gleam : null,
    additif: v('melange') === 'additif',
    comptes: {
      claude: v('compte-claude'), glm: v('compte-glm'), groupe: v('compte-groupe'),
      openai: v('compte-openai'), google: v('compte-google'), autre: v('compte-autre'),
    },
  };
}

/** Built-in defaults for the Editorial PBR metallic tokens. */
export const EDITORIAL_METAL_DEFAULTS = Object.freeze({
  goldDark: 0xe6c373,
  goldLight: 0xb88f3b,
  silverDark: 0xb6c0ce,
  silverLight: 0x8a929e,
  envDark: 1.35,
  envLight: 1.0,
  goldRoughness: 0.22,
  silverRoughness: 0.26,
});

/** Fixed additive highlights and slab shades used by the 3D style geometries (`network-style-3d.js`). */
export const STYLE_3D_COLORS = Object.freeze({
  fenduCore: '#e8fbff',
  feuilletsAxis: '#eaffff',
  prismeCore: '#eefbff',
  forgeSide: '#1c222e',
  forgeTop: '#121722',
});

/**
 * Resolves Editorial PBR metallic parameters from optional `--scene-metal-*` CSS variables
 * with clamped safe built-in defaults.
 * @param {(name: string) => string} readVar
 * @param {{ version: number, clair: boolean }} flags
 */
export function resolveEditorialMetalConfig(readVar, { version, clair }) {
  /**
   * @param {string} name
   * @param {number} fallback
   * @param {number} min
   * @param {number} max
   * @returns {number}
   */
  const readNum = (name, fallback, min, max) => {
    const raw = readVar(name);
    if (!raw) return fallback;
    const n = Number(raw);
    return Number.isFinite(n) ? Math.min(max, Math.max(min, n)) : fallback;
  };
  const light = !!clair;
  return {
    version,
    light,
    goldColor: readVar('--scene-metal-or') || (light ? EDITORIAL_METAL_DEFAULTS.goldLight : EDITORIAL_METAL_DEFAULTS.goldDark),
    silverColor: readVar('--scene-metal-argent') || (light ? EDITORIAL_METAL_DEFAULTS.silverLight : EDITORIAL_METAL_DEFAULTS.silverDark),
    envIntensity: readNum('--scene-metal-env', light ? EDITORIAL_METAL_DEFAULTS.envLight : EDITORIAL_METAL_DEFAULTS.envDark, 0, 4),
    goldRoughness: readNum('--scene-metal-or-rugosite', EDITORIAL_METAL_DEFAULTS.goldRoughness, 0.04, 1),
    silverRoughness: readNum('--scene-metal-argent-rugosite', EDITORIAL_METAL_DEFAULTS.silverRoughness, 0.04, 1),
  };
}
