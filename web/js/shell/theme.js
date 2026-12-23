/*
 * Odea v2 — the user's interface, theme.js: switching theme, dark palettes and 3D style. In
 * the ⋯ menu: Appearance (Dark, Light, System), Palette (Sidereal, Emerald, Hologram, Forge)
 * and 3D scene (Sidereal, Hologram, Forge), applied on the gesture, stored in the browser
 * (theme-pure.js). Any change emits `odea:theme` (messages.js redraws Mermaid;
 * network-scene.js switches palette and 3D scene live).
 */
import { tp } from '../i18n/i18n-pure.js';
import { h } from '../core/core.js';
import {
  CHOICES, KEY, PALETTE_KEY, FLOOR_KEY, STYLE_3D_KEY,
  writeChoice, writePalette, writeFloor, writeStyle3d,
  LABELS, PALETTE_LABELS, FLOOR_LABELS, STYLE_3D_LABELS,
  readChoice, readPalette, readFloor, readStyle3d,
  normalizeChoice, normalizePalette, normalizeFloor, normalizeStyle3d,
  PALETTES, FLOORS, STYLES_3D, effectiveTheme, supportsLightPalette,
} from './theme-pure.js';
import { t } from '../i18n/i18n.js';

function storage() {
  try { return window.localStorage; } catch (e) { return null; }
}

const media = window.matchMedia ? window.matchMedia('(prefers-color-scheme: light)') : null;
let choice = readChoice(storage());
let colorPalette = readPalette(storage());
let style3d = readStyle3d(storage());
let floor = readFloor(storage());
/** @type {HTMLElement[]} */
const groups = [];

/** The elements under `root` matching `sel`, typed as HTML elements. @param {ParentNode} root @param {string} sel @returns {HTMLElement[]} */
function htmlAll(root, sel) { return /** @type {HTMLElement[]} */ ([...root.querySelectorAll(sel)]); }

/** The closest HTML element matching `sel`, from `el` up. @param {EventTarget|null} el @param {string} sel @returns {HTMLElement|null} */
function htmlClosest(el, sel) { return /** @type {HTMLElement|null} */ (/** @type {Element} */ (el).closest(sel)); }

/** The applied theme: `clair` or `sombre`. @returns {string} */
function currentTheme() {
  return document.documentElement.dataset.theme === 'clair' ? 'clair' : 'sombre';
}

function apply() {
  const root = document.documentElement;
  const beforeT = currentTheme();
  const beforeP = root.dataset.palette || '';
  const beforeS = root.dataset.style3d || '';
  const beforeFloor = root.dataset.sol || '';
  const t = effectiveTheme(choice, !!(media && media.matches));
  root.dataset.theme = t;
  root.dataset.palette = colorPalette;
  root.dataset.style3d = style3d;
  root.dataset.sol = floor;
  const panel = getComputedStyle(root).getPropertyValue('--panel').trim();
  if (panel) for (const meta of document.querySelectorAll('meta[name="theme-color"]'))
    meta.setAttribute('content', panel);  // all of them: the chosen theme and palette take
                                            // precedence over the system
  for (const g of groups) {
    for (const b of htmlAll(g, '[data-theme-choice]')) {
      const on = b.dataset.themeChoice === choice;
      b.classList.toggle('on', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    }
    for (const b of htmlAll(g, '[data-palette-choice]')) {
      const on = b.dataset.paletteChoice === colorPalette && (t === 'sombre' || supportsLightPalette(colorPalette));
      b.classList.toggle('on', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    }
    for (const b of htmlAll(g, '[data-style3d-choice]')) {
      const on = b.dataset.style3dChoice === style3d;
      b.classList.toggle('on', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    }
    for (const b of htmlAll(g, '[data-floor-choice]')) {
      const on = b.dataset.floorChoice === floor;
      b.classList.toggle('on', on);
      b.setAttribute('aria-checked', on ? 'true' : 'false');
    }
  }
  if (t !== beforeT || (beforeP && colorPalette !== beforeP) || (beforeS && style3d !== beforeS) || (beforeFloor && floor !== beforeFloor)) {
    dispatchEvent(new CustomEvent('odea:theme', { detail: { theme: t, palette: colorPalette, style3d, sol: floor } }));
  }
}

/** The appearance choice (Dark, Light, System), applied and stored. */
/** @param {unknown} c */
function chooseTheme(c) {
  choice = normalizeChoice(c);
  writeChoice(storage(), choice);
  apply();
}

/**
 * The palette choice: switches to dark if the active theme was light and the palette is
 * dark-only, keeps the active theme for dual-mode palettes, stores and emits `odea:theme`.
 */
/** @param {unknown} p */
function choosePalette(p) {
  colorPalette = normalizePalette(p);
  writePalette(storage(), colorPalette);
  if (currentTheme() === 'clair' && !supportsLightPalette(colorPalette)) {
    choice = 'sombre';
    writeChoice(storage(), choice);
  }
  apply();
}

/** The 3D style choice of the Network view (`g`, `i`, `j`), applied live. */
/** @param {unknown} s */
function chooseStyle3d(s) {
  style3d = normalizeStyle3d(s);
  writeStyle3d(storage(), style3d);
  apply();
}

/** The ground reference choice of the Network view (`points`, `orbites`, `grille`, `aucun`). */
/** @param {unknown} s */
function chooseFloor(s) {
  floor = normalizeFloor(s);
  writeFloor(storage(), floor);
  apply();
}

/** @type {Record<string, Array<[string, Record<string, string>]>>} */
const THEME_ICONS = {
  sombre: [['path', { d: 'M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z' }]],
  clair: [['circle', { cx: '12', cy: '12', r: '4' }],
    ['path', { d: 'M12 2.5v2M12 19.5v2M2.5 12h2M19.5 12h2M5.3 5.3l1.4 1.4M17.3 17.3l1.4 1.4M5.3 18.7l1.4-1.4M17.3 6.7l1.4-1.4' }]],
  systeme: [['rect', { x: '3', y: '4', width: '18', height: '13', rx: '2' }],
    ['path', { d: 'M8 21h8M12 17v4' }]],
};

/** @param {string} key */
function themeIcon(key) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  for (const [tag, attrs] of THEME_ICONS[key]) {
    const el = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
    svg.appendChild(el);
  }
  return svg;
}

function updateLabelsTheme() {
  for (const g of groups) {
    g.setAttribute('aria-label', t('menu.appearance'));
    const title = g.querySelector('.menu-theme-t[data-i18n-theme="appearance"]');
    if (title) title.textContent = t('menu.appearance');
    /** @param {HTMLElement} el @param {string|undefined} lbl */
    const setLbl = (el, lbl) => {
      const text = lbl ?? '';
      if (el.childNodes && typeof el.childNodes[Symbol.iterator] === 'function') {
        for (const n of el.childNodes) { if (n.nodeType === 3) { n.nodeValue = text; return; } }
      }
      el.textContent = text;
    };
    for (const [k, key] of [['palette', 'theme.palette'], ['scene3d', 'theme.scene3d'], ['floor3d', 'theme.floor3d']]) {
      const el = g.querySelector(`.menu-theme-t[data-i18n-theme="${k}"]`);
      if (el) el.textContent = tp(key);
      const seg = g.querySelector(`.seg[data-i18n-seg="${k}"]`);
      if (seg) seg.setAttribute('aria-label', tp(key));
    }
    for (const b of htmlAll(g, '[data-theme-choice]')) setLbl(b, t('menu.theme_' + b.dataset.themeChoice) || LABELS[b.dataset.themeChoice || '']);
    for (const b of htmlAll(g, '[data-palette-choice]')) setLbl(b, PALETTE_LABELS[b.dataset.paletteChoice || '']);
    for (const b of htmlAll(g, '[data-style3d-choice]')) setLbl(b, STYLE_3D_LABELS[b.dataset.style3dChoice || '']);
    for (const b of htmlAll(g, '[data-floor-choice]')) setLbl(b, FLOOR_LABELS[b.dataset.floorChoice || '']);
  }
}

/**
 * The "Appearance / Palette / 3D scene" group of the ⋯ menu: the menu stays open to see each
 * change. Left and right arrows move the choice within each row of radio buttons.
 */
export function themeGroup() {
  const g = h('div', { class: 'menu-theme', role: 'group', 'aria-label': t('menu.appearance') },
    h('span', { class: 'menu-theme-t', dataset: { i18nTheme: 'appearance' }, text: t('menu.appearance') }),
    h('div', { class: 'seg', role: 'group', 'aria-label': t('menu.appearance') }, ...CHOICES.map((c) => h('button', {
      type: 'button', role: 'menuitemradio', dataset: { themeChoice: c },
    }, themeIcon(c), t('menu.theme_' + c) || LABELS[c]))),
    h('span', { class: 'menu-theme-t', dataset: { i18nTheme: 'palette' }, text: tp('theme.palette') }),
    h('div', { class: 'seg seg-palettes', role: 'group', dataset: { i18nSeg: 'palette' }, 'aria-label': tp('theme.palette') }, ...PALETTES.map((p) => h('button', {
      type: 'button', role: 'menuitemradio', dataset: { paletteChoice: p },
    }, h('span', { class: `pal-chip pal-${p}`, 'aria-hidden': 'true' }), PALETTE_LABELS[p]))),
    h('span', { class: 'menu-theme-t', dataset: { i18nTheme: 'scene3d' }, text: tp('theme.scene3d') }),
    h('div', { class: 'seg seg-style3d', role: 'group', dataset: { i18nSeg: 'scene3d' }, 'aria-label': tp('theme.scene3d') }, ...STYLES_3D.map((s) => h('button', {
      type: 'button', role: 'menuitemradio', dataset: { style3dChoice: s },
    }, STYLE_3D_LABELS[s]))),
    h('span', { class: 'menu-theme-t', dataset: { i18nTheme: 'floor3d' }, text: tp('theme.floor3d') }),
    h('div', { class: 'seg seg-floor', role: 'group', dataset: { i18nSeg: 'floor3d' }, 'aria-label': tp('theme.floor3d') }, ...FLOORS.map((s) => h('button', {
      type: 'button', role: 'menuitemradio', dataset: { floorChoice: s },
    }, FLOOR_LABELS[s]))));
  g.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    const bt = htmlClosest(ev.target, '[data-theme-choice]');
    if (bt) { ev.stopPropagation(); chooseTheme(bt.dataset.themeChoice); return; }
    const bp = htmlClosest(ev.target, '[data-palette-choice]');
    if (bp) { ev.stopPropagation(); choosePalette(bp.dataset.paletteChoice); return; }
    const bs = htmlClosest(ev.target, '[data-style3d-choice]');
    if (bs) { ev.stopPropagation(); chooseStyle3d(bs.dataset.style3dChoice); return; }
    const bsl = htmlClosest(ev.target, '[data-floor-choice]');
    if (bsl) { ev.stopPropagation(); chooseFloor(bsl.dataset.floorChoice); }
  });
  g.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key !== 'ArrowLeft' && ev.key !== 'ArrowRight') return;
    const seg = htmlClosest(document.activeElement, '.seg');
    if (!seg || !g.contains(seg)) return;
    const btns = htmlAll(seg, 'button');
    const i = btns.indexOf(/** @type {HTMLButtonElement} */ (document.activeElement));
    if (i < 0) return;
    ev.preventDefault();
    ev.stopPropagation();
    const j = ev.key === 'ArrowRight' ? (i + 1) % btns.length : (i - 1 + btns.length) % btns.length;
    const target = btns[j];
    if (target.dataset.themeChoice) chooseTheme(target.dataset.themeChoice);
    else if (target.dataset.paletteChoice) choosePalette(target.dataset.paletteChoice);
    else if (target.dataset.style3dChoice) chooseStyle3d(target.dataset.style3dChoice);
    else if (target.dataset.floorChoice) chooseFloor(target.dataset.floorChoice);
    target.focus();
  });
  groups.push(g);
  apply();
  return g;
}

addEventListener('odea:lang', updateLabelsTheme);

if (media) {
  const follow = () => { if (choice === 'systeme') apply(); };
  if (media.addEventListener) media.addEventListener('change', follow); else if (media.addListener) media.addListener(follow);
}
addEventListener('storage', (/** @type {StorageEvent} */ ev) => {
  if (ev.key !== null && ev.key !== KEY && ev.key !== PALETTE_KEY && ev.key !== STYLE_3D_KEY && ev.key !== FLOOR_KEY) return;
  choice = readChoice(storage());
  colorPalette = readPalette(storage());
  style3d = readStyle3d(storage());
  floor = readFloor(storage());
  apply();
});
