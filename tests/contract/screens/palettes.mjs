import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { show } from './nav.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const THEMES = [['sombre', 'Sombre', 'dark'], ['clair', 'Clair', 'light']];
const PALETTES = { sideral: 'Sid\u00e9ral', emeraude: '\u00c9meraude', forge: 'Forge',
  obsidienne: 'Obsidienne', nocturne: 'Nocturne' };
const LEVELS = { marked: 'marqu\u00e9', strong: 'tr\u00e8s marqu\u00e9' };
const STRONG = fs.readFileSync(new URL('./palettes-strong.css', import.meta.url), 'utf8');

const out = path.join(process.env.SCREENS_OUT, 'palettes');
const base = JSON.parse(fs.readFileSync(path.join(process.env.SCREENS_STATE, 'base.json'), 'utf8'));
const file = (theme, view, shot) => path.join(out, `${theme}-${view}-${shot}.png`);
fs.mkdirSync(out, { recursive: true });

const browser = await chromium.launch({
  executablePath: process.env.SCREENS_CHROME || '/usr/bin/google-chrome',
  args: ['--no-sandbox', '--enable-unsafe-swiftshader'],
});

async function signIn() {
  const context = await browser.newContext({ baseURL: process.env.SCREENS_URL });
  const page = await context.newPage();
  await page.goto('/');
  await page.fill('#lock-code', base.password);
  await page.click('#lock-go');
  await page.waitForSelector('#app:not([hidden])', { timeout: 20000 });
  const state = await context.storageState();
  await context.close();
  return state;
}

async function open(storageState, theme, scheme, palette, level, viewport, scale) {
  const context = await browser.newContext({ baseURL: process.env.SCREENS_URL, storageState, locale: 'fr-FR',
    viewport, deviceScaleFactor: scale, colorScheme: scheme, reducedMotion: 'reduce', serviceWorkers: 'block' });
  await context.addInitScript(([t, p]) => {
    localStorage.setItem('odea.theme', t);
    localStorage.setItem('odea.palette', p);
    localStorage.setItem('odea.lang', 'fr');
  }, [theme, palette]);
  if (level === 'strong') {
    await context.route('**/network-view-tokens.css*', async (route) => {
      const answer = await route.fetch();
      await route.fulfill({ response: answer, body: `${await answer.text()}\n${STRONG}` });
    });
  }
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push(String(e.stack || e)));
  await show(page, async (route) => {
    await page.goto(route);
    await page.waitForSelector('#app:not([hidden])', { timeout: 20000 });
  }, 'reseau');
  await page.locator('#view-reseau canvas').first().waitFor({ timeout: 20000 });
  await page.waitForTimeout(6000);
  return { context, page, errors };
}

async function frame() {
  const { graph } = await import('/static/js/network/network-graph.ts');
  const islands = (graph.iles || []).filter((o) => o.il && !o.perimeter).map((o) => o.il);
  const island = islands.find((il) => il.repo === 'demo-gamma') || islands[0];
  const box = document.querySelector('#view-reseau canvas').getBoundingClientRect();
  const at = (x, y, z) => graph.G.graph2ScreenCoords(x, y, z);
  const ring = [[1, 0], [-1, 0], [0, 1], [0, -1]].map(([x, z]) => at(island.x + x * island.R * 1.2, 0, island.z + z * island.R * 1.2));
  const middle = at(island.x, 0, island.z);
  const wide = Math.max(...ring.map((p) => p.x)) - Math.min(...ring.map((p) => p.x));
  const width = Math.min(box.width, Math.max(240, wide * 1.15)), height = width * 2 / 3;
  return {
    clip: {
      x: Math.max(0, Math.min(box.x + box.width - width, box.x + middle.x - width / 2)),
      y: Math.max(0, Math.min(box.y + box.height - height, box.y + middle.y - height * 0.62)),
      width, height,
    },
    token: getComputedStyle(document.documentElement).getPropertyValue('--view-roof-depth').trim(),
  };
}

function report(label, errors) {
  console.log(`${label}: ${errors.length} console error(s)`);
  for (const line of errors) console.log(`  ${line}`);
  return errors.length;
}

async function shoot(storageState, theme, scheme, palette, view, level) {
  const wide = await open(storageState, theme, scheme, palette, level, { width: 1280, height: 800 }, 4);
  await wide.page.screenshot({ path: file(theme, view, 'all'), scale: 'css' });
  const near = await wide.page.evaluate(frame);
  await wide.page.screenshot({ path: file(theme, view, 'near'), clip: near.clip });
  await wide.context.close();
  const phone = await open(storageState, theme, scheme, palette, level, { width: 390, height: 844 }, 2);
  await phone.page.screenshot({ path: file(theme, view, 'phone') });
  await phone.context.close();
  return report(`${theme} ${view} (roof depth ${near.token || 'none'})`, [...wide.errors, ...phone.errors]);
}

const picture = (name, width) => (fs.existsSync(name)
  ? `<img style="width:${width}px" src="data:image/png;base64,${fs.readFileSync(name).toString('base64')}">` : '');

async function sheet(name, width, html) {
  const page = await browser.newPage({ viewport: { width, height: 600 } });
  await page.setContent(`<meta charset="utf-8"><style>
    body{margin:0;padding:12px;background:#16161a;color:#f2f2f2;font:22px sans-serif}
    h1{margin:4px 0 14px;font-size:32px}h2{margin:18px 0 6px;font-size:26px}
    .row{display:flex;gap:12px;align-items:flex-start}
    figure{margin:0}figcaption{padding:0 0 6px}img{display:block;height:auto;margin-bottom:6px}
  </style>${html}`);
  await page.screenshot({ path: path.join(out, name), fullPage: true });
  await page.close();
}

const cell = (theme, view, caption) => `<figure><figcaption>${caption}</figcaption>${picture(file(theme, view, 'near'), 720)}${picture(file(theme, view, 'all'), 360)}</figure>`;

async function board(theme, title) {
  const rows = Object.entries(PALETTES).map(([view, name]) => `<h2>${name}</h2><div class="row">${
    Object.entries(LEVELS).map(([level, word]) => cell(theme, `${view}-${level}`, `${name}, ${word}`)).join('')}</div>`);
  await sheet(`board-${theme}.png`, 1480, `<h1>${title}</h1><h2>Aujourd\u2019hui</h2><div class="row">${cell(theme, 'today', 'Aujourd\u2019hui')}</div>${rows.join('')}`);
  const phones = Object.entries(LEVELS).map(([level, word]) => `<h2>${word}</h2><div class="row">${
    [['today', 'Aujourd\u2019hui'], ...Object.entries(PALETTES).map(([view, name]) => [`${view}-${level}`, name])]
      .map(([view, name]) => `<figure><figcaption>${name}</figcaption>${picture(file(theme, view, 'phone'), 300)}</figure>`).join('')}</div>`);
  await sheet(`phones-${theme}.png`, 1900, `<h1>${title}, t\u00e9l\u00e9phone</h1>${phones.join('')}`);
}

const mode = process.argv[2];
let failed = 0;
if (mode === 'boards') {
  for (const [theme, title] of THEMES) await board(theme, title);
} else {
  const storageState = await signIn();
  for (const [theme, , scheme] of THEMES) {
    if (mode === 'today') {
      failed += await shoot(storageState, theme, scheme, 'sideral', 'today', 'marked');
      continue;
    }
    for (const palette of Object.keys(PALETTES)) {
      for (const level of Object.keys(LEVELS)) failed += await shoot(storageState, theme, scheme, palette, `${palette}-${level}`, level);
    }
  }
}
await browser.close();
process.exit(failed ? 1 : 0);
