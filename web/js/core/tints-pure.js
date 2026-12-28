// @ts-check

export const SLOT_COLORS = ['#78a6fd', '#b88dfe', '#ff6ea7', '#189d0a', '#09bae1', '#aed5ff', '#55c44b',
  '#2d84ff', '#8273ff', '#e875e0', '#fe7a6c', '#03997e', '#79eac2', '#ecbcff', '#ffbdc0', '#0b90c5',
  '#b958fe', '#de44d0', '#fa308b', '#fe3831'];
export const SLOT_COLORS_LIGHT = ['#064cce', '#702abc', '#a40b5a', '#065001', '#05657b', '#0268b4', '#0f6f05',
  '#023d87', '#3d229a', '#950891', '#ad010a', '#034d3e', '#027357', '#9c30c0', '#cb0240', '#034763',
  '#5c0e88', '#6f0067', '#79033e', '#7e0407'];
export const SLOT_DISPLAY_ORDER = [6, 3, 12, 11, 4, 15, 5, 7, 0, 8, 1, 16, 13, 9, 17, 2, 18, 14, 10, 19];
export const DARK_BACKGROUNDS = ['#05070f', '#0a1024', '#111a38'];
export const LIGHT_BACKGROUNDS = ['#f4f5fb', '#ffffff', '#eef0f9'];
export const BACKGROUNDS = DARK_BACKGROUNDS;
export const DARK_SCENE_BACKGROUNDS = ['#03050b', ...DARK_BACKGROUNDS];
export const LIGHT_SCENE_BACKGROUNDS = LIGHT_BACKGROUNDS;
const FALLBACK = ['#7dd0f5', '#c3d94f', '#f27ba9', '#56d0c8', '#d0a9f5',
  '#9fe8b0', '#a78bfa', '#98a93e', '#62a2bf', '#a284bf', '#7cb589', '#2fa8a0'];
export const CONTRAST_MIN = 4.5;
// Target 4.56 so 8-bit rounding still meets 4.5:1.
const MARGIN = 4.56;
export const SCENE_CONTRAST = 5;
const SCENE_MARGIN = 5.06;
// Clamp lightness so shades stay distinct from --text.
const L_MAX = 0.84;
const L_FLOOR = 0.36;
const STEP = 0.005;
const NO_REPO = 'aucun';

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

/** WCAG contrast. @param {string} a @param {string} b @returns {number} */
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

/** @param {string} hex @returns {number} */
export function tintOk(hex) {
  const [, a, b] = oklab(hex);
  return ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;
}

/**
 * @param {string} hex @returns {boolean}
 */
export function nearGold(hex) {
  const [, a, b] = oklab(hex), hue = tintOk(hex);
  return Math.hypot(a, b) > 0.03 && hue > 35 && hue < 118;
}

/** @param {string} x @param {string} y @returns {number} */
export function gap(x, y) {
  const p = oklab(x); const q = oklab(y);
  return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2]);
}

/** @param {string} hex @param {string[]} backgrounds @param {number} [min] @returns {boolean} */
const holds = (hex, backgrounds, min = CONTRAST_MIN) => backgrounds.every((f) => contrast(hex, f) >= min);
/** @param {string[]} backgrounds @returns {boolean} */
const lightBackgrounds = (backgrounds) => backgrounds.every((f) => luminance(f) > 0.4);

/** The color of the palette slot (modulo, like the Network view). @param {number} slot @param {string[]} [palette] @returns {string} */
export function slotBase(slot, palette = SLOT_COLORS) {
  const list = Array.isArray(palette) && palette.length ? palette : SLOT_COLORS;
  const n = list.length;
  return list[((slot % n) + n) % n];
}

/** @param {unknown} hex @returns {string|null} */
export function freeColor(hex) {
  return typeof hex === 'string' && /^#[0-9a-f]{6}$/i.test(hex) ? hex.toLowerCase() : null;
}

/**
 * @param {{slot?: number|null, hex?: string|null}} [choice]
 * @param {string[]} [palette]
 * @returns {string|null}
 */
export function repoBase({ slot, hex } = {}, palette = SLOT_COLORS) {
  return freeColor(hex) || (typeof slot === 'number' && Number.isInteger(slot) ? slotBase(slot, palette) : null);
}

/** @param {number} C @param {number} h @param {string[]} backgrounds @param {number} margin @returns {[number, number]} */
function range(C, h, backgrounds, margin) {
  const ok = (/** @type {number} */ L) => backgrounds.every((f) => contrast(hexDe(L, C, h), f) >= margin);
  if (!lightBackgrounds(backgrounds)) {
    let lo = 0.3; let hi = L_MAX;
    for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) hi = mid; else lo = mid; }
    return [hi, L_MAX];
  }
  let lo = L_FLOOR; let hi = 0.95;
  for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) lo = mid; else hi = mid; }
  return [L_FLOOR, lo];
}

/**
 * @typedef {object} Adjusted
 * @property {string} color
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
    return { color: base, L: L0, C, h, lMin, lMax };
  }
  const L = Math.min(lMax, Math.max(lMin, L0));
  return { color: hexDe(L, C, h), L, C, h, lMin, lMax };
}

/** @type {Map<string, string>} */
const memoScene = new Map();

/** @param {unknown} hex @param {boolean} [light] @returns {string|null} */
export function sceneTint(hex, light = false) {
  const base = freeColor(hex);
  if (!base) return null;
  const key = `${base}|${light ? 'c' : 's'}`;
  if (!memoScene.has(key)) {
    memoScene.set(key, adjust(base, light ? LIGHT_SCENE_BACKGROUNDS : DARK_SCENE_BACKGROUNDS,
      SCENE_CONTRAST, SCENE_MARGIN).color);
  }
  return memoScene.get(key) ?? null;
}

/**
 * @typedef {object} ShadeState
 * @property {string[]} colors
 * @property {number} C
 * @property {number} h
 * @property {number[]} grid
 * @property {number[]} far
 * @property {string[]} hex
 */
/** @type {Map<string, ShadeState>} */
const shadeMemo = new Map();

// Incremental distance cache (far) avoids O(n^2) recomputation on repos with thousands of sessions.
/** @param {string} base @param {number} n @param {string[]} backgrounds @returns {string[]} */
function shadeSequence(base, n, backgrounds) {
  const key = `${base}|${backgrounds.join(',')}`;
  /** @type {ShadeState|undefined} */
  let next = shadeMemo.get(key);
  if (!next) {
    const { color, L, C, h, lMin, lMax } = adjust(base, backgrounds, CONTRAST_MIN, MARGIN);
    const grid = [];
    for (let x = lMin; x <= lMax + 1e-9; x += STEP) grid.push(x);
    next = { colors: [], C, h, grid, far: grid.map(() => Infinity), hex: [] };
    shadeMemo.set(key, next);
    take(next, color, L);
  }
  while (next.colors.length < n) {
    const { grid, far, C, h } = next;
    let k = -1; let dMax = -1;
    for (let i = 0; i < grid.length; i += 1) {
      if (far[i] > dMax + 1e-9) { dMax = far[i]; k = i; }
    }
    // Empty grid (no lightness meets contrast): fall back to base.
    if (k < 0) { next.colors.push(next.colors[0]); continue; }
    if (!next.hex[k]) next.hex[k] = hexDe(grid[k], C, h);
    take(next, next.hex[k], grid[k]);
  }
  return next.colors;
}

/** @param {ShadeState} next @param {string} color @param {number} L */
function take(next, color, L) {
  next.colors.push(color);
  const { grid, far } = next;
  for (let i = 0; i < grid.length; i += 1) far[i] = Math.min(far[i], Math.abs(grid[i] - L));
}

/** @param {string} base @param {number} n @param {string[]} [backgrounds] @returns {string[]} */
export function shades(base, n, backgrounds = BACKGROUNDS) {
  return shadeSequence(base, n, backgrounds).slice(0, n);
}

/**
 * @param {string|null|undefined} base
 * @param {unknown} rank server shade rank, absent or 0 keeps the base
 * @param {string[]} backgrounds
 * @returns {string|null}
 */
export function rankedShade(base, rank, backgrounds = BACKGROUNDS) {
  if (!base || !Number.isInteger(rank) || /** @type {number} */ (rank) <= 0) return base || null;
  const k = /** @type {number} */ (rank) % SHADE_COUNT;
  return k ? shades(base, k + 1, backgrounds)[k] : base;
}

/** @param {string|null|undefined} repo @returns {boolean} */
const hasRepo = (repo) => !!repo && repo !== NO_REPO;

/** @param {number} H @param {number} S @param {number} L @returns {string} */
function hslHex(H, S, L) {
  const s = S / 100; const l = L / 100;
  const k = (/** @type {number} */ n) => (n + H / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (/** @type {number} */ n) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  return `#${[0, 8, 4].map((/** @type {number} */ n) => Math.round(f(n) * 255).toString(16).padStart(2, '0')).join('')}`;
}

/**
 * @param {number} i
 * @param {typeof BACKGROUNDS} [backgrounds]
 * @param {string[] | null} [palette]
 */
export function sessionFold(i, backgrounds = BACKGROUNDS, palette = null) {
  const list = Array.isArray(palette) && palette.length ? palette : FALLBACK;
  const base = i < list.length ? list[i] : (palette && palette.length ? list[i % list.length] : hslHex((i * 137.508) % 360, 42, 74));
  return shades(base, 1, backgrounds)[0];
}

export const SHADE_COUNT = 12;

/** @typedef {Record<string, {from?: string, repo?: string}>} Takeovers */

/**
 * @param {(i: number, palette: string[] | null) => string} fallbackFold
 * @param {typeof BACKGROUNDS} [backgrounds]
 * @param {string[] | (() => string[] | null) | null} [slotPalette]
 */
export function createTints(fallbackFold, backgrounds = BACKGROUNDS, slotPalette = null) {
  /** @type {Map<string, number>} */
  let slots = new Map();
  /** @type {Map<string, string>} */
  let colors = new Map();
  /** @type {Map<string, {from?: string, repo?: string}>} */
  let readingsTaken = new Map();
  /** @type {Map<string, string>} */
  let delivered = new Map();
  /** @type {string|null} */
  let lastPaletteKey = null;
  /** @type {Map<string, number>} */
  let ranks = new Map();

  /** @returns {string[]|null} */
  function resolvePalette() {
    const raw = typeof slotPalette === 'function' ? slotPalette() : slotPalette;
    return Array.isArray(raw) && raw.length ? raw : null;
  }

  /**
   * @param {{slots?: Record<string, number>|null, colors?: Record<string, string>|null, takeovers?: Takeovers|null, shades?: Record<string, number>|null}|null|undefined} tints
   */
  function putDown(tints) {
    const t = tints || {};
    for (const repo of new Set([...Object.keys(t.slots || {}), ...Object.keys(t.colors || {})])) {
      if (t.slots && repo in t.slots) slots.set(repo, t.slots[repo]); else slots.delete(repo);
      if (t.colors && repo in t.colors) colors.set(repo, t.colors[repo]); else colors.delete(repo);
    }
    for (const [code, take] of Object.entries(t.takeovers || {})) readingsTaken.set(code, take);
    for (const [code, rank] of Object.entries(t.shades || {})) ranks.set(code, rank);
    delivered = new Map();
    lastPaletteKey = null;
  }

  /** @param {string} code @param {string|null|undefined} repo @returns {string} */
  function color(code, repo) {
    const pal = resolvePalette();
    const pKey = pal ? pal.join(',') : '';
    if (lastPaletteKey !== null && lastPaletteKey !== pKey) {
      delivered = new Map();
    }
    lastPaletteKey = pKey;
    const done = delivered.get(code);
    if (done !== undefined) return done;
    const members = [code];
    const seen = new Set([code]);
    let at = code; let atRepo = repo; let loop = null;
    for (;;) {
      const link = readingsTaken.get(at);
      if (!link || !link.from) break;
      if (seen.has(link.from)) { loop = members.slice(members.indexOf(link.from)); break; }
      at = link.from; atRepo = link.repo;
      seen.add(at); members.push(at);
    }
    const holder = loop ? loop.reduce((m, c) => (c < m ? c : m)) : members.find((m) => Number.isInteger(ranks.get(m)));
    const held = holder === undefined ? undefined : ranks.get(holder);
    const rank = Number.isInteger(held) ? /** @type {number} */ (held) % SHADE_COUNT : 0;
    const col = allot(rank, atRepo, pal);
    delivered.set(code, col);
    return col;
  }

  /** @param {number} rank @param {string|null|undefined} repo @param {string[]|null} pal @returns {string} */
  function allot(rank, repo, pal) {
    const base = repo && hasRepo(repo) ? repoBase({ slot: slots.get(repo), hex: colors.get(repo) }, pal || SLOT_COLORS) : null;
    if (base && repo) return shades(base, rank + 1, backgrounds)[rank];
    return fallbackFold(rank, pal);
  }

  return { poser: putDown, color };
}
