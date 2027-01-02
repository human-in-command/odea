
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const P = await import(STATIC + 'js/shell/theme-pure.ts');
const T = await import(STATIC + 'js/core/tints-pure.ts');
const R = await import(STATIC + 'js/network/network-style.ts');
const NP = await import(STATIC + 'js/network/network-palette-pure.ts');

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

// Every non-vendor stylesheet under web/ (odea.css, css/*.css, and any new
// directory such as guest/) is held to the same token and color rules.
function collectStylesheets(dir, relBase = '') {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
    const rel = relBase ? `${relBase}/${entry.name}` : entry.name;
    if (entry.isDirectory()) {
      if (rel === 'vendor') continue;
      out.push(...collectStylesheets(path.join(dir, entry.name), rel));
    } else if (entry.isFile() && entry.name.endsWith('.css')) {
      out.push(rel);
    }
  }
  return out;
}

const ALL_CSS_FILES = collectStylesheets(STATIC);
const INDEX = readFileSync(STATIC + 'index.html', 'utf8');
const LINKED_CSS = [...INDEX.matchAll(/href="\/static\/css\/([^"]+\.css)"/g)].map((m) => m[1]);
const FEUILLES = LINKED_CSS.length
  ? LINKED_CSS
  : (existsSync(STATIC + 'css') ? readdirSync(STATIC + 'css').filter((f) => f.endsWith('.css')).sort() : []);
const CSS_SOURCES = Object.fromEntries(
  ['odea.css', ...FEUILLES.map((f) => 'css/' + f)].map((rel) => [rel, readFileSync(STATIC + rel, 'utf8').replace(/\/\*[\s\S]*?\*\//g, '')]),
);
const CSS = Object.values(CSS_SOURCES).join('\n');
const ESTJETONS = /^\s*(?:--[\w-]+\s*:[^;]*;\s*|color-scheme\s*:[^;]*;\s*)*$/;

function isThemeTokenSelector(sel) {
  return /^(?::root|\[data-(?:theme|palette)(?:="[^"]+")?\])(?:\[data-(?:theme|palette)="[^"]+"\])*(?:\s+#view-reseau)?$/.test(sel.trim());
}

function blocs(cssText = CSS) {
  const out = [];
  const re = /([^{}]+)\{([^{}]*)\}/g;
  let m;
  while ((m = re.exec(cssText))) {
    const selectors = m[1].split(',').map((sel) => sel.trim());
    if (selectors.every(isThemeTokenSelector) && ESTJETONS.test(m[2]) && /--[\w-]+\s*:/.test(m[2])) {
      out.push({ sel: m[1].trim(), corps: m[2], debut: m.index, fin: re.lastIndex });
    }
  }
  return out;
}

cas('theme token exemption accepts theme selectors only', () => {
  assert.equal(isThemeTokenSelector(':root[data-theme="clair"][data-palette="forge"]'), true);
  assert.equal(isThemeTokenSelector('[data-theme="clair"] #view-reseau'), true);
  assert.equal(isThemeTokenSelector('.trv'), false);
  assert.equal(isThemeTokenSelector('.card'), false);
});

function jetonsDe(motifSel) {
  const j = {};
  for (const b of blocs()) {
    if (!b.sel.split(',').some((s) => motifSel.test(s.trim()))) continue;
    for (const [, k, v] of b.corps.matchAll(/--([\w-]+)\s*:\s*([^;]+);/g)) j[k] = v.trim();
  }
  return j;
}

const SOMBRE = jetonsDe(/^:root$/);
const CLAIR = { ...SOMBRE, ...jetonsDe(/^\[data-theme="clair"\]$/) };
const EMERAUDE = { ...SOMBRE, ...jetonsDe(/^:root\[data-theme="sombre"\]\[data-palette="emeraude"\]$/) };
const FORGE = { ...SOMBRE, ...jetonsDe(/^:root\[data-theme="sombre"\]\[data-palette="forge"\]$/) };
const OBSIDIENNE = { ...SOMBRE, ...jetonsDe(/^:root\[data-theme="sombre"\]\[data-palette="obsidienne"\]$/) };
const NOCTURNE = { ...SOMBRE, ...jetonsDe(/^:root\[data-theme="sombre"\]\[data-palette="nocturne"\]$/) };
const EDITORIAL_SOMBRE = { ...SOMBRE, ...jetonsDe(/^:root\[data-theme="sombre"\]\[data-palette="editorial"\]$/) };
const EMERAUDE_CLAIR = { ...CLAIR, ...jetonsDe(/^:root\[data-theme="clair"\]\[data-palette="emeraude"\]$/) };
const FORGE_CLAIR = { ...CLAIR, ...jetonsDe(/^:root\[data-theme="clair"\]\[data-palette="forge"\]$/) };
const OBSIDIENNE_CLAIR = { ...CLAIR, ...jetonsDe(/^:root\[data-theme="clair"\]\[data-palette="obsidienne"\]$/) };
const NOCTURNE_CLAIR = { ...CLAIR, ...jetonsDe(/^:root\[data-theme="clair"\]\[data-palette="nocturne"\]$/) };
const EDITORIAL_CLAIR = { ...CLAIR, ...jetonsDe(/^:root\[data-theme="clair"\]\[data-palette="editorial"\]$/) };

const TOUTES_PALETTES = [
  ['sideral', SOMBRE],
  ['emeraude', EMERAUDE],
  ['forge', FORGE],
  ['obsidienne', OBSIDIENNE],
  ['nocturne', NOCTURNE],
  ['editorial', EDITORIAL_SOMBRE],
  ['clair', CLAIR],
  ['emeraude-clair', EMERAUDE_CLAIR],
  ['forge-clair', FORGE_CLAIR],
  ['obsidienne-clair', OBSIDIENNE_CLAIR],
  ['nocturne-clair', NOCTURNE_CLAIR],
  ['editorial-clair', EDITORIAL_CLAIR],
];

const hex6 = (v) => {
  const h = v.replace('#', '');
  return '#' + (h.length === 3 ? [...h].map((c) => c + c).join('') : h).toLowerCase();
};

function findHardcodedColors(cssText) {
  let reste = cssText.replace(/\/\*[\s\S]*?\*\//g, '');
  for (const b of blocs(reste).reverse()) reste = reste.slice(0, b.debut) + reste.slice(b.fin);
  reste = reste.replace(/url\((["'])data:image\/svg\+xml,[\s\S]*?\1\)/g, 'url()');
  const hexOrFn = [...reste.matchAll(/#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?)\(\s*[\d.]/g)].map((x) => x[0]);
  const named = [...reste.matchAll(/:\s*[^;{}]*\b(white|black|red|blue|green|gray|grey)\b/g)].map((x) => x[1]);
  return { hexOrFn, named };
}

cas('stylesheet scan accepts token-only colors and refuses hardcoded colors', () => {
  assert.ok(ALL_CSS_FILES.includes('guest/guest.css'), 'non-css/ stylesheets are included');
  assert.deepEqual(
    findHardcodedColors(':root { --accent: #123456; } .btn { color: var(--accent); }'),
    { hexOrFn: [], named: [] },
  );
  assert.deepEqual(
    findHardcodedColors('.btn { color: #123456; background: white; }'),
    { hexOrFn: ['#123456'], named: ['white'] },
  );
});

cas('every stylesheet: no hardcoded color outside token blocks', () => {
  for (const rel of ALL_CSS_FILES) {
    const raw = readFileSync(path.join(STATIC, rel), 'utf8');
    const { hexOrFn, named } = findHardcodedColors(raw);
    assert.deepEqual(hexOrFn, [], `${rel}: hardcoded hex/rgb/hsl color(s) outside token blocks`);
    assert.deepEqual(named, [], `${rel}: hardcoded named color(s) outside token blocks`);
  }
});

cas('every stylesheet: never color: var(--chart-*) on text; the guest page hides with the hidden attribute', () => {
  for (const rel of ALL_CSS_FILES) {
    const cleaned = readFileSync(path.join(STATIC, rel), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
    assert.doesNotMatch(cleaned, /(?<![\w-])color\s*:\s*var\(--chart-/, `${rel}: must never use --chart-* on text color`);
    // An author rule (#guest-compose textarea { display: block }) must not show a hidden area.
    if (rel === 'guest/guest.css') {
      assert.match(cleaned, /\[hidden\]\s*\{\s*display\s*:\s*none\s*!important\s*;?\s*\}/, 'guest/guest.css: [hidden] must be display: none !important');
    }
  }
});

cas('odea.css: every used var(--x) is a defined token', () => {
  const definis = new Set([...CSS.matchAll(/(--[\w-]+)\s*:/g)].map((x) => x[1]));
  // set inline by the JS (session hues, viewer, Network)
  for (const k of ['--sess', '--sess-light', '--video-veil']) definis.add(k);
  const inconnus = [...new Set([...CSS.matchAll(/var\((--[\w-]+)/g)].map((x) => x[1]))].filter((k) => !definis.has(k));
  // tokens set by other modules: tolerated if they have a fallback
  const sansRepli = inconnus.filter((k) => !new RegExp(`var\\(${k}\\s*,`).test(CSS));
  assert.deepEqual(sansRepli, []);
});

cas('odea.css: no clip-path on cards in the Forge palette', () => {
  const iDa = CSS.indexOf('.ov-grid .glabel');
  assert.ok(iDa >= 0, 'section DA 2026 introuvable');
  assert.ok(!/clip-path\s*:/.test(CSS.slice(iDa)), 'pas de clip-path dans les habillages de palettes');
});

cas('phone: the tab bar and its padding come back 400 ms after a blur, even under reduced motion (#2141)', () => {
  // The delay is set with !important so the reduced-motion reset (`transition: none !important`
  // on every element) cannot cancel it; focus shows at once, with the same weight.
  const requis = [
    /#app \{ padding-bottom: calc\(76px \+ env\(safe-area-inset-bottom\)\); transition: padding-bottom 0s linear 400ms !important; \}/,
    /\.top \.nav \{ transition: visibility 0s linear 400ms !important; \}/,
    /#app:has\(main :is\(input, textarea, select\):focus\) \{ padding-bottom: 0; transition: none !important; \}/,
    /#app:has\(main :is\(input, textarea, select\):focus\) \.top \.nav \{ visibility: hidden; pointer-events: none; transition: none !important; \}/,
  ];
  for (const re of requis) assert.match(CSS, re, `missing or weakened: ${re}`);
});

cas('phone: opening a thread is not delayed by the tab bar transition (#2141)', () => {
  assert.match(CSS, /#app:has\(#view-threads\.on \.threads-layout\.detail\) \{ padding-bottom: 0; transition: none !important; \}/);
});

cas('Mermaid: variables read from tokens, valid across all palettes', () => {
  for (const [nom, j] of TOUTES_PALETTES) {
    const clair = nom === 'clair' || nom.endsWith('-clair');
    const v = P.mermaidVariables(j, clair);
    assert.equal(v.darkMode, !clair, nom);
    const tv = v.themeVariables;
    assert.equal(tv.background, j.bg, nom);
    assert.equal(tv.primary, j['panel-2'], nom);
    assert.equal(tv.primaryTextColor, j.text, nom);
    assert.equal(tv.primaryBorderColor, j.faint, nom);
    assert.equal(tv.secondary, j.panel, nom);
    assert.equal(tv.noteBorderColor, j.warn, nom);
    assert.equal(tv.labelBoxBorderColor, j.accent, nom);
    assert.equal(tv.taskTextClickableColor, j.tool, nom);
    assert.equal(tv.critBorderColor, j.bad, nom);
    assert.equal(tv.sequenceNumberColor, j.bg, nom);
    assert.equal(tv.sectionBkgColor, `rgba(${j['panel-2-rgb']},.55)`, nom);
    for (const [k, x] of Object.entries(tv)) {
      if (k === 'fontFamily' || k === 'fontSize') continue;
      assert.ok(/^(#[0-9a-f]{6}|rgba\([\d, ]+,\s*\.\d+\))$/i.test(x), `${nom} ${k} = ${x} : pas une couleur lisible par mermaid`);
    }
  }
});

cas('choice: three values, anything else defaults to "system"', () => {
  assert.deepEqual(P.CHOICES, ['sombre', 'clair', 'systeme']);
  for (const c of P.CHOICES) assert.equal(P.normalizeChoice(c), c);
  for (const x of [null, undefined, '', 'Clair', 'dark', 42, {}]) assert.equal(P.normalizeChoice(x), 'systeme');
});

cas('effective theme: manual choice takes precedence, "system" follows preference', () => {
  assert.equal(P.effectiveTheme('sombre', true), 'sombre');
  assert.equal(P.effectiveTheme('clair', false), 'clair');
  assert.equal(P.effectiveTheme('systeme', true), 'clair');
  assert.equal(P.effectiveTheme('systeme', false), 'sombre');
  assert.equal(P.effectiveTheme('nimporte', true), 'clair');
});

cas('theme storage: reads and writes, never throws when storage is missing or denied', () => {
  const m = new Map();
  const st = { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k) };
  assert.equal(P.readChoice(st), 'systeme');
  assert.equal(P.writeChoice(st, 'clair'), true);
  assert.equal(m.get(P.KEY), 'clair');
  assert.equal(P.readChoice(st), 'clair');
  assert.equal(P.writeChoice(st, 'systeme'), true);
  assert.equal(m.has(P.KEY), false, '« système » efface la clé');
  const refuse = { getItem() { throw new Error('SecurityError'); }, setItem() { throw new Error('QuotaExceeded'); }, removeItem() { throw new Error('x'); } };
  assert.equal(P.readChoice(refuse), 'systeme');
  assert.equal(P.writeChoice(refuse, 'clair'), false);
  assert.equal(P.readChoice(null), 'systeme');
  assert.equal(P.writeChoice(undefined, 'clair'), false);
});

cas('palettes: six values, anything else defaults to "editorial", storage never throws', () => {
  assert.equal(P.PALETTE_KEY, 'odea.palette');
  assert.equal(P.DEFAULT_PALETTE, 'editorial');
  assert.deepEqual(P.PALETTES, ['editorial', 'sideral', 'emeraude', 'forge', 'obsidienne', 'nocturne']);
  assert.deepEqual(P.DUAL_PALETTES, P.PALETTES);
  for (const p of P.PALETTES) assert.equal(P.supportsLightPalette(p), true, `light mode supported for ${p}`);
  for (const p of P.PALETTES) assert.equal(P.normalizePalette(p), p);
  for (const x of [null, undefined, '', 'Forge', 'cyan', 'pcb', 'h', 42, {}]) assert.equal(P.normalizePalette(x), 'editorial');
  const m = new Map();
  const st = { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k) };
  assert.equal(P.readPalette(st), 'editorial');
  assert.equal(P.writePalette(st, 'nocturne'), true);
  assert.equal(m.get(P.PALETTE_KEY), 'nocturne');
  assert.equal(P.readPalette(st), 'nocturne');
  assert.equal(P.writePalette(st, 'sideral'), true);
  assert.equal(m.get(P.PALETTE_KEY), 'sideral');
  assert.equal(P.readPalette(st), 'sideral');
  assert.equal(P.writePalette(st, 'editorial'), true);
  assert.equal(m.has(P.PALETTE_KEY), false, 'défaut « editorial » efface la clé');
  const refuse = { getItem() { throw new Error('SecurityError'); }, setItem() { throw new Error('QuotaExceeded'); }, removeItem() { throw new Error('x'); } };
  assert.equal(P.readPalette(refuse), 'editorial');
  assert.equal(P.writePalette(refuse, 'obsidienne'), false);
  assert.equal(P.readPalette(null), 'editorial');
  assert.equal(P.writePalette(undefined, 'emeraude'), false);
});

cas('3D styles: three values (g, i, j), anything else defaults to "g", storage never throws', () => {
  assert.equal(P.STYLE_3D_KEY, 'odea.style3d');
  assert.deepEqual(P.STYLES_3D, ['g', 'i', 'j']);
  for (const s of P.STYLES_3D) assert.equal(P.normalizeStyle3d(s), s);
  for (const x of [null, undefined, '', 'a', 'd', 'e', 'f', 'h', 'G', 42, {}]) assert.equal(P.normalizeStyle3d(x), 'g');
  const m = new Map();
  const st = { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: (k) => m.delete(k) };
  assert.equal(P.readStyle3d(st), 'g');
  assert.equal(P.writeStyle3d(st, 'i'), true);
  assert.equal(m.get(P.STYLE_3D_KEY), 'i');
  assert.equal(P.readStyle3d(st), 'i');
  assert.equal(P.writeStyle3d(st, 'g'), true);
  assert.equal(m.has(P.STYLE_3D_KEY), false, 'défaut « g » efface la clé');
  const refuse = { getItem() { throw new Error('SecurityError'); }, setItem() { throw new Error('QuotaExceeded'); }, removeItem() { throw new Error('x'); } };
  assert.equal(P.readStyle3d(refuse), 'g');
  assert.equal(P.writeStyle3d(refuse, 'j'), false);
  assert.equal(P.readStyle3d(null), 'g');
  assert.equal(P.writeStyle3d(undefined, 'i'), false);
});

cas('network-style.ts: dynamic art direction (g, i, j only) and discarded tracks pruned', () => {
  assert.equal(R.currentTrack(), 'g');
  assert.equal(R.DA.piste, 'g');
  assert.equal(R.DA.unite, 'fendu');
  assert.equal(R.DA.gardeFut, true);
  assert.equal(R.vault(), 0.22);
  const prevDoc = globalThis.document;
  try {
    globalThis.document = { documentElement: { dataset: { style3d: 'i' } } };
    assert.equal(R.currentTrack(), 'i');
    assert.equal(R.DA.piste, 'i');
    assert.equal(R.DA.unite, 'feuillets');
    assert.equal(R.DA.ile, 'barriere');
    assert.equal(R.vault(), 0.26);
    globalThis.document.documentElement.dataset.style3d = 'j';
    assert.equal(R.currentTrack(), 'j');
    assert.equal(R.DA.unite, 'prisme');
    assert.equal(R.DA.gardeFut, true);
    assert.equal(R.vault(), 0);
    assert.equal(R.DA.sol, 'aucun');
    globalThis.document.documentElement.dataset.sol = 'points';
    assert.equal(R.DA.sol, 'points');
    globalThis.document.documentElement.dataset.style3d = 'h';
    assert.equal(R.currentTrack(), 'g', 'h écarté retombe sur g');
  } finally {
    if (prevDoc === undefined) delete globalThis.document; else globalThis.document = prevDoc;
  }
});

cas('the counter has a bounded width that the time strip leaves free', () => {
  const px = (rule) => Number(rule.exec(CSS)[1]);
  const widest = px(/\.ov-stats \{[^}]*max-width: (\d+)px/);
  const offset = px(/\.ov-stats \{[^}]*right: (\d+)px/);
  const kept = [...CSS.matchAll(/\.ov-timeline \{[^}]*?[\s;{]right: (\d+)px/g)].map((m) => Number(m[1]));
  assert.equal(kept.length, 2);
  for (const right of kept) assert.ok(right >= widest + offset, `${right}px for a counter of ${widest + offset}px`);
  // from 1280 px it is centred, `calc(100% - N px)` wide: N/2 stays free on each side
  assert.ok(px(/\.ov-timeline \{[^}]*width: min\(760px, calc\(100% - (\d+)px\)\)/) / 2 >= widest + offset);
});

cas('without WebGL the title sits above the text', () => {
  assert.match(CSS, /\.no-webgl \{[^}]*flex-direction: column/);
});

cas('the page shows its loading notice before any module runs', () => {
  const boot = /<div class="boot" id="boot"[^>]*>[\s\S]*?<\/div>/.exec(INDEX);
  assert.ok(boot, '#boot in index.html');
  assert.ok(!boot[0].includes('hidden'), 'visible from the first paint');
  assert.ok(boot[0].includes('Chargement…') && boot[0].includes('Loading…'));
});

cas('Network view declares #ov-unread status banner hidden by default', () => {
  assert.match(INDEX, /<div[^>]+id="ov-unread"[^>]+role="status"[^>]+hidden/, '#ov-unread in index.html');
});

cas('reduced motion keeps the wait before the retry link of the start', () => {
  assert.match(CSS, /\.boot-retry \{[^}]*animation: boot-retry-wait 0s 15s backwards !important;/);
  assert.match(CSS, /\.boot-failure \.boot-retry \{ animation: none !important; \}/);
});

cas('pre-render boot script reads the same keys and sets the same attributes', () => {
  const src = readFileSync(STATIC + 'js/theme-boot.ts', 'utf8');
  assert.ok(src.includes(`'${P.KEY}'`), 'clé de stockage thème');
  assert.ok(src.includes(`'${P.PALETTE_KEY}'`), 'clé de stockage palette');
  assert.ok(src.includes(`'${P.STYLE_3D_KEY}'`), 'clé de stockage style 3D');
  assert.ok(src.includes('dataset.theme'), 'attribut data-theme');
  assert.ok(src.includes('dataset.palette'), 'attribut data-palette');
  assert.ok(src.includes('dataset.style3d'), 'attribut data-style3d');
  assert.ok(src.includes('prefers-color-scheme: light'), 'préférence système');
  assert.ok(!/\bexport\b|\bimport\b/.test(src), 'script classique (exécuté avant le premier rendu)');
  const html = INDEX;
  const iCss = html.indexOf('/static/odea.css'); const iAvant = html.indexOf('/static/js/theme-boot.ts');
  const iBody = html.indexOf('<body');
  assert.ok(iAvant > iCss && iAvant < iBody, 'dans <head>, après la feuille');
  assert.ok(!/theme-avant\.js"[^>]*\b(defer|async|type="module")/.test(html), 'ni defer, ni async, ni module');
});

const FONDS = ['bg', 'panel', 'panel-2'];
// 3D Network: the scene follows the theme with its own tokens (`--scene-*`); its rules
// (legend, labels, tools, tooltips) have their check in tests/front/network/network-palette.test.mjs.
const SCENE_SEL = /\.g(legend|label|tip|tool)\b|float-tooltip|graph-|scene-/;
const TEXTES = [...new Set([...CSS.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
  .filter((r) => !SCENE_SEL.test(r[1]))
  .flatMap((r) => [...r[2].matchAll(/(?<![\w-])color\s*:\s*var\(--([\w-]+)/g)].map((x) => x[1])))]
  .filter((k) => !['sess', 'sess-light', 'on-accent', 'new-pill-fg'].includes(k));
const SCENE = new Set();

function rapport(nom, j) {
  const lignes = [];
  for (const t of TEXTES) {
    if (!j[t] || !j[t].startsWith('#')) continue;
    if (SCENE.has(t)) continue;
    for (const f of FONDS) lignes.push([t, f, T.contrast(hex6(j[t]), hex6(j[f]))]);
  }
  for (const f of ['accent', 'warn']) lignes.push(['on-accent', f, T.contrast(hex6(j['on-accent']), hex6(j[f]))]);
  lignes.push(['new-pill-fg', 'new-pill-bg', T.contrast(hex6(j['new-pill-fg']), hex6(j['new-pill-bg']))]);
  return lignes;
}

cas('collected text tokens cover the core set', () => {
  for (const k of ['text', 'muted', 'faint', 'accent', 'tool', 'live', 'warn', 'bad']) assert.ok(TEXTES.includes(k), k);
});

for (const [nom, j] of TOUTES_PALETTES) {
  cas(`contrast >= 4.5:1 on all text, palette ${nom}`, () => {
    const bas = rapport(nom, j).filter(([, , r]) => r < 4.5).map(([t, f, r]) => `--${t} sur --${f} : ${r.toFixed(2)}`);
    assert.deepEqual(bas, []);
  });
}

// Machado, Oliveira & Fernandes (2009), full severity, on linear RGB.
const DICHROMACY = {
  protan: [[0.152286, 1.052583, -0.204868], [0.114503, 0.786281, 0.099216], [-0.003882, -0.048116, 1.051998]],
  deutan: [[0.367322, 0.860646, -0.227968], [0.280085, 0.672501, 0.047413], [-0.011820, 0.042940, 0.968881]],
};
const SERIES = ['chart-1', 'chart-2', 'chart-3', 'chart-4', 'chart-5', 'chart-6', 'chart-other'];

function seenBy(kind, hex) {
  const rgb = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return '#' + DICHROMACY[kind].map((row) => Math.max(0, Math.min(1, row.reduce((a, k, i) => a + k * rgb[i], 0))))
    .map((c) => Math.round(255 * (c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055)).toString(16).padStart(2, '0')).join('');
}

function apart(a, b) {
  const [x, y] = [T.oklab(a), T.oklab(b)];
  return 100 * Math.hypot(x[0] - y[0], x[1] - y[1], x[2] - y[2]);
}

cas('charts: every palette has its own series, told apart by color-blind readers too', () => {
  for (const pal of ['emeraude', 'forge', 'obsidienne', 'nocturne', 'editorial']) {
    for (const theme of ['sombre', 'clair']) {
      const own = jetonsDe(new RegExp(`^:root\\[data-theme="${theme}"\\]\\[data-palette="${pal}"\\]$`));
      assert.deepEqual(SERIES.filter((k) => !(k in own)), [], `${pal} ${theme}`);
    }
  }
  for (const [nom, j] of TOUTES_PALETTES) {
    for (const k of SERIES) {
      for (const f of ['bg', 'panel']) {
        const r = T.contrast(hex6(j[k]), hex6(j[f]));
        assert.ok(r >= 3, `${nom}: --${k} on --${f} ${r.toFixed(2)} < 3`);
      }
    }
    SERIES.forEach((a, i) => SERIES.slice(i + 1).forEach((b) => {
      const [x, y] = [hex6(j[a]), hex6(j[b])];
      assert.ok(apart(x, y) >= 10, `${nom}: --${a} and --${b} look alike`);
      for (const kind of ['protan', 'deutan']) {
        assert.ok(apart(seenBy(kind, x), seenBy(kind, y)) >= 8, `${nom}: --${a} and --${b} look alike (${kind})`);
      }
    }));
  }
});

cas('charts: no series wears gold, it is the human\'s', () => {
  for (const [nom, j] of TOUTES_PALETTES) {
    for (const k of SERIES) {
      const [, a, b] = T.oklab(hex6(j[k]));
      const hue = (Math.atan2(b, a) * 180 / Math.PI + 360) % 360;
      assert.ok(Math.hypot(a, b) < 0.04 || hue < 65 || hue > 105, `${nom}: --${k} is a gold (${Math.round(hue)}°)`);
    }
  }
});

cas('dark palettes each override their ground, text, and accent tokens', () => {
  const requis = ['bg', 'panel', 'panel-2', 'line', 'text', 'muted', 'faint', 'accent', 'accent-rgb', 'accent-2', 'accent-2-rgb', 'on-accent', 'scene-fond'];
  for (const pal of ['emeraude', 'forge', 'obsidienne', 'nocturne', 'editorial']) {
    const bloc = jetonsDe(new RegExp(`^:root\\[data-theme="sombre"\\]\\[data-palette="${pal}"\\]$`));
    const manquants = requis.filter((k) => !(k in bloc));
    assert.deepEqual(manquants, [], `palette ${pal}`);
  }
});

cas('all light palettes override their surface, text, accent, and scene ground tokens', () => {
  const required = ['bg', 'panel', 'panel-2', 'line', 'text', 'muted', 'faint', 'accent', 'accent-rgb', 'accent-2', 'accent-2-rgb', 'on-accent', 'scene-fond'];
  for (const pal of ['emeraude', 'forge', 'obsidienne', 'nocturne', 'editorial']) {
    const block = jetonsDe(new RegExp(`^:root\\[data-theme="clair"\\]\\[data-palette="${pal}"\\]$`));
    const missing = required.filter((k) => !(k in block));
    assert.deepEqual(missing, [], `light palette ${pal}`);
  }
});

cas('both themes (dark / light) define the same text and ground tokens', () => {
  const clairSeul = jetonsDe(/^\[data-theme="clair"\]$/);
  const manquants = [...TEXTES, ...FONDS, 'line', 'on-accent', 'new-pill-bg', 'new-pill-fg', 'new-pill-border', 'new-pill-shadow',
    'work-diamond', 'work-diamond-edge', 'work-diamond-shadow', 'accent-rgb', 'bad-rgb', 'warn-rgb', 'live-rgb', 'shadow-rgb']
    .filter((k) => !SCENE.has(k) && !(k in clairSeul));
  assert.deepEqual(manquants, []);
});

cas('inverted new pill and faceted silver activity diamond tokens hold across all palettes', () => {
  for (const [nom, j] of TOUTES_PALETTES) {
    const ratio = T.contrast(hex6(j['new-pill-fg']), hex6(j['new-pill-bg']));
    assert.ok(ratio >= 7.0, `${nom}: --new-pill-fg on --new-pill-bg contrast ${ratio.toFixed(2)} < 7.0 (WCAG AAA)`);
    assert.match(j['work-diamond'], /^linear-gradient\(/, `${nom}: --work-diamond must be a two-tone faceted gradient`);
    assert.ok(j['work-diamond-edge'] && j['work-diamond-edge'].startsWith('#'), `${nom}: --work-diamond-edge hex color`);
    assert.match(j['work-diamond-shadow'], /^drop-shadow\(/, `${nom}: --work-diamond-shadow drop-shadow filter`);
  }
  assert.ok(!/\.nouveau[^{]*\{[^}]*--or-jonc/.test(CSS), 'no glossy metallic gradient on .nouveau pills');
  assert.ok(!/\.nouveau[^{]*\{[^}]*--ed-bead-shadow/.test(CSS), 'no specular bead shadow on .nouveau pills');
});

cas('tints-pure: grounds for each theme match odea.css', () => {
  assert.deepEqual(T.DARK_BACKGROUNDS, FONDS.map((f) => hex6(SOMBRE[f])));
  assert.deepEqual(T.LIGHT_BACKGROUNDS, FONDS.map((f) => hex6(CLAIR[f])));
  assert.deepEqual(T.BACKGROUNDS, T.DARK_BACKGROUNDS);
});

cas('light tints: >= 4.5:1 on light grounds, all slots, twelve hues', () => {
  for (let slot = 0; slot < T.SLOT_COLORS.length; slot += 1) {
    const cols = T.shades(T.SLOT_COLORS[slot], 12, T.LIGHT_BACKGROUNDS);
    assert.equal(new Set(cols).size, 12, `case ${slot} : nuances distinctes`);
    for (const c of cols) {
      for (const f of T.LIGHT_BACKGROUNDS) assert.ok(T.contrast(c, f) >= 4.5 - 1e-9, `case ${slot} ${c} sur ${f}`);
      assert.ok(T.contrast(c, hex6(CLAIR.text)) >= 1.5, `${c} se confond avec le texte`);
    }
    const t = T.createTints((i) => `repli${i}`, T.LIGHT_BACKGROUNDS);
    t.poser({ slots: { r: slot }, takeovers: {} });
    const c = t.color('s0', 'r');
    assert.ok(Math.abs(T.tintOk(c) - T.tintOk(T.SLOT_COLORS[slot])) < 8, `case ${slot} : même famille`);
  }
});

// All slots: in light mode, the lightness range that holds 4.5:1 is narrow; the 3rd
// and 4th shades of a slot squeeze there around 0.038 (the former palette already fell
// to 0.039 on green). Perception threshold: ~0.02.
cas('light tints: first four shades of a repository remain distinguishable', () => {
  for (let slot = 0; slot < T.SLOT_COLORS.length; slot += 1) {
    const cols = T.shades(T.SLOT_COLORS[slot], 4, T.LIGHT_BACKGROUNDS);
    for (let i = 0; i < cols.length; i += 1) for (let k = i + 1; k < cols.length; k += 1) assert.ok(T.gap(cols[i], cols[k]) >= 0.035, `case ${slot} : ${cols[i]} / ${cols[k]}`);
  }
});

cas('tints: dark theme unchanged (same result with or without explicit grounds)', () => {
  const a = T.createTints((i) => `r${i}`); const b = T.createTints((i) => `r${i}`, T.DARK_BACKGROUNDS);
  a.poser({ slots: { x: 5, y: 0 } }); b.poser({ slots: { x: 5, y: 0 } });
  for (const c of ['1', '2', '3']) { assert.equal(a.color(c, 'x'), b.color(c, 'x')); assert.equal(a.color('y' + c, 'y'), b.color('y' + c, 'y')); }
});

cas('fallback for sessions without repository: adjusted to theme, >= 4.5:1 in both', () => {
  for (const fonds of [T.DARK_BACKGROUNDS, T.LIGHT_BACKGROUNDS]) {
    for (let i = 0; i < 20; i += 1) {
      const c = T.sessionFold(i, fonds);
      assert.match(c, /^#[0-9a-f]{6}$/);
      for (const f of fonds) assert.ok(T.contrast(c, f) >= 4.5 - 1e-9, `repli ${i} ${c} sur ${f}`);
    }
  }
  assert.equal(T.sessionFold(0, T.DARK_BACKGROUNDS), '#7dd0f5', 'le sombre garde la palette d’avant');
});

cas('Mermaid in light mode: node and note text >= 4.5:1', () => {
  const v = P.mermaidVariables(CLAIR, true);
  assert.equal(v.darkMode, false);
  const tv = v.themeVariables;
  for (const [txt, fond] of [['primaryTextColor', 'primary'], ['secondaryTextColor', 'secondary'], ['noteTextColor', 'noteBkgColor'],
    ['actorTextColor', 'actorBkg'], ['taskTextColor', 'taskBkgColor'], ['textColor', 'background'], ['labelTextColor', 'labelBoxBkg']]) {
    assert.ok(T.contrast(hex6(tv[txt]), hex6(tv[fond])) >= 4.5, `${txt} sur ${fond}`);
  }
  assert.equal(tv.background, CLAIR.bg);
});

function rgba(v) {
  const s = v.trim();
  if (s.startsWith('#')) { const h = hex6(s).slice(1); return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)).concat(1); }
  const m = s.match(/^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)\s*(?:,\s*([\d.]+)\s*)?\)$/);
  assert.ok(m, `couleur illisible : ${v}`);
  return [+m[1], +m[2], +m[3], m[4] == null ? 1 : +m[4]];
}
const versHex = (c) => '#' + c.slice(0, 3).map((x) => Math.round(x).toString(16).padStart(2, '0')).join('');
function compose(fond, ...voiles) {
  let c = rgba(fond).slice(0, 3);
  for (const v of voiles) { const [r, g, b, a] = rgba(v); c = [c[0] * (1 - a) + r * a, c[1] * (1 - a) + g * a, c[2] * (1 - a) + b * a]; }
  return versHex(c);
}
const VUE_PAIRES = [
  ['view-name-text', 'view-name-bg'],
  ['view-name-rest-text', 'view-ground'],
  ['view-name-rest-text', 'view-project-name-bg'],
  ['view-discussion-name-text', 'view-discussion-name-bg'],
  ['view-human-name-text', 'view-name-bg'],
  ['view-message-text', 'view-ground'],
  ['view-message-human-text', 'view-ground'],
  ['view-name-rest-text', 'view-hour-bg'],
  ['text', 'view-hour-bg'],
  ['view-name-text', 'view-ground'],
  ['view-name-text', 'partition-alone'],
  ['view-name-rest-text', 'partition-alone'],
  ['view-message-human-text', 'partition-alone'],
];
for (const [nom, j] of [['sombre', SOMBRE], ['clair', CLAIR]]) {
  cas(`view tokens ${nom}: text >= 4.5:1 on its own box and on the ground`, () => {
    const bas = VUE_PAIRES.map(([t, f]) => [t, f, T.contrast(hex6(j[t]), compose(j['view-ground'], j[f]))])
      .filter(([, , r]) => r < 4.5).map(([t, f, r]) => `--${t} sur --${f} : ${r.toFixed(2)}`);
    assert.deepEqual(bas, []);
  });
}

for (const [nom, j] of [['sombre', SOMBRE], ['clair', CLAIR]]) {
  cas(`Partition marks ${nom}: gold and bridges >= 3:1 on the ground, with or without a human around`, () => {
    for (const mark of ['partition-gold', 'partition-bridge']) {
      for (const ground of [j['view-ground'], compose(j['view-ground'], j['partition-alone'])]) {
        assert.ok(T.contrast(hex6(j[mark]), hex6(ground)) >= 3, `--${mark}`);
      }
    }
  });
}

function fondsHalo(j) {
  return {
    // the aurora behind the page, its three halos stacked at their strongest (upper bound)
    aurore: compose(j.bg, j['aurore-1'], j['aurore-2'], j['aurore-3']),
    bulle: compose(j.panel, j['bubble-1'], j['bubble-2']),
    barre: compose(j.panel, j['glass-reflection']),
  };
}
const FONDS_HALO = ['aurore', 'bulle', 'barre'];
const HALO = readFileSync(STATIC + 'css/halo.css', 'utf8');

const regles = (txt) => [...txt.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g)]
  .map((r) => ({ sel: r[1].trim(), corps: r[2] }));
function couches(v) {
  const out = []; let prof = 0; let cur = '';
  for (const ch of v) {
    if (ch === '(') prof += 1; else if (ch === ')') prof -= 1;
    if (ch === ',' && prof === 0) { out.push(cur.trim()); cur = ''; } else cur += ch;
  }
  out.push(cur.trim());
  return out;
}

cas('Geist: font files in web/fonts, declared in @font-face, served by Go server', () => {
  const staticGo = readFileSync(STATIC + '../server/internal/adapters/httpapi/static.go', 'utf8');
  assert.ok(staticGo.includes('"/static/fonts/"'), '/static/fonts/ served by static.go');
  for (const [famille, fichier] of [['Geist', 'Geist-VF.woff2'], ['Geist Mono', 'GeistMono-VF.woff2']]) {
    assert.ok(readFileSync(STATIC + 'fonts/' + fichier).length > 10000, fichier);
    const re = new RegExp(`@font-face\\s*\\{[^}]*font-family:\\s*'${famille}'[^}]*url\\('/static/fonts/${fichier}'\\)\\s*format\\('woff2'\\)`);
    assert.ok(re.test(CSS), `@font-face ${famille}`);
  }
  const licence = readFileSync(STATIC + 'fonts/OFL-Geist.txt', 'utf8');
  assert.ok(licence.includes('Geist') && licence.includes('SIL OPEN FONT LICENSE Version 1.1'), 'licence OFL de Geist');
  for (const [style, fichier] of [['normal', 'Fraunces.ttf'], ['italic', 'Fraunces-Italic.ttf']]) {
    assert.ok(readFileSync(STATIC + 'fonts/' + fichier).length > 10000, fichier);
    const re = new RegExp(`@font-face\\s*\\{[^}]*font-family:\\s*'Fraunces'[^}]*font-style:\\s*${style}[^}]*url\\('/static/fonts/${fichier}'\\)\\s*format\\('truetype'\\)`);
    assert.ok(re.test(CSS), `@font-face Fraunces ${style}`);
  }
  const licenceF = readFileSync(STATIC + 'fonts/OFL-Fraunces.txt', 'utf8');
  assert.ok(licenceF.includes('Fraunces') && licenceF.includes('SIL OPEN FONT LICENSE Version 1.1'), 'licence OFL de Fraunces');
  assert.ok(!/@import|url\(\s*['"]?(https?:)?\/\//i.test(CSS), 'aucune ressource distante');
});

cas('Geist first in font families, IBM Plex as fallback', () => {
  assert.match(SOMBRE.sans, /^'Geist',\s*'IBM Plex Sans'/);
  assert.match(SOMBRE.mono, /^'Geist Mono',\s*'IBM Plex Mono'/);
});

for (const [nom, j] of TOUTES_PALETTES) {
  cas(`skin ${nom}: all text >= 4.5:1 on aurora, user bubble, and bars`, () => {
    const f = fondsHalo(j);
    const bas = [];
    for (const t of TEXTES) {
      if (!j[t] || !j[t].startsWith('#')) continue;
      for (const k of FONDS_HALO) { const r = T.contrast(hex6(j[t]), f[k]); if (r < 4.5) bas.push(`--${t} sur ${k} : ${r.toFixed(2)}`); }
    }
    assert.deepEqual(bas, []);
  });
  cas(`skin ${nom}: button text >= 4.5:1 on every gradient stop`, () => {
    for (const k of ['grad-1', 'grad-2', 'grad-3', 'accent-2']) {
      const r = T.contrast(hex6(j['on-accent']), hex6(j[k]));
      assert.ok(r >= 4.5, `--on-accent sur --${k} : ${r.toFixed(2)}`);
    }
  });
  cas(`skin ${nom}: gradient title >= 4.5:1 on page and aurora`, () => {
    const f = fondsHalo(j);
    for (const k of ['title-2', 'title-3']) {
      for (const fond of [hex6(j.bg), f.aurore]) {
        const r = T.contrast(hex6(j[k]), fond);
        assert.ok(r >= 4.5, `--${k} sur ${fond} : ${r.toFixed(2)}`);
      }
    }
  });
}

cas('repository names (3D scene): >= 4.5:1 on all three grounds across all dark and light palettes', () => {
  for (const [nom, j] of TOUTES_PALETTES) {
    const fonds = FONDS.map((f) => hex6(j[f]));
    for (let i = 0; i < T.SLOT_COLORS.length; i += 1) {
      for (const f of fonds) {
        const r = T.contrast(hex6(j[`scene-depot-${i}`]), f);
        assert.ok(r >= 4.5, `${nom} --scene-depot-${i} sur ${f} : ${r.toFixed(2)}`);
      }
    }
  }
});

function sceneTokensOf(motifSel) {
  const out = {};
  for (const [k, v] of Object.entries(jetonsDe(motifSel))) {
    if (k.startsWith('scene-')) out[k.slice(6)] = v;
  }
  return out;
}

const SCENE_DARK = sceneTokensOf(/^:root$/);
const SCENE_LIGHT = sceneTokensOf(/^\[data-theme="clair"\]$/);
const SCENE_ED_DARK = sceneTokensOf(/^:root\[data-theme="sombre"\]\[data-palette="editorial"\]$/);
const SCENE_ED_LIGHT = sceneTokensOf(/^:root\[data-theme="clair"\]\[data-palette="editorial"\]$/);

cas('3D scene tokens: dark, light, Editorial dark and light share the same --scene-* keys matching SCENE_FOLD', () => {
  const darkKeys = Object.keys(SCENE_DARK).sort();
  assert.ok(darkKeys.length >= 30, `${darkKeys.length} dark scene tokens`);
  assert.deepEqual(Object.keys(SCENE_LIGHT).sort(), darkKeys);
  assert.deepEqual(Object.keys(SCENE_ED_DARK).sort(), darkKeys);
  assert.deepEqual(Object.keys(SCENE_ED_LIGHT).sort(), darkKeys);
  assert.deepEqual(Object.keys(NP.SCENE_FOLD).sort(), darkKeys);
  for (const [k, v] of Object.entries(NP.SCENE_FOLD)) {
    assert.equal(v.toLowerCase(), SCENE_DARK[k].toLowerCase(), `--scene-${k}`);
  }
  assert.deepEqual(T.SLOT_COLORS.map((_, i) => SCENE_DARK[`depot-${i}`].toLowerCase()), T.SLOT_COLORS);
  const EDITORIAL_DARK_GROUNDS = ['#0d0e10', '#15171b', '#20242a'];
  assert.deepEqual(T.SLOT_COLORS.map((_, i) => SCENE_ED_DARK[`depot-${i}`].toLowerCase()),
    T.SLOT_COLORS.map((c) => T.shades(c, 1, EDITORIAL_DARK_GROUNDS)[0]));
  assert.deepEqual(T.SLOT_COLORS_LIGHT.map((_, i) => SCENE_LIGHT[`depot-${i}`].toLowerCase()), T.SLOT_COLORS_LIGHT);
  assert.deepEqual(T.SLOT_COLORS_LIGHT.map((_, i) => SCENE_ED_LIGHT[`depot-${i}`].toLowerCase()), T.SLOT_COLORS_LIGHT);
});

cas('3D scene glow and blend: additive bloom in dark, normal with 0 glow in light', () => {
  for (const [label, dark, light] of [['halo', SCENE_DARK, SCENE_LIGHT], ['editorial', SCENE_ED_DARK, SCENE_ED_LIGHT]]) {
    assert.equal(dark.lueur.split(/\s+/).map(Number).filter(Number.isFinite).length, 3, `${label} dark lueur`);
    assert.equal(Number(light.lueur), 0, `${label} light lueur`);
    assert.equal(dark.melange, 'additif', `${label} dark melange`);
    assert.equal(light.melange, 'normal', `${label} light melange`);
  }
  assert.equal(SCENE_ED_DARK.fond.toLowerCase(), '#0d0e10');
  assert.equal(SCENE_ED_LIGHT.fond.toLowerCase(), '#f4f1ea');
  assert.equal(SCENE_ED_DARK['fil-actif'].toLowerCase(), '#b9b6ff');
  assert.equal(SCENE_ED_LIGHT['fil-actif'].toLowerCase(), '#4a45c4');
});

cas('3D scene Editorial repository palette: 20 distinct tones, >= 4.5:1 contrast, never human gold/bronze', () => {
  const darkGrounds = ['#0d0e10', '#15171b', '#20242a'];
  const lightGrounds = ['#f4f1ea', '#fbf9f4'];
  for (const [name, tokens, grounds, human1, human2] of [
    ['editorial-dark', SCENE_ED_DARK, darkGrounds, '#f3d48a', '#e0a93f'],
    ['editorial-light', SCENE_ED_LIGHT, lightGrounds, '#8f6f33', '#8f6f33'],
  ]) {
    assert.equal(tokens['humain-1'].toLowerCase(), human1, `${name} human ring`);
    assert.equal(tokens['humain-2'].toLowerCase(), human2, `${name} human links`);
    assert.equal(tokens['invite-1'].toLowerCase(), human1, `${name} guest human ring`);
    assert.equal(tokens['invite-2'].toLowerCase(), human2, `${name} guest human links`);
    const repos = (name.endsWith('light') ? T.SLOT_COLORS_LIGHT : T.SLOT_COLORS).map((_, i) => tokens[`depot-${i}`].toLowerCase());
    assert.equal(new Set(repos).size, 20, `${name} distinct repo colors: ${new Set(repos).size}`);
    for (const [i, col] of repos.entries()) {
      assert.notEqual(col, human1, `${name} depot-${i} must not collide with human gold/bronze`);
      assert.notEqual(col, human2, `${name} depot-${i} must not collide with human gold/bronze`);
      for (const bg of grounds) {
        const r = T.contrast(col, bg);
        assert.ok(r >= 4.5, `${name} --scene-depot-${i} (${col}) on ${bg}: ${r.toFixed(2)}`);
      }
    }
    assert.notEqual(tokens.equipe.toLowerCase(), human1, `${name} team ring must not use human gold/bronze`);
    assert.notEqual(tokens['fil-actif'].toLowerCase(), human1, `${name} active thread/org must not use human gold/bronze`);
  }
});

const { viewFinish } = await import(STATIC + 'js/network/network-view-finish-pure.ts');

cas('3D view finish: each palette but Editorial has its own, and repaints neither gold nor white', () => {
  for (const theme of ['sombre', 'clair']) {
    const finishOf = (palette) => {
      const own = jetonsDe(new RegExp(`^:root\\[data-theme="${theme}"\\]\\[data-palette="${palette}"\\]$`));
      for (const name of Object.keys(own).filter((k) => k.startsWith('view-'))) {
        assert.ok(!/human|gold|message|white/.test(name), `${palette} ${name}`);
      }
      return JSON.stringify(viewFinish((name) => own[name.slice(2)] || '', theme === 'clair'));
    };
    const plain = JSON.stringify(viewFinish(() => '', theme === 'clair'));
    const seen = ['sideral', 'emeraude', 'forge', 'obsidienne', 'nocturne'].map(finishOf);
    assert.equal(new Set(seen).size, seen.length, theme);
    assert.ok(!seen.includes(plain), theme);
    assert.equal(finishOf('editorial'), plain, theme);
  }
});

const { towerPaper, PLAIN_SKIN, TOWER_PAPER } = await import(STATIC + 'js/network/network-palette-pure.ts');

const { circuitTowers } = await import(STATIC + 'js/network/network-circuit-towers.ts');

function towerFragment() {
  let fragment = '';
  const Bare = class { constructor() { this.attributes = {}; } setAttribute() {} setIndex() {} };
  const T = { InstancedBufferGeometry: Bare, Float32BufferAttribute: Bare, Color: Bare,
    InstancedBufferAttribute: class { setUsage() {} },
    ShaderMaterial: class { constructor(options) { fragment = options.fragmentShader; } }, Mesh: Bare };
  const tower = { x: 0, z: 0, r: 1, h: 1, level: 'basic', color: { r: 0, g: 0, b: 0 }, band: -10, way: 0, white: 0, flash: 0 };
  circuitTowers(T, [tower], { glass: false, light: false, paper: '#03050b' });
  return fragment;
}

cas('3D towers keep today\'s body in every palette: a finish only weighs the roof and foot lines', () => {
  assert.deepEqual(Object.keys(PLAIN_SKIN).sort(), ['towerEdgeMix', 'towerLine']);
  assert.deepEqual(TOWER_PAPER, { dark: '#03050b', light: '#f4f5fb' });
  for (const [nom, j] of TOUTES_PALETTES) {
    const keys = Object.keys(j).filter((k) => k.startsWith('view-tower-'));
    assert.deepEqual(keys.filter((k) => !['view-tower-edge-mix', 'view-tower-line'].includes(k)), [], nom);
    assert.equal(towerPaper(j['scene-fond'], false, false), TOWER_PAPER.dark, nom);
    assert.equal(towerPaper(j['scene-fond'], true, false), TOWER_PAPER.light, nom);
  }
  assert.equal(towerPaper('#f3e3d2', true, true), '#f3e3d2');
  const uses = towerFragment().split('\n').filter((line) => /uEdgeMix|uLine/.test(line) && !line.startsWith('uniform'));
  assert.ok(uses.length > 0);
  for (const line of uses) assert.match(line, /(rim|foot).*uLine|uLine.*(rim|foot)|uEdgeMix\*max\(rim,foot\)/, line);
});

cas('3D project grounds: drawn solid in light Emerald only, and there they keep the hue of their project', () => {
  const solid = TOUTES_PALETTES.filter(([, j]) => Number(j['view-ground-solid']) === 1);
  assert.equal(solid.length, 1, solid.map(([nom]) => nom).join());
  const [[nom, j]] = solid;
  assert.equal(j, EMERAUDE_CLAIR, nom);
  const fill = 0.055 * Number(j['view-ground-fill']);
  for (const project of [...T.SLOT_COLORS, ...T.SLOT_COLORS_LIGHT]) {
    for (const share of [fill, 0.75]) {
      const drawn = T.groundShade(project, hex6(j['scene-fond']), share);
      const gap = Math.abs(((T.tintOk(drawn) - T.tintOk(project) + 540) % 360) - 180);
      assert.ok(gap <= 15, `${project} at ${share}: ${drawn} is ${gap.toFixed(0)} degrees away`);
    }
  }
});

cas('no project wears gold, which is the human\'s, and no two projects look alike, in any palette', () => {
  for (const [name, tokens] of TOUTES_PALETTES) {
    const repos = T.SLOT_COLORS.map((_, i) => hex6(tokens[`scene-depot-${i}`]));
    for (const [i, col] of repos.entries()) {
      assert.ok(!T.nearGold(col), `${name} --scene-depot-${i} ${col} is near gold`);
      for (const other of repos.slice(0, i)) assert.ok(T.gap(col, other) > 0.035, `${name}: ${col} looks like ${other}`);
    }
    assert.ok(!T.nearGold(hex6(tokens['scene-fil-actif'])), `${name}: the tracks between two projects are gold`);
    for (const k of [1, 2]) assert.ok(T.nearGold(hex6(tokens[`scene-humain-${k}`])), `${name} --scene-humain-${k} is not gold`);
  }
});

cas('3D scene JS keeps no hardcoded hex literal outside network-palette-pure.ts', () => {
  const dir = path.join(STATIC, 'js', 'network');
  const found = [];
  for (const file of readdirSync(dir).filter((f) => /\.(?:js|ts)$/.test(f) && !/^network-palette-pure\./.test(f)).sort()) {
    const src = readFileSync(path.join(dir, file), 'utf8').replace(/\/\/.*$|\/\*[\s\S]*?\*\//gm, '');
    for (const m of src.matchAll(/['"]#[0-9a-fA-F]{6}['"]/g)) {
      if (m[0].slice(1, -1).toLowerCase() !== '#ffffff') found.push(`${file}: ${m[0]}`);
    }
  }
  assert.deepEqual(found, []);
});

cas('--wakeup: defined in all twelve palettes, cold cyan, >= 4.5:1 on the three grounds', () => {
  const hueOf = (v) => {
    const h = hex6(v).slice(1);
    const [r, g2, b] = [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16) / 255);
    const max = Math.max(r, g2, b);
    const d = max - Math.min(r, g2, b);
    if (d === 0) return 0;
    const q = max === r ? ((g2 - b) / d) % 6 : max === g2 ? (b - r) / d + 2 : (r - g2) / d + 4;
    return ((q * 60) + 360) % 360;
  };
  for (const [nom, j] of TOUTES_PALETTES) {
    assert.ok(j.wakeup, `${nom}: --wakeup is defined`);
    assert.match(j.wakeup, /^#[0-9a-f]{6}$/i, `${nom}: --wakeup is a hex color`);
    for (const f of FONDS) {
      const r = T.contrast(hex6(j.wakeup), hex6(j[f]));
      assert.ok(r >= 4.5, `${nom}: --wakeup on --${f}: ${r.toFixed(2)} < 4.5`);
    }
    const h = hueOf(j.wakeup);
    assert.ok(h >= 170 && h <= 250, `${nom}: --wakeup stays cold cyan (${Math.round(h)}°), never human gold`);
  }
});

cas('text on opaque background: no backdrop-filter, text surfaces end on an opaque token', () => {
  assert.ok(HALO.length > 0, 'section du lot 3 introuvable');
  assert.ok(!/backdrop-filter/.test(CSS), 'le verre est un décor : pas de surface transparente sous du texte');
  const OPAQUES = /^var\(--(bg|panel|panel-2)\)$/;
  const SURFACES = ['.top', '.top .nav', '.msg-body', '.msg.mine .msg-body', '.cmp-text', '.card', '.pt-fil', '.menu-pop', '.thread-col .composer'];
  for (const { sel, corps } of regles(HALO)) {
    const s = sel.split(',').map((x) => x.trim()).filter((x) => SURFACES.includes(x.replace(/^\[data-theme="clair"\]\s+/, '')));
    if (!s.length) continue;
    for (const [, v] of corps.matchAll(/(?<![\w-])background\s*:\s*([^;]+)/g)) {
      const c = couches(v);
      assert.match(c[c.length - 1], OPAQUES, `${sel} : dernière couche « ${c[c.length - 1]} »`);
    }
  }
});

cas('mobile: bottom tabs under the thumb — fixed, safe area, 44px targets', () => {
  const mob = [...HALO.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/@media\s*\(max-width:\s*640px\)\s*\{((?:[^{}]*\{[^{}]*\})*)[^{}]*\}/g)].map((m) => m[1]).join('\n');
  const r = regles(mob);
  const decl = (sel, prop) => r.filter((x) => x.sel.split(',').map((s) => s.trim()).includes(sel))
    .map((x) => (x.corps.match(new RegExp(`(?<![\\w-])${prop}\\s*:\\s*([^;]+)`)) || [])[1]).filter(Boolean).pop();
  assert.equal(decl('.top .nav', 'position'), 'fixed');
  assert.match(decl('.top .nav', 'bottom') || '', /env\(safe-area-inset-bottom\)/);
  assert.ok(parseFloat(decl('.top .nav .tab', 'min-height')) >= 44, 'cible de 44 px');
  assert.match(decl('#app', 'padding-bottom') || '', /env\(safe-area-inset-bottom\)/, 'la page s’arrête au-dessus de la barre');
});

// GH #3: opacity < 1 on text lowers contrast (--muted × 0.6 fails every palette);
// forbidden on Machines text except disabled controls and listed non-text decorations.
cas('Machines screen: no opacity below 1 on text (#view-postes, .inv-, .dp-)', () => {
  const SCOPE = /#view-postes|\.inv-|\.dp-/;
  const ALLOWED = /:disabled|\[aria-disabled/;
  const NO_TEXT = ['::before', '::after', '.mc-ic'];
  const offenders = [];
  for (const { sel, corps } of regles(CSS)) {
    if (!SCOPE.test(sel)) continue;
    for (const [, v] of corps.matchAll(/(?<![\w-])opacity\s*:\s*([\d.]+)/g)) {
      if (Number(v) >= 1) continue;
      const parts = sel.split(',').map((x) => x.trim()).filter((x) => SCOPE.test(x)
        && !ALLOWED.test(x) && !NO_TEXT.some((d) => x.endsWith(d)));
      if (parts.length) offenders.push(`${parts.join(', ')} { opacity: ${v} }`);
    }
  }
  assert.deepEqual(offenders, [], 'text keeps full opacity: use color: var(--muted) and a non-colour cue');
});

cas('every session list stacks on a phone, so no "⋯" falls outside the screen', () => {
  const out = [];
  const stack = [];
  let buf = '';
  for (const ch of readFileSync(path.join(STATIC, 'css/sessions.css'), 'utf8')) {
    if (ch === '{') { stack.push(buf.trim()); buf = ''; }
    else if (ch === '}') {
      const selector = stack.pop();
      if (selector) out.push({ selector, body: buf, context: stack.join(' ') });
      buf = '';
    } else buf += ch;
  }
  const phone = (b) => /max-width:\s*640px/.test(b.context);
  const selectors = (b) => b.selector.split(',').map((x) => x.replace(/\s+/g, ' ').trim());
  const blocks = out.filter((b) => b.selector.includes('.ss-l') && /grid-template-columns/.test(b.body));
  const desktop = blocks.filter((b) => !phone(b));
  const stacked = new Set(blocks.filter(phone).flatMap(selectors));
  assert.ok(desktop.length >= 1, 'the desktop list of ended sessions');
  for (const b of desktop) {
    for (const sel of selectors(b)) {
      assert.ok(stacked.has(sel), `${sel} keeps its desktop columns on a phone`);
    }
  }
});

cas('the copy button of a strip stays in its action row, never over the close button', () => {
  assert.match(CSS_SOURCES['css/copy.css'], /\.gs-strip-act > \.copy-b \{ position: static;/);
});

cas('usage-explore.css never uses --warn gold (reserved for humans)', () => {
  const css = readFileSync(STATIC + 'css/usage-explore.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.equal(/var\(--warn/.test(css), false, 'gold (--warn) is reserved for humans, never usage-explore.css');
});

cas('usage-explore.css keeps touch-action: none on the draggable rhythm bar track', () => {
  const css = readFileSync(STATIC + 'css/usage-explore.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.match(css, /\.ue-bars-track\s*\{[^}]*touch-action\s*:\s*none\s*;/s);
});

cas('usage-explore.css collapses exploration and session grids to single-column on mobile', () => {
  const css = readFileSync(STATIC + 'css/usage-explore.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  const mobile = /@media\s*\(max-width:\s*980px\)\s*\{([\s\S]*?\n\})/.exec(css);
  assert.ok(mobile, 'max-width: 980px media block missing in usage-explore.css');
  assert.match(mobile[1], /\.ue-explore-grid\s*\{[^}]*grid-template-columns\s*:\s*1fr\s*;/);
  assert.match(mobile[1], /\.ue-sess-main\s*\{[^}]*grid-template-columns\s*:\s*1fr\s*;/);
});

cas('thread-shell.css lifts max-width on wide Markdown blocks while keeping 76ch prose width', () => {
  const css = readFileSync(STATIC + 'css/thread-shell.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  assert.match(
    css,
    /#thread-main\s+\.thread-stream\s+\.msg:not\(\.mine\):has\(\.mermaid-block,\s*\.table-wrap,\s*\.code-block,\s*pre,\s*\.math-block\)\s*\{[^}]*max-width:\s*none\s*;/s,
  );
  assert.match(
    css,
    /#thread-main\s+\.thread-stream\s+\.msg\.mine:has\(\.mermaid-block,\s*\.table-wrap,\s*\.code-block,\s*pre,\s*\.math-block\)\s*\{[^}]*max-width:\s*100%\s*;/s,
  );
  assert.match(
    css,
    /\.msg:not\(\.mine\):has\(\.mermaid-block,\s*\.table-wrap,\s*\.code-block,\s*pre,\s*\.math-block\)\s*>\s*\.msg-body\s*>\s*:is\(p,\s*ul,\s*ol,\s*blockquote,\s*h1,\s*h2,\s*h3,\s*h4,\s*h5,\s*h6,\s*hr\)\s*\{[^}]*max-width:\s*76ch\s*;/s,
  );
  assert.doesNotMatch(css, /:has\([^{},]*\)[^{},]*>\s*:not\(/,
    'a :has() rule ending on any element restyles the whole page at every insertion');
  const slots = [...css.matchAll(/#thread-main\s+\.th-line\s+\.th-team-slot\s*\{([^}]*)\}/g)];
  const slot = slots[slots.length - 1];
  assert.ok(slot, 'team slot rule missing in thread-shell.css');
  assert.match(slot[1], /order\s*:\s*8\s*;/);
  assert.match(slot[1], /padding-left\s*:\s*48px\s*;/);
  const pill = /#thread-main\s+\.thread-head\s+\.th-line\s+\.th-team-slot\s*>\s*\.tag\s*\{([^}]*)\}/.exec(css);
  assert.ok(pill, 'team pill rule missing in thread-shell.css');
  assert.match(pill[1], /text-overflow\s*:\s*ellipsis\s*;/);
  const phone = css.lastIndexOf('@media (max-width: 640px) {');
  const nextMedia = css.indexOf('@media', phone + 1);
  assert.ok(phone >= 0 && pill.index > phone && (nextMedia < 0 || pill.index < nextMedia),
    'team pill rule must sit inside the max-width: 640px block');
});

if (process.argv.includes('--rapport')) {
  for (const [nom, j] of TOUTES_PALETTES) {
    const f = fondsHalo(j);
    console.log(`\n| ${nom}, habillage | jeton | aurore ${f.aurore} | bulle ${f.bulle} | barre ${f.barre} |\n|---|---|---|---|---|`);
    let min = Infinity;
    for (const t of TEXTES) {
      if (!j[t] || !j[t].startsWith('#')) continue;
      const rs = FONDS_HALO.map((k) => T.contrast(hex6(j[t]), f[k]));
      min = Math.min(min, ...rs);
      console.log(`| | --${t} | ${rs.map((x) => x.toFixed(2)).join(' | ')} |`);
    }
    const boutons = ['grad-1', 'grad-2', 'grad-3', 'accent-2'].map((k) => `--${k} ${T.contrast(hex6(j['on-accent']), hex6(j[k])).toFixed(2)}`);
    console.log(`texte des boutons (--on-accent) : ${boutons.join(', ')}`);
    console.log(`pire contraste ${nom}, habillage : ${min.toFixed(2)}:1`);
  }
}
if (process.argv.includes('--rapport')) {
  for (const [nom, j] of TOUTES_PALETTES) {
    const parTexte = new Map();
    for (const [t, f, r] of rapport(nom, j)) { if (!parTexte.has(t)) parTexte.set(t, {}); parTexte.get(t)[f] = r; }
    console.log(`\n| ${nom} | jeton | bg | panel | panel-2 | accent | warn |\n|---|---|---|---|---|---|---|`);
    for (const [t, rs] of parTexte) {
      const c = (f) => (rs[f] == null ? '' : rs[f].toFixed(2));
      console.log(`| | --${t} \`${t === 'on-accent' ? j['on-accent'] : j[t]}\` | ${c('bg')} | ${c('panel')} | ${c('panel-2')} | ${c('accent')} | ${c('warn')} |`);
    }
    const min = Math.min(...rapport(nom, j).map((x) => x[2]));
    console.log(`pire contraste ${nom} : ${min.toFixed(2)}:1`);
  }
}

const mediaRules = (width) => [...CSS.matchAll(/@media \(max-width: (\d+)px\) \{((?:[^{}]|\{[^{}]*\})*)\}/g)]
  .filter((m) => width <= Number(m[1])).map((m) => m[2]).join('\n');

cas('the time strip rail and buttons keep their styling at every width', () => {
  assert.match(CSS, /\.ov-rail \{ flex: 1; height: 4px;/);
  const wide = [...CSS.matchAll(/@media \(min-width: 900px\) \{((?:[^{}]|\{[^{}]*\})*)\}/g)].map((m) => m[1]).join('\n');
  for (const part of ['.ov-reading {', '.ov-rail {', '.ov-bars {', '.ov-f-cursor {', '.ov-f-end {']) {
    assert.ok(CSS.includes(part) && !wide.includes(part), `${part} is styled at every width`);
  }
});

cas('for-you-frieze.css never places a trailing color token after a comma in background shorthand (prevents IACVT)', () => {
  for (const rel of ['css/for-you-frieze.css', 'css/for-you.css']) {
    for (const [, val] of CSS_SOURCES[rel].matchAll(/(?:^|[;{\s])background\s*:\s*([^;{}]+);/g)) {
      let depth = 0;
      for (let i = 0; i < val.length; i += 1) {
        const ch = val[i];
        if (ch === '(') depth += 1;
        else if (ch === ')') depth = Math.max(0, depth - 1);
        else if (depth === 0 && ch === ',') {
          assert.doesNotMatch(val.slice(i), /^,\s*var\(--(?:panel|panel-2|bg)\b/);
        }
      }
    }
  }
});

cas('for-you-frieze.css lets a phone card take a left swipe: pan-y touch-action under 640px on the card, its scroll body and its panes', () => {
  const css = CSS_SOURCES['css/for-you-frieze.css'];
  const regle = [...css.matchAll(/@media \(max-width: 640px\) \{\s*([^{}]*)\{([^{}]*)\}\s*\}/g)].find(([, , corps]) => /touch-action\s*:\s*pan-y/.test(corps));
  assert.ok(regle, 'a max-width 640px rule sets touch-action: pan-y');
  for (const sel of ['.p2-card', '.p2-scroll-body', '.pt-oc-text', '.pt-oc-side']) {
    assert.ok(regle[1].includes(sel), `${sel} is named in the rule`);
  }
});

cas('on a phone card the text gives way before the answer block, so that "Send" stays whole', () => {
  const phoneCard = 546;
  const answerBlock = 262;
  const roomLeft = phoneCard - 91 - 52 - answerBlock;
  const frieze = CSS_SOURCES['css/for-you-frieze.css'];
  const textFloor = Number(/\.p2-card > \.p2-scroll-body \{[^}]*min-height: (\d+)px/.exec(frieze)?.[1]);
  assert.ok(textFloor > 0 && textFloor <= roomLeft, `text floor ${textFloor}px, room ${roomLeft}px`);
  assert.match(frieze, /\.p2-card > \.p2-scroll-body \{[^}]*flex: 1 1000 auto;/, 'the text shrinks long before the answer block');
  const shares = [
    /\.pt-oc-side \{ order: 2;[^}]*var\(--p2-card-h, 520px\) \* ([\d.]+)/.exec(frieze)?.[1],
    /\.pt-fr-sys \.pt-oc-side \{[^}]*var\(--p2-card-h, 520px\) \* ([\d.]+)/.exec(CSS_SOURCES['css/for-you-system.css'])?.[1],
  ];
  for (const share of shares) assert.ok(Number(share) * phoneCard >= answerBlock, `answer block capped at ${share} of the card`);
});

cas('for-you-frieze.css keeps the Remind me menu on screen under 760px', () => {
  assert.match(CSS_SOURCES['css/for-you-frieze.css'], /@media \(max-width: 760px\) \{ \.pt-p2 \.p2-card \.pt-remind-menu \{ left: 0; transform: none; \} \}/);
});

cas('sessions-board.css keeps the phone state filters within the screen, scrolling inside their own row', () => {
  assert.match(CSS_SOURCES['css/sessions-board.css'], /\.sb-states \.fb-seg \{[^}]*max-width: 100%;[^}]*overflow-x: auto;/);
});

cas('selected deck choice tinted fills keep WCAG AA contrast (>= 4.5:1) for --text across all palettes', () => {
  const blend = (fg, a, bg) => {
    const f = hex6(fg.includes(',') ? fg.split(',').map((v) => Number(v).toString(16).padStart(2, '0')).join('') : fg), b = hex6(bg);
    const ch = (i) => Math.round(parseInt(f.slice(i, i + 2), 16) * a + parseInt(b.slice(i, i + 2), 16) * (1 - a))
      .toString(16).padStart(2, '0');
    return `#${ch(1)}${ch(3)}${ch(5)}`;
  };
  const tints = [['accent', 0.26], ['live', 0.22], ['warn', 0.20], ['bad', 0.20], ['human-rgb', 0.20]];
  for (const [nom, j] of TOUTES_PALETTES) {
    for (const [tok, alpha] of tints) {
      for (const base of ['panel', 'bg']) {
        const bg = blend(j[tok], alpha, j[base]);
        const r = T.contrast(hex6(j.text), bg);
        assert.ok(r >= 4.5, `${nom}: --text on ${tok}@${alpha}/${base} = ${r.toFixed(2)}:1 (< 4.5:1)`);
      }
    }
  }
});

cas('Circuit crew overlay tokens: defined across all twelve palettes, never gold, WCAG AA >= 4.5:1 on labels', () => {
  const crewTokens = ['view-crew-stroke', 'view-crew-ring', 'view-crew-line', 'view-crew-badge-bg', 'view-crew-badge-text', 'view-crew-seat-bg', 'view-crew-seat-text'];
  for (const [nom, j] of TOUTES_PALETTES) {
    for (const tok of crewTokens) {
      assert.match(j[tok] || '', /^#[0-9a-f]{6}$/i, `${nom}: --${tok} must be a 6-digit hex token`);
      assert.ok(!T.nearGold(hex6(j[tok])), `${nom}: --${tok} (${j[tok]}) must never use human gold`);
    }
    const badgeRatio = T.contrast(hex6(j['view-crew-badge-text']), hex6(j['view-crew-badge-bg']));
    assert.ok(badgeRatio >= 4.5, `${nom}: --view-crew-badge-text on --view-crew-badge-bg = ${badgeRatio.toFixed(2)}:1 (< 4.5:1)`);
    const seatRatio = T.contrast(hex6(j['view-crew-seat-text']), hex6(j['view-crew-seat-bg']));
    assert.ok(seatRatio >= 4.5, `${nom}: --view-crew-seat-text on --view-crew-seat-bg = ${seatRatio.toFixed(2)}:1 (< 4.5:1)`);
    for (const mark of ['view-crew-stroke', 'view-crew-ring']) {
      const ratio = T.contrast(hex6(j[mark]), hex6(j['scene-fond']));
      assert.ok(ratio >= 3.0, `${nom}: --${mark} on --scene-fond = ${ratio.toFixed(2)}:1 (< 3.0:1)`);
    }
  }
});

console.log(`${n - echecs}/${n} cas verts`);
if (echecs) throw new Error(`${echecs} failure(s)`);
