/*
 * Odea v2 — the user's interface, theme-pure.js: the theme. Appearance (Dark, Light,
 * System), dark palette (Sidereal by default, Emerald, Hologram/Cyan, Forge) and 3D style of
 * the Network view (Sidereal `g`, Hologram `i`, Forge `j`). Each preference lives in
 * localStorage and is applied before the first render by theme-boot.js.
 * Pure logic (neither DOM nor network), tested by node tests/front/shell/theme.test.mjs.
 */

// @ts-check

import { tp } from '../i18n/i18n-pure.js';
/**
 * The part of a Web Storage this module reads and writes (`localStorage` or a like object).
 * @typedef {object} ThemeStorage
 * @property {(key: string) => string | null} getItem
 * @property {(key: string, value: string) => void} setItem
 * @property {(key: string) => void} removeItem
 */

export const KEY = 'odea.theme';
/** @type {string[]} */
export const CHOICES = ['sombre', 'clair', 'systeme'];
/** @type {Record<string, string>} */
export const LABELS = {
  get sombre() { return tp('menu.theme_sombre'); },
  get clair() { return tp('menu.theme_clair'); },
  get systeme() { return tp('menu.theme_systeme'); },
};

export const PALETTE_KEY = 'odea.palette';
export const DEFAULT_PALETTE = 'editorial';
/** @type {string[]} */
export const PALETTES = ['editorial', 'sideral', 'emeraude', 'forge', 'obsidienne', 'nocturne'];
/** Palettes that define both dark and light tokens (all palettes support both modes). */
/** @type {string[]} */
export const DUAL_PALETTES = [...PALETTES];
/** @type {Record<string, string>} */
export const PALETTE_LABELS = {
  get sideral() { return tp('theme.pal_sideral'); },
  get emeraude() { return tp('theme.pal_emeraude'); },
  get forge() { return tp('theme.pal_forge'); },
  get obsidienne() { return tp('theme.pal_obsidienne'); },
  get nocturne() { return tp('theme.pal_nocturne'); },
  get editorial() { return tp('theme.pal_editorial'); },
};

export const STYLE_3D_KEY = 'odea.style3d';
export const DEFAULT_STYLE_3D = 'g';
/** @type {string[]} */
export const STYLES_3D = ['g', 'i', 'j'];
/** @type {Record<string, string>} */
export const STYLE_3D_LABELS = {
  get g() { return tp('theme.pal_sideral'); },
  get i() { return tp('theme.st_hologram'); },
  get j() { return tp('theme.st_prism'); },
};

export const FLOOR_KEY = 'odea.sol';
export const DEFAULT_FLOOR = 'aucun';
/** @type {string[]} */
export const FLOORS = ['radar', 'points', 'grille', 'aucun'];
/** @type {Record<string, string>} */
export const FLOOR_LABELS = {
  get radar() { return tp('theme.sol_radar'); },
  get points() { return tp('theme.sol_points'); },
  get grille() { return tp('theme.sol_grid'); },
  get aucun() { return tp('theme.sol_none'); },
};

/** The stored choice: one of the three values; anything else means "system". */
/** @param {unknown} v @returns {string} */
export function normalizeChoice(v) {
  return typeof v === 'string' && CHOICES.includes(v) ? v : 'systeme';
}

/**
 * The applied theme: the manual choice wins; "system" follows the system preference
 * (`prefers-color-scheme: light`).
 */
/** @param {unknown} choice @param {boolean} systemLight @returns {string} */
export function effectiveTheme(choice, systemLight) {
  const c = normalizeChoice(choice);
  if (c !== 'systeme') return c;
  return systemLight ? 'clair' : 'sombre';
}

/**
 * The stored choice; "system" if nothing, or if storage is absent or refused (private
 * browsing, blocked cookies). Never throws.
 */
/** @param {ThemeStorage|null|undefined} storage @returns {string} */
export function readChoice(storage) {
  try { return normalizeChoice(storage ? storage.getItem(KEY) : null); } catch (e) { return 'systeme'; }
}

/**
 * Stores the choice ("system" erases the key). False if storage refuses: the theme applies
 * anyway, for this page.
 */
/** @param {ThemeStorage|null} storage @param {unknown} choice @returns {boolean} */
export function writeChoice(storage, choice) {
  try {
    if (!storage) return false;
    const c = normalizeChoice(choice);
    if (c === 'systeme') storage.removeItem(KEY); else storage.setItem(KEY, c);
    return true;
  } catch (e) { return false; }
}

/** The stored palette; anything else means Editorial (default). */
/** @param {unknown} v @returns {string} */
export function normalizePalette(v) {
  return typeof v === 'string' && PALETTES.includes(v) ? v : DEFAULT_PALETTE;
}

/** Whether a palette defines its own light mode instead of being dark-only. */
/** @param {unknown} v @returns {boolean} */
export function supportsLightPalette(v) {
  return DUAL_PALETTES.includes(normalizePalette(v));
}

/** The stored palette; Editorial if absent or if storage refuses. */
/** @param {ThemeStorage|null|undefined} storage @returns {string} */
export function readPalette(storage) {
  try { return normalizePalette(storage ? storage.getItem(PALETTE_KEY) : null); } catch (e) { return DEFAULT_PALETTE; }
}

/** Stores the palette (Editorial erases the key). Never throws. */
/** @param {ThemeStorage|null} storage @param {unknown} colorPalette @returns {boolean} */
export function writePalette(storage, colorPalette) {
  try {
    if (!storage) return false;
    const p = normalizePalette(colorPalette);
    if (p === DEFAULT_PALETTE) storage.removeItem(PALETTE_KEY); else storage.setItem(PALETTE_KEY, p);
    return true;
  } catch (e) { return false; }
}

/** The stored 3D style (`g`, `i`, `j`); anything else means `g` (Sidereal). */
/** @param {unknown} v @returns {string} */
export function normalizeStyle3d(v) {
  return typeof v === 'string' && STYLES_3D.includes(v) ? v : DEFAULT_STYLE_3D;
}

/** The stored 3D style; `g` if absent or if storage refuses. */
/** @param {ThemeStorage|null|undefined} storage @returns {string} */
export function readStyle3d(storage) {
  try { return normalizeStyle3d(storage ? storage.getItem(STYLE_3D_KEY) : null); } catch (e) { return DEFAULT_STYLE_3D; }
}

/** Stores the 3D style (`g` erases the key). Never throws. */
/** @param {ThemeStorage|null} storage @param {unknown} style @returns {boolean} */
export function writeStyle3d(storage, style) {
  try {
    if (!storage) return false;
    const s = normalizeStyle3d(style);
    if (s === DEFAULT_STYLE_3D) storage.removeItem(STYLE_3D_KEY); else storage.setItem(STYLE_3D_KEY, s);
    return true;
  } catch (e) { return false; }
}

/**
 * The stored 3D ground (`points`, `orbites`, `grille`, `aucun`); default `points`.
 */
/** @param {unknown} v @returns {string} */
export function normalizeFloor(v) {
  return typeof v === 'string' && FLOORS.includes(v) ? v : DEFAULT_FLOOR;
}

/** The stored ground; default `points`. */
/** @param {ThemeStorage|null|undefined} storage @returns {string} */
export function readFloor(storage) {
  try { return normalizeFloor(storage ? storage.getItem(FLOOR_KEY) : null); } catch (e) { return DEFAULT_FLOOR; }
}

/** Stores the 3D ground (`aucun` erases the key). Never throws. */
/** @param {ThemeStorage|null} storage @param {unknown} sol @returns {boolean} */
export function writeFloor(storage, sol) {
  try {
    if (!storage) return false;
    const s = normalizeFloor(sol);
    if (s === DEFAULT_FLOOR) storage.removeItem(FLOOR_KEY); else storage.setItem(FLOOR_KEY, s);
    return true;
  } catch (e) { return false; }
}

/**
 * @typedef {object} MermaidThemeVariables
 * @property {string} background
 * @property {string} fontFamily
 * @property {string} fontSize
 * @property {string} primary
 * @property {string} primaryTextColor
 * @property {string} primaryBorderColor
 * @property {string} secondary
 * @property {string} secondaryTextColor
 * @property {string} secondaryBorderColor
 * @property {string} tertiary
 * @property {string} tertiaryTextColor
 * @property {string} tertiaryBorderColor
 * @property {string} mainBkg
 * @property {string} nodeBorder
 * @property {string} lineColor
 * @property {string} textColor
 * @property {string} titleColor
 * @property {string} clusterBkg
 * @property {string} clusterBorder
 * @property {string} edgeLabelBackground
 * @property {string} actorBkg
 * @property {string} actorBorder
 * @property {string} actorTextColor
 * @property {string} actorLineColor
 * @property {string} signalColor
 * @property {string} signalTextColor
 * @property {string} loopTextColor
 * @property {string} noteBkgColor
 * @property {string} noteBorderColor
 * @property {string} noteTextColor
 * @property {string} labelBoxBkg
 * @property {string} labelBoxBorderColor
 * @property {string} labelTextColor
 * @property {string} activationBkgColor
 * @property {string} activationBorderColor
 * @property {string} sequenceNumberColor
 * @property {string} sectionBkgColor
 * @property {string} sectionBkgColor2
 * @property {string} altSectionBkgColor
 * @property {string} gridColor
 * @property {string} todayLineColor
 * @property {string} taskBkgColor
 * @property {string} taskBorderColor
 * @property {string} taskTextColor
 * @property {string} taskTextOutsideColor
 * @property {string} taskTextLightColor
 * @property {string} taskTextClickableColor
 * @property {string} activeTaskBkgColor
 * @property {string} activeTaskBorderColor
 * @property {string} doneTaskBkgColor
 * @property {string} doneTaskBorderColor
 * @property {string} critBkgColor
 * @property {string} critBorderColor
 * @property {string} attributeBackgroundColorOdd
 * @property {string} attributeBackgroundColorEven
 * @property {string} rowOdd
 * @property {string} rowEven
 *
 * @typedef {object} MermaidConfig
 * @property {boolean} startOnLoad
 * @property {string} securityLevel
 * @property {boolean} darkMode
 * @property {string} theme
 * @property {MermaidThemeVariables} themeVariables
 */

/**
 * The Mermaid configuration of the theme, read from odea.css tokens (`j`: name without `--`
 * → value, as `getComputedStyle` returns them). `base` theme and all variables set: the
 * diagram takes the panel backgrounds, discreet lines, full text and the interface accent
 * (activations; notes bordered with warn). Otherwise the `base` theme computes its own task
 * and line colors, ignoring the background.
 */
/** @param {Partial<Record<string, string>>} j @param {boolean} light @returns {MermaidConfig} */
export function mermaidVariables(j, light) {
  /** @type {(k: string) => string} */
  const v = (k) => String(j[k] || '').trim();
  /** @type {(k: string, a: string) => string} */
  const rgba = (k, a) => `rgba(${v(k)},${a})`;
  const text = v('text');
  return {
    startOnLoad: false,
    securityLevel: 'strict',
    darkMode: !light,
    theme: 'base',
    themeVariables: {
      background: v('bg'),
      fontFamily: "'IBM Plex Sans', system-ui, sans-serif",
      fontSize: '15px',
      primary: v('panel-2'), primaryTextColor: text, primaryBorderColor: v('faint'),
      secondary: v('panel'), secondaryTextColor: text, secondaryBorderColor: v('line'),
      tertiary: v('panel'), tertiaryTextColor: text, tertiaryBorderColor: v('line'),
      mainBkg: v('panel-2'), nodeBorder: v('faint'),
      lineColor: v('faint'), textColor: text, titleColor: text,
      clusterBkg: rgba('bg-rgb', '.55'), clusterBorder: v('ligne-forte'),
      edgeLabelBackground: v('bg'),
      actorBkg: v('panel-2'), actorBorder: v('faint'), actorTextColor: text,
      actorLineColor: v('line'),
      signalColor: v('faint'), signalTextColor: text, loopTextColor: text,
      noteBkgColor: v('panel'), noteBorderColor: v('warn'), noteTextColor: text,
      labelBoxBkg: v('panel-2'), labelBoxBorderColor: v('accent'), labelTextColor: text,
      activationBkgColor: v('accent-fond'), activationBorderColor: v('accent'),
      sequenceNumberColor: v('bg'),
      // Gantt: all variables set, text always that of the theme.
      // taskTextDarkColor is not set: the 'base' theme takes it from textColor, and it is
      // also the default text of the pie chart.
      sectionBkgColor: rgba('panel-2-rgb', '.55'), sectionBkgColor2: rgba('panel-rgb', '.4'),
      altSectionBkgColor: v('bg'),
      gridColor: v('line'), todayLineColor: v('warn'),
      taskBkgColor: v('panel-2'), taskBorderColor: v('faint'),
      taskTextColor: text, taskTextOutsideColor: text,
      taskTextLightColor: text,
      taskTextClickableColor: v('tool'),
      activeTaskBkgColor: v('accent-fond'), activeTaskBorderColor: v('accent'),
      doneTaskBkgColor: v('line'), doneTaskBorderColor: v('ligne-forte'),
      critBkgColor: v('bad-fond'), critBorderColor: v('bad'),
      // erDiagram: the two alternating backgrounds of attribute rows.
      attributeBackgroundColorOdd: v('panel'), attributeBackgroundColorEven: v('panel-2'),
      rowOdd: v('panel'), rowEven: v('panel-2'),
    },
  };
}

/** The tokens that `mermaidVariables` reads. */
export const MERMAID_TOKENS = ['bg', 'panel', 'panel-2', 'line', 'text', 'faint', 'accent', 'tool',
  'warn', 'bad', 'bg-rgb', 'panel-rgb', 'panel-2-rgb', 'accent-fond', 'ligne-forte', 'bad-fond'];
