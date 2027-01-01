export const SLOT_COLORS = ['#78a6fd', '#b88dfe', '#ff6ea7', '#189d0a', '#09bae1', '#aed5ff', '#55c44b',
  '#2d84ff', '#8273ff', '#e875e0', '#fe7a6c', '#03997e', '#79eac2', '#ecbcff', '#ffbdc0', '#0b90c5',
  '#b958fe', '#de44d0', '#fa308b', '#fe3831'];
export const SLOT_COLORS_LIGHT = ['#064cce', '#702abc', '#a40b5a', '#065001', '#05657b', '#0268b4', '#0f6f05',
  '#023d87', '#3d229a', '#950891', '#ad010a', '#034d3e', '#027357', '#9c30c0', '#cb0240', '#034763',
  '#5c0e88', '#6f0067', '#79033e', '#7e0407'];
export const SLOT_NAMES = ['cornflower', 'lavender', 'pink', 'green', 'cyan', 'sky', 'lime', 'blue', 'indigo', 'orchid',
  'coral', 'teal', 'mint', 'lilac', 'blush', 'ocean', 'purple', 'magenta', 'raspberry', 'red'] as const;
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

const lin = (c: number): number => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const gam = (c: number): number => (c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055);

function rgb(hex: string): number[] {
  const v = parseInt(hex.slice(1), 16);
  return [(v >> 16) & 255, (v >> 8) & 255, v & 255];
}

function luminance(hex: string): number {
  const [r, g, b] = rgb(hex).map((x) => lin(x / 255));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast. */
export function contrast(a: string, b: string): number {
  const x = luminance(a); const y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

export function oklab(hex: string): number[] {
  const [r, g, b] = rgb(hex).map((x) => lin(x / 255));
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  return [0.2104542553 * l + 0.7936177850 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.4285922050 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.8086757660 * s];
}

function toLinear(L: number, a: number, b: number): number[] {
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const m = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.2914855480 * b) ** 3;
  return [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s];
}

const inGamut = (v: number[]): boolean => v.every((x) => x >= -1e-4 && x <= 1 + 1e-4);

function hexDe(L: number, C: number, h: number): string {
  let c = C;
  let v = toLinear(L, c * Math.cos(h), c * Math.sin(h));
  for (let i = 0; i < 40 && !inGamut(v); i += 1) {
    c *= 0.95;
    v = toLinear(L, c * Math.cos(h), c * Math.sin(h));
  }
  const o = v.map((x) => Math.round(Math.min(1, Math.max(0, gam(Math.min(1, Math.max(0, x))))) * 255));
  return `#${o.map((x) => x.toString(16).padStart(2, '0')).join('')}`;
}

export function groundShade(color: unknown, ground: unknown, share: number): string | null {
  const own = freeColor(color); const under = freeColor(ground);
  if (!own || !under) return null;
  const [L, a, b] = oklab(own);
  const base = oklab(under)[0];
  const part = Math.min(1, Math.max(0, share));
  return hexDe(base + (L - base) * part, Math.hypot(a, b) * Math.max(0.15, part), Math.atan2(b, a));
}

export interface ProjectTone { chroma: number; spread: number; light: number; warm: number }

const HUE_REACH = (18 * Math.PI) / 180;

export function projectTone(color: string, tone: ProjectTone, onLight = false): string {
  const own = freeColor(color);
  if (!own || (tone.chroma === 1 && tone.spread === 1 && !tone.light && !tone.warm)) return color;
  const [L, a, b] = oklab(own);
  const mid = onLight ? 0.46 : 0.72;
  const level = Math.min(L_MAX, Math.max(L_FLOOR, mid + (L - mid) * tone.spread + tone.light));
  const hue = Math.atan2(b, a);
  const pulled = Math.atan2(b * tone.chroma + tone.warm, a * tone.chroma);
  const turn = Math.atan2(Math.sin(pulled - hue), Math.cos(pulled - hue));
  const chroma = Math.hypot(a, b) * tone.chroma;
  let toned = hexDe(level, chroma, hue + Math.min(HUE_REACH, Math.max(-HUE_REACH, turn)));
  if (nearGold(toned) && !nearGold(own)) toned = hexDe(level, chroma, hue);
  return adjust(toned, onLight ? LIGHT_SCENE_BACKGROUNDS : DARK_SCENE_BACKGROUNDS, SCENE_CONTRAST, SCENE_MARGIN).color;
}

export function tintOk(hex: string): number {
  const [, a, b] = oklab(hex);
  return ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360;
}

export function nearGold(hex: string): boolean {
  const [, a, b] = oklab(hex), hue = tintOk(hex);
  return Math.hypot(a, b) > 0.03 && hue > 35 && hue < 118;
}

export function gap(x: string, y: string): number {
  const p = oklab(x); const q = oklab(y);
  return Math.hypot(p[0] - q[0], p[1] - q[1], p[2] - q[2]);
}

const holds = (hex: string, backgrounds: string[], min = CONTRAST_MIN): boolean => backgrounds.every((f) => contrast(hex, f) >= min);
const lightBackgrounds = (backgrounds: string[]): boolean => backgrounds.every((f) => luminance(f) > 0.4);

/** The color of the palette slot (modulo, like the Network view). */
export function slotBase(slot: number, palette: string[] = SLOT_COLORS): string {
  const list = Array.isArray(palette) && palette.length ? palette : SLOT_COLORS;
  const n = list.length;
  return list[((slot % n) + n) % n];
}

export function freeColor(hex: unknown): string | null {
  return typeof hex === 'string' && /^#[0-9a-f]{6}$/i.test(hex) ? hex.toLowerCase() : null;
}

export function repoBase({ slot, hex }: { slot?: number | null; hex?: string | null } = {}, palette: string[] = SLOT_COLORS): string | null {
  return freeColor(hex) || (typeof slot === 'number' && Number.isInteger(slot) ? slotBase(slot, palette) : null);
}

function range(C: number, h: number, backgrounds: string[], margin: number): [number, number] {
  const ok = (L: number) => backgrounds.every((f) => contrast(hexDe(L, C, h), f) >= margin);
  if (!lightBackgrounds(backgrounds)) {
    let lo = 0.3; let hi = L_MAX;
    for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) hi = mid; else lo = mid; }
    return [hi, L_MAX];
  }
  let lo = L_FLOOR; let hi = 0.95;
  for (let i = 0; i < 30; i += 1) { const mid = (lo + hi) / 2; if (ok(mid)) lo = mid; else hi = mid; }
  return [L_FLOOR, lo];
}

interface Adjusted {
  color: string;
  L: number;
  C: number;
  h: number;
  lMin: number;
  lMax: number;
}
function adjust(base: string, backgrounds: string[], min: number, margin: number): Adjusted {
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

const memoScene = new Map<string, string>();

export function sceneTint(hex: unknown, light = false): string | null {
  const base = freeColor(hex);
  if (!base) return null;
  const key = `${base}|${light ? 'c' : 's'}`;
  if (!memoScene.has(key)) {
    memoScene.set(key, adjust(base, light ? LIGHT_SCENE_BACKGROUNDS : DARK_SCENE_BACKGROUNDS,
      SCENE_CONTRAST, SCENE_MARGIN).color);
  }
  return memoScene.get(key) ?? null;
}

interface ShadeState {
  colors: string[];
  C: number;
  h: number;
  grid: number[];
  far: number[];
  hex: string[];
}
const shadeMemo = new Map<string, ShadeState>();

// Incremental distance cache (far) avoids O(n^2) recomputation on repos with thousands of sessions.
function shadeSequence(base: string, n: number, backgrounds: string[]): string[] {
  const key = `${base}|${backgrounds.join(',')}`;
  let next: ShadeState | undefined = shadeMemo.get(key);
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

function take(next: ShadeState, color: string, L: number) {
  next.colors.push(color);
  const { grid, far } = next;
  for (let i = 0; i < grid.length; i += 1) far[i] = Math.min(far[i], Math.abs(grid[i] - L));
}

export function shades(base: string, n: number, backgrounds: string[] = BACKGROUNDS): string[] {
  return shadeSequence(base, n, backgrounds).slice(0, n);
}

export function rankedShade(base: string | null | undefined, rank: unknown, backgrounds: string[] = BACKGROUNDS): string | null {
  if (!base || !Number.isInteger(rank) || (rank as number) <= 0) return base || null;
  const k = (rank as number) % SHADE_COUNT;
  return k ? shades(base, k + 1, backgrounds)[k] : base;
}

const hasRepo = (repo: string | null | undefined): boolean => !!repo && repo !== NO_REPO;

function hslHex(H: number, S: number, L: number): string {
  const s = S / 100; const l = L / 100;
  const k = (n: number) => (n + H / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (n: number) => l - a * Math.max(-1, Math.min(k(n) - 3, Math.min(9 - k(n), 1)));
  return `#${[0, 8, 4].map((n) => Math.round(f(n) * 255).toString(16).padStart(2, '0')).join('')}`;
}

export function sessionFold(i: number, backgrounds: string[] = BACKGROUNDS, palette: string[] | null = null) {
  const list = Array.isArray(palette) && palette.length ? palette : FALLBACK;
  const base = i < list.length ? list[i] : (palette && palette.length ? list[i % list.length] : hslHex((i * 137.508) % 360, 42, 74));
  return shades(base, 1, backgrounds)[0];
}

export const SHADE_COUNT = 12;

export type Takeovers = Record<string, { from?: string; repo?: string }>;

export function createTints(fallbackFold: (i: number, palette: string[] | null) => string, backgrounds: string[] = BACKGROUNDS, slotPalette: string[] | (() => string[] | null) | null = null) {
  let slots = new Map<string, number>();
  let colors = new Map<string, string>();
  let readingsTaken = new Map<string, { from?: string; repo?: string }>();
  let delivered = new Map<string, string>();
  let lastPaletteKey: string | null = null;
  let ranks = new Map<string, number>();

  function resolvePalette(): string[] | null {
    const raw = typeof slotPalette === 'function' ? slotPalette() : slotPalette;
    return Array.isArray(raw) && raw.length ? raw : null;
  }

  function putDown(tints: { slots?: Record<string, number> | null; colors?: Record<string, string> | null; takeovers?: Takeovers | null; shades?: Record<string, number> | null } | null | undefined) {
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

  function color(code: string, repo: string | null | undefined): string {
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
    const rank = Number.isInteger(held) ? (held as number) % SHADE_COUNT : 0;
    const col = allot(rank, atRepo, pal);
    delivered.set(code, col);
    return col;
  }

  function allot(rank: number, repo: string | null | undefined, pal: string[] | null): string {
    const base = repo && hasRepo(repo) ? repoBase({ slot: slots.get(repo), hex: colors.get(repo) }, pal || SLOT_COLORS) : null;
    if (base && repo) return shades(base, rank + 1, backgrounds)[rank];
    return fallbackFold(rank, pal);
  }

  return { poser: putDown, color };
}
