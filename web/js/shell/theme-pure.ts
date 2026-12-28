import { tp } from '../i18n/i18n-pure.ts';

export type ThemeStorage = {
  getItem: (key: string) => string | null;
  setItem: (key: string, value: string) => void;
  removeItem: (key: string) => void;
};

export const KEY = 'odea.theme';
export const CHOICES: string[] = ['sombre', 'clair', 'systeme'];
export const LABELS: Record<string, string> = {
  get sombre() { return tp('menu.theme_sombre'); },
  get clair() { return tp('menu.theme_clair'); },
  get systeme() { return tp('menu.theme_systeme'); },
};

export const PALETTE_KEY = 'odea.palette';
export const DEFAULT_PALETTE = 'editorial';
export const PALETTES: string[] = ['editorial', 'sideral', 'emeraude', 'forge', 'obsidienne', 'nocturne'];
export const DUAL_PALETTES: string[] = [...PALETTES];
export const PALETTE_LABELS: Record<string, string> = {
  get sideral() { return tp('theme.pal_sideral'); },
  get emeraude() { return tp('theme.pal_emeraude'); },
  get forge() { return tp('theme.pal_forge'); },
  get obsidienne() { return tp('theme.pal_obsidienne'); },
  get nocturne() { return tp('theme.pal_nocturne'); },
  get editorial() { return tp('theme.pal_editorial'); },
};

export const STYLE_3D_KEY = 'odea.style3d';
export const DEFAULT_STYLE_3D = 'g';
export const STYLES_3D: string[] = ['g', 'i', 'j'];
export const STYLE_3D_LABELS: Record<string, string> = {
  get g() { return tp('theme.pal_sideral'); },
  get i() { return tp('theme.st_hologram'); },
  get j() { return tp('theme.st_prism'); },
};

export const FLOOR_KEY = 'odea.sol';
export const DEFAULT_FLOOR = 'aucun';
export const FLOORS: string[] = ['radar', 'points', 'grille', 'aucun'];
export const FLOOR_LABELS: Record<string, string> = {
  get radar() { return tp('theme.sol_radar'); },
  get points() { return tp('theme.sol_points'); },
  get grille() { return tp('theme.sol_grid'); },
  get aucun() { return tp('theme.sol_none'); },
};

export function normalizeChoice(v: unknown): string {
  return typeof v === 'string' && CHOICES.includes(v) ? v : 'systeme';
}

export function effectiveTheme(choice: unknown, systemLight: boolean): string {
  const c = normalizeChoice(choice);
  if (c !== 'systeme') return c;
  return systemLight ? 'clair' : 'sombre';
}

export function readChoice(storage: ThemeStorage | null | undefined): string {
  try { return normalizeChoice(storage ? storage.getItem(KEY) : null); } catch (e) { return 'systeme'; }
}

export function writeChoice(storage: ThemeStorage | null, choice: unknown): boolean {
  try {
    if (!storage) return false;
    const c = normalizeChoice(choice);
    if (c === 'systeme') storage.removeItem(KEY); else storage.setItem(KEY, c);
    return true;
  } catch (e) { return false; }
}

export function normalizePalette(v: unknown): string {
  return typeof v === 'string' && PALETTES.includes(v) ? v : DEFAULT_PALETTE;
}

export function supportsLightPalette(v: unknown): boolean {
  return DUAL_PALETTES.includes(normalizePalette(v));
}

export function readPalette(storage: ThemeStorage | null | undefined): string {
  try { return normalizePalette(storage ? storage.getItem(PALETTE_KEY) : null); } catch (e) { return DEFAULT_PALETTE; }
}

export function writePalette(storage: ThemeStorage | null, colorPalette: unknown): boolean {
  try {
    if (!storage) return false;
    const p = normalizePalette(colorPalette);
    if (p === DEFAULT_PALETTE) storage.removeItem(PALETTE_KEY); else storage.setItem(PALETTE_KEY, p);
    return true;
  } catch (e) { return false; }
}

export function normalizeStyle3d(v: unknown): string {
  return typeof v === 'string' && STYLES_3D.includes(v) ? v : DEFAULT_STYLE_3D;
}

export function readStyle3d(storage: ThemeStorage | null | undefined): string {
  try { return normalizeStyle3d(storage ? storage.getItem(STYLE_3D_KEY) : null); } catch (e) { return DEFAULT_STYLE_3D; }
}

export function writeStyle3d(storage: ThemeStorage | null, style: unknown): boolean {
  try {
    if (!storage) return false;
    const s = normalizeStyle3d(style);
    if (s === DEFAULT_STYLE_3D) storage.removeItem(STYLE_3D_KEY); else storage.setItem(STYLE_3D_KEY, s);
    return true;
  } catch (e) { return false; }
}

export function normalizeFloor(v: unknown): string {
  return typeof v === 'string' && FLOORS.includes(v) ? v : DEFAULT_FLOOR;
}

export function readFloor(storage: ThemeStorage | null | undefined): string {
  try { return normalizeFloor(storage ? storage.getItem(FLOOR_KEY) : null); } catch (e) { return DEFAULT_FLOOR; }
}

export function writeFloor(storage: ThemeStorage | null, sol: unknown): boolean {
  try {
    if (!storage) return false;
    const s = normalizeFloor(sol);
    if (s === DEFAULT_FLOOR) storage.removeItem(FLOOR_KEY); else storage.setItem(FLOOR_KEY, s);
    return true;
  } catch (e) { return false; }
}

export type MermaidThemeVariables = {
  background: string;
  fontFamily: string;
  fontSize: string;
  primary: string;
  primaryTextColor: string;
  primaryBorderColor: string;
  secondary: string;
  secondaryTextColor: string;
  secondaryBorderColor: string;
  tertiary: string;
  tertiaryTextColor: string;
  tertiaryBorderColor: string;
  mainBkg: string;
  nodeBorder: string;
  lineColor: string;
  textColor: string;
  titleColor: string;
  clusterBkg: string;
  clusterBorder: string;
  edgeLabelBackground: string;
  actorBkg: string;
  actorBorder: string;
  actorTextColor: string;
  actorLineColor: string;
  signalColor: string;
  signalTextColor: string;
  loopTextColor: string;
  noteBkgColor: string;
  noteBorderColor: string;
  noteTextColor: string;
  labelBoxBkg: string;
  labelBoxBorderColor: string;
  labelTextColor: string;
  activationBkgColor: string;
  activationBorderColor: string;
  sequenceNumberColor: string;
  sectionBkgColor: string;
  sectionBkgColor2: string;
  altSectionBkgColor: string;
  gridColor: string;
  todayLineColor: string;
  taskBkgColor: string;
  taskBorderColor: string;
  taskTextColor: string;
  taskTextOutsideColor: string;
  taskTextLightColor: string;
  taskTextClickableColor: string;
  activeTaskBkgColor: string;
  activeTaskBorderColor: string;
  doneTaskBkgColor: string;
  doneTaskBorderColor: string;
  critBkgColor: string;
  critBorderColor: string;
  attributeBackgroundColorOdd: string;
  attributeBackgroundColorEven: string;
  rowOdd: string;
  rowEven: string;
};

export type MermaidConfig = {
  startOnLoad: boolean;
  securityLevel: string;
  darkMode: boolean;
  theme: string;
  themeVariables: MermaidThemeVariables;
};

// theme: 'base' with all variables set so Mermaid does not compute its own task/line colors and ignore the background.
export function mermaidVariables(j: Partial<Record<string, string>>, light: boolean): MermaidConfig {
  const v = (k: string) => String(j[k] || '').trim();
  const rgba = (k: string, a: string) => `rgba(${v(k)},${a})`;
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
      // taskTextDarkColor is omitted so 'base' inherits textColor (also the pie chart default).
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
      attributeBackgroundColorOdd: v('panel'), attributeBackgroundColorEven: v('panel-2'),
      rowOdd: v('panel'), rowEven: v('panel-2'),
    },
  };
}

export const MERMAID_TOKENS = ['bg', 'panel', 'panel-2', 'line', 'text', 'faint', 'accent', 'tool',
  'warn', 'bad', 'bg-rgb', 'panel-rgb', 'panel-2-rgb', 'accent-fond', 'ligne-forte', 'bad-fond'];
