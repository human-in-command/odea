// @ts-check
/*
 * Odea v2 — the user's interface, tints-pure.js: the color of a session in a thread. It is
 * that of its REPOSITORY in the Network view (the same palette slot, `SLOT_COLORS`,
 * `repo_colors` on the server side), or the free color the human chose for it (`color_hex`,
 * which wins over the slot; `repoBase`); several sessions of one repository in the thread
 * take shades of the same family (the first keeps the repository color); a successor takes
 * exactly the shade of the session it replaces. Without a repository (application, "none"),
 * without a known slot or for someone else's agent: the former fallback (order of first
 * appearance).
 * Pure logic (neither DOM nor network), tested by node tests/front/teintes.test.mjs and
 * test_teintes_518.py.
 *
 * Data: `teintes` of the thread sheet (GET /api/v3/ui/threads/{id}, `domain/teintes.vue`):
 * `{cases: {repo: slot}, couleurs: {repo: "#rrggbb"}, releves: {successor_code: {de:
 * replaced_code, repo: repo_of_replaced}}}`.
 *
 * Contrast: every returned color holds at least 4.5:1 on the three backgrounds of the theme
 * (--bg, --panel, --panel-2; one set of backgrounds per theme). A base (palette slot or free
 * color, chosen as dark or light as wanted) that does not hold it is lightened to the
 * minimum on a dark background, darkened to the minimum on a light one, at equal hue
 * (`ajuster`); shades spread in lightness within the range that holds it. The Network scene
 * likewise corrects a free color on its backgrounds, at 5:1 like its `--scene-depot-<slot>`
 * tokens (`sceneTint`).
 */

/**
 * The fourteen palette slots, those of the Network view (network.js re-exports them); the
 * size is `vue_reseau.PALETTE` server side. One color per active repository; each slot keeps its
 * family of color in dark and light. None is near gold, which is the human's (`nearGold`): the
 * slots once orange, mustard and amber are leaf green, indigo and raspberry. These are the
 * colors of the dark theme; the scene
 * reads its own in `--scene-depot-<slot>` (darkened variant in light), threads darken them
 * here (`nuances`).
 */
export const SLOT_COLORS = ['#79afff', '#a3ec7f', '#1acaa4', '#c194ff', '#18c1e8', '#fa7fb3',
  '#90c045', '#ff8482', '#e586de', '#8174fc', '#18c6c6', '#97a7fd', '#5bc971', '#fd55a0'];
/**
 * The backgrounds of each theme (odea.css: --bg, --panel, --panel-2 of `:root` and
 * `[data-theme="clair"]`; theme.test.mjs checks the agreement).
 */
export const DARK_BACKGROUNDS = ['#05070f', '#0a1024', '#111a38'];
export const LIGHT_BACKGROUNDS = ['#f4f5fb', '#ffffff', '#eef0f9'];
export const BACKGROUNDS = DARK_BACKGROUNDS;
/**
 * The scene backgrounds: `--scene-fond` of each theme (deep ink in dark, pearl = --bg in
 * light), plus the screen backgrounds where the legend and lists sit.
 */
export const DARK_SCENE_BACKGROUNDS = ['#03050b', ...DARK_BACKGROUNDS];
export const LIGHT_SCENE_BACKGROUNDS = LIGHT_BACKGROUNDS;
/**
 * Fallback for sessions without a repository: seven light colors then five muted ones,
 * computed for the dark background; beyond 12, the golden angle as `hsl(H, 42%, 74%)`. On a
 * light background, darkened to the minimum (`sessionFold`).
 */
const FALLBACK = ['#7dd0f5', '#c3d94f', '#f27ba9', '#56d0c8', '#d0a9f5',
  '#9fe8b0', '#a78bfa', '#98a93e', '#62a2bf', '#a284bf', '#7cb589', '#2fa8a0'];
export const CONTRAST_MIN = 4.5;
const MARGIN = 4.56;      // targeted in computation, so that 8-bit rounding holds 4.5
export const SCENE_CONTRAST = 5;   // that of the --scene-depot-<slot> tokens (odea.css)
const SCENE_MARGIN = 5.06;
const L_MAX = 0.84;     // beyond it, the shade blends into the text (--text)
const L_FLOOR = 0.36; // light background: below it, the shade blends into the text
const STEP = 0.005;
const NO_REPO = 'aucun';
const DEPTH = 16;   // handoff chain: guard against a cycle

// -- color ---------------------------------------------------------------

/** @param {number} c @returns {number} */
const lin = (c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
/** @param {number} c @returns {number} */
const gam = (c) => (c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055);

/** @param {string} hex @returns {number[]} */
function rgb(hex) {
  const v = parseInt(hex.slice(1), 16);
  return [(v >> 16) & 255, (v >> 8) & 255, v & 255];
}

/** @param {string} hex @returns {number} */
function luminance(hex) {
  const [r, g, b] = rgb(hex).map((x) => lin(x / 255));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast of two `#rrggbb` colors. @param {string} a @param {string} b @returns {number} */
export function contrast(a, b) {
  const x = luminance(a); const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

/** @param {string} hex @returns {number[]} */
export function oklab(hex) {
  const [r, g, b] = rgb(hex).map((x) => lin(x / 255));
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s];
}

/** @param {number} L @param {number} a @param {number} b @returns {number[]} */
function toLinear(L, a, b) {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.2914855480 * b) ** 3;
  return [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s];
}

/** @param {number[]} v @returns {boolean} */
const inGamut = (v) => v.every((x) => x >= -1e-4 && x <= 1 + 1e-4);

/** `#rrggbb` from (L, chroma, hue); chroma decreases until it fits in sRGB. */
/** @param {number} L @param {number} C @param {number} h @returns {string} */
function hexDe(L, C, h) {
  let c = C;
  let v = toLinear(L, c * Math.cos(h), c * Math.sin(h));
  for (let i = 0; i < 40 && !inGamut(v); i += 1) {
    c *= 0.95;
    v = toLinear(L, c * Math.cos(h), c * Math.sin(h));
  }
  const o = v.map((x) => Math.round(Math.min(1, Math.max(0, gam(Math.min(1, Math.max(0, x))))) * 255));
  return `#${o.map((x) => x.toString(16).padStart(2, '0')).join('')}`;
}

/** The hue (OKLab angle, degrees) of a color. */
/** @param {string} hex @returns {number} */
export function tintOk(hex) {
  const [, a, b] = oklab(hex);
  return ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;
}

/**
 * Is a color of the family of gold, from orange to yellow? Almost grey, it is of no family.
 * @param {string} hex @returns {boolean}
 */
export function nearGold(hex) {
  const [, a, b] = oklab(hex), hue = tintOk(hex);
  return Math.hypot(a, b) > 0.03 && hue > 35 && hue < 118;
}

/** Perceptual gap (OKLab distance) between two colors. */
/** @param {string} x @param {string} y @returns {number} */
export function gap(x, y) {
  const p = oklab(x); const q = oklab(y);
  return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2]);
}

/** @param {string} hex @param {string[]} backgrounds @param {number} [min] @returns {boolean} */
const holds = (hex, backgrounds, min = CONTRAST_MIN) => backgrounds.every((f) => contrast(hex, f) >= min);
/** Light backgrounds: contrast grows as the color darkens. */
/** @param {string[]} backgrounds @returns {boolean} */
const lightBackgrounds = (backgrounds) => backgrounds.every((f) => luminance(f) > 0.4);

/** The color of the palette slot (modulo, like the Network view). @param {number} slot @param {string[]} [palette] @returns {string} */
export function slotBase(slot, palette = SLOT_COLORS) {
  const list = Array.isArray(palette) && palette.length ? palette : SLOT_COLORS;
  const n = list.length;
  return list[((slot % n) + n) % n];
}

/**
 * The free color of a repository as lowercase `#rrggbb`, or null if the value is not one.
 */
/** @param {unknown} hex @returns {string|null} */
export function freeColor(hex) {
  return typeof hex === 'string' && /^#[0-9a-f]{6}$/i.test(hex) ? hex.toLowerCase() : null;
}

/**
 * The base of a repository: its free color if set (it wins over the slot), else the color of
 * its slot; null without either. As chosen: contrast is held at rendering (`nuances`,
 * `sceneTint`).
 */
/**
 * @param {{slot?: number|null, hex?: string|null}} [choice]
 * @param {string[]} [palette]
 * @returns {string|null}
 */
export function repoBase({ slot, hex } = {}, palette = SLOT_COLORS) {
  return freeColor(hex) || (typeof slot === 'number' && Number.isInteger(slot) ? slotBase(slot, palette) : null);
}

/**
 * The lightness range [lMin, lMax] where the color (C, h) holds `marge` on all backgrounds:
 * on a dark background, from the smallest lightness that holds it to L_MAX; on a light one,
 * from L_FLOOR to the largest.
 */
/** @param {number} C @param {number} h @param {string[]} backgrounds @param {number} margin @returns {[number, number]} */
function range(C, h, backgrounds, margin) {
  const ok = (/** @type {number} */ L) => backgrounds.every((f) => contrast(hexDe(L, C, h), f) >= margin);
  if (!lightBackgrounds(backgrounds)) {
    // minimal lightness that holds the margin on the worst background
    let lo = 0.3; let hi = L_MAX;
    for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) hi = mid; else lo = mid; }
    return [hi, L_MAX];
  }
  // maximal lightness that holds the margin on the worst background
  let lo = L_FLOOR; let hi = 0.95;
  for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) lo = mid; else hi = mid; }
  return [L_FLOOR, lo];
}

/**
 * The base adjusted to the backgrounds: as is if it holds `min` (on a light background,
 * without going below L_FLOOR), else at equal hue and chroma (reduced if the gamut
 * requires), the lightness of the range closest to its own: lightened to the minimum on a
 * dark background, darkened to the minimum on a light one (lightened up to the floor if the
 * human chose it almost black). Returns `{couleur, L, C, h, lMin, lMax}`.
 */
/**
 * @typedef {object} Adjusted
 * @property {string} couleur
 * @property {number} L
 * @property {number} C
 * @property {number} h
 * @property {number} lMin
 * @property {number} lMax
 */
/** @param {string} base @param {string[]} backgrounds @param {number} min @param {number} margin @returns {Adjusted} */
function adjust(base, backgrounds, min, margin) {
  const [L0, a, b] = oklab(base);
  const C = Math.hypot(a, b);
  const h = Math.atan2(b, a);
  const [lMin, lMax] = range(C, h, backgrounds, margin);
  if (holds(base, backgrounds, min) && (!lightBackgrounds(backgrounds) || L0 >= L_FLOOR)) {
    return { couleur: base, L: L0, C, h, lMin, lMax };
  }
  const L = Math.min(lMax, Math.max(lMin, L0));
  return { couleur: hexDe(L, C, h), L, C, h, lMin, lMax };
}

/** @type {Map<string, string>} */
const memoScene = new Map();

/**
 * The scene color of a free color, on the scene backgrounds of a theme: the same minimal
 * correction as in threads, at 5:1 like the `--scene-depot-<slot>` tokens (whose light
 * variant is darkened likewise).
 */
/** @param {unknown} hex @param {boolean} [light] @returns {string|null} */
export function sceneTint(hex, light = false) {
  const base = freeColor(hex);
  if (!base) return null;
  const key = `${base}|${light ? 'c' : 's'}`;
  if (!memoScene.has(key)) {
    memoScene.set(key, adjust(base, light ? LIGHT_SCENE_BACKGROUNDS : DARK_SCENE_BACKGROUNDS,
      SCENE_CONTRAST, SCENE_MARGIN).couleur);
  }
  return memoScene.get(key) ?? null;
}

/**
 * The shades taken so far on one base and one set of backgrounds.
 * @typedef {object} ShadeState
 * @property {string[]} couleurs
 * @property {number} C
 * @property {number} h
 * @property {number[]} grille
 * @property {number[]} loin
 * @property {string[]} hex
 */
/** @type {Map<string, ShadeState>} */
const shadeMemo = new Map();

/**
 * The series of shades of `base` on `fonds`, extended up to `n`. Each additional shade only
 * costs one pass over the lightness grid (`loin` keeps, per grid lightness, its distance to
 * the closest one already taken): a repository counts thousands of sessions on the Sessions
 * screen, and recomputing these distances at each addition froze the page for seconds.
 */
/** @param {string} base @param {number} n @param {string[]} backgrounds @returns {string[]} */
function shadeSequence(base, n, backgrounds) {
  const key = `${base}|${backgrounds.join(',')}`;
  /** @type {ShadeState|undefined} */
  let next = shadeMemo.get(key);
  if (!next) {
    const { couleur: color, L, C, h, lMin, lMax } = adjust(base, backgrounds, CONTRAST_MIN, MARGIN);
    const grid = [];
    for (let x = lMin; x <= lMax + 1e-9; x += STEP) grid.push(x);
    next = { couleurs: [], C, h, grille: grid, loin: grid.map(() => Infinity), hex: [] };
    shadeMemo.set(key, next);
    take(next, color, L);
  }
  while (next.couleurs.length < n) {
    const { grille: grid, loin: far, C, h } = next;
    let k = -1; let dMax = -1;
    for (let i = 0; i < grid.length; i += 1) {
      if (far[i] > dMax + 1e-9) { dMax = far[i]; k = i; }
    }
    // Empty grid (no lightness holds the contrast): the base again.
    if (k < 0) { next.couleurs.push(next.couleurs[0]); continue; }
    if (!next.hex[k]) next.hex[k] = hexDe(grid[k], C, h);
    take(next, next.hex[k], grid[k]);
  }
  return next.couleurs;
}

/** @param {ShadeState} next @param {string} color @param {number} L */
function take(next, color, L) {
  next.couleurs.push(color);
  const { grille: grid, loin: far } = next;
  for (let i = 0; i < grid.length; i += 1) far[i] = Math.min(far[i], Math.abs(grid[i] - L));
}

/**
 * The first `n` shades of a base color on given backgrounds: the base (`ajuster`: lightened,
 * or darkened on a light background, to the minimum if it does not hold the contrast), then,
 * one by one, the lightness farthest from those already taken in the range holding the
 * contrast. Same hue, same chroma (reduced if the gamut requires). Deterministic.
 */
/** @param {string} base @param {number} n @param {string[]} [backgrounds] @returns {string[]} */
export function shades(base, n, backgrounds = BACKGROUNDS) {
  return shadeSequence(base, n, backgrounds).slice(0, n);
}

// -- the register of a thread ----------------------------------------------------

/** @param {string|null|undefined} repo @returns {boolean} */
const hasRepo = (repo) => !!repo && repo !== NO_REPO;

/** `#rrggbb` of an HSL color (degrees, percentages). */
/** @param {number} H @param {number} S @param {number} L @returns {string} */
function hslHex(H, S, L) {
  const s = S / 100; const l = L / 100;
  const k = (/** @type {number} */ n) => (n + H / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (/** @type {number} */ n) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  return `#${[0, 8, 4].map((/** @type {number} */ n) => Math.round(f(n) * 255).toString(16).padStart(2, '0')).join('')}`;
}

/**
 * The fallback color of the i-th account without a repository, on the backgrounds of a
 * theme: `REPLI`, then the golden angle; as is on a dark background (contrasts ≥ 5.0:1),
 * darkened to the minimum on a light one.
 * @param {number} i
 * @param {typeof BACKGROUNDS} [backgrounds]
 * @param {string[] | null} [palette]
 */
export function sessionFold(i, backgrounds = BACKGROUNDS, palette = null) {
  const list = Array.isArray(palette) && palette.length ? palette : FALLBACK;
  const base = i < list.length ? list[i] : (palette && palette.length ? list[i % list.length] : hslHex((i * 137.508) % 360, 42, 74));
  return shades(base, 1, backgrounds)[0];
}

/**
 * The color register of a thread. `fallbackFold(i)`: color of the i-th account without a
 * repository; `backgrounds`: those of the theme; `slotPalette`: optional array or resolver
 * returning `#rrggbb` slot colors for the active palette (defaults to `SLOT_COLORS`).
 * @param {(i: number, palette: string[] | null) => string} fallbackFold
 * @param {typeof BACKGROUNDS} [backgrounds]
 * @param {string[] | (() => string[] | null) | null} [slotPalette]
 */
export function createTints(fallbackFold, backgrounds = BACKGROUNDS, slotPalette = null) {
  /** @type {Map<string, number>} */
  let slots = new Map();
  /** @type {Map<string, string>} */
  let colors = new Map();
  /** @type {Map<string, {de?: string, repo?: string}>} */
  let readingsTaken = new Map();
  /** @type {Map<string, string>} */
  let delivered = new Map();
  /** @type {Map<string, number>} */
  let byRepo = new Map();
  let nFold = 0;
  /** @type {string|null} */
  let lastPaletteKey = null;

  /** @returns {string[]|null} */
  function resolvePalette() {
    const raw = typeof slotPalette === 'function' ? slotPalette() : slotPalette;
    return Array.isArray(raw) && raw.length ? raw : null;
  }

  /**
   * @param {{slots?: Record<string, number>, colors?: Record<string, string>, takeovers?: Record<string, {de?: string, repo?: string}>}|null|undefined} tints
   */
  function putDown(tints) {
    const t = tints || {};
    slots = new Map(Object.entries(t.slots || {}));
    colors = new Map(Object.entries(t.colors || {}));   // free colors
    readingsTaken = new Map(Object.entries(t.takeovers || {}));
    delivered = new Map(); byRepo = new Map(); nFold = 0;
    lastPaletteKey = null;
  }

  /** @param {string} code @param {string|null|undefined} repo @param {number} [depth] @returns {string} */
  function color(code, repo, depth = 0) {
    const pal = resolvePalette();
    const pKey = pal ? pal.join(',') : '';
    if (lastPaletteKey !== null && lastPaletteKey !== pKey) {
      delivered = new Map(); byRepo = new Map(); nFold = 0;
    }
    lastPaletteKey = pKey;
    const done = delivered.get(code);
    if (done !== undefined) return done;
    const link = readingsTaken.get(code);
    let col;
    const base = repo && hasRepo(repo) ? repoBase({ slot: slots.get(repo), hex: colors.get(repo) }, pal || SLOT_COLORS) : null;
    if (link && link.de && link.de !== code && depth < DEPTH) {
      col = color(link.de, link.repo, depth + 1);
    } else if (base && repo) {
      const taken = byRepo.get(repo) || 0;
      byRepo.set(repo, taken + 1);
      col = shadeSequence(base, taken + 1, backgrounds)[taken];
    } else {
      col = fallbackFold(nFold, pal); nFold += 1;
    }
    delivered.set(code, col);
    return col;
  }

  return { poser: putDown, couleur: color };
}
