import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { show } from './nav.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const THEMES = [['sombre', 'Sombre', 'dark'], ['clair', 'Clair', 'light']];
const NAMES = { today: 'Aujourd\u2019hui', sideral: 'Sid\u00e9ral', emeraude: '\u00c9meraude', forge: 'Forge',
  obsidienne: 'Obsidienne', nocturne: 'Nocturne', editorial: '\u00c9ditorial' };

const out = path.join(process.env.SCREENS_OUT, 'palettes');
const base = JSON.parse(fs.readFileSync(path.join(process.env.SCREENS_STATE, 'base.json'), 'utf8'));
const spots = (theme, view) => path.join(out, `${theme}-${view}.towers.json`);
const file = (theme, view) => path.join(out, `${theme}-${view}.png`);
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

async function shoot(storageState, theme, scheme, palette, view) {
  const context = await browser.newContext({ baseURL: process.env.SCREENS_URL, storageState, locale: 'fr-FR',
    viewport: { width: 1280, height: 800 }, colorScheme: scheme, reducedMotion: 'reduce', serviceWorkers: 'block' });
  await context.addInitScript(([t, p]) => {
    localStorage.setItem('odea.theme', t);
    localStorage.setItem('odea.palette', p);
    localStorage.setItem('odea.lang', 'fr');
  }, [theme, palette]);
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
  await page.screenshot({ path: file(theme, view) });
  fs.writeFileSync(spots(theme, view), JSON.stringify(await page.evaluate(towerSpots)));
  await context.close();
  console.log(`${theme} ${view}: ${errors.length} console error(s)`);
  for (const line of errors) console.log(`  ${line}`);
  return errors.length;
}

async function towerSpots() {
  const { graph } = await import('/static/js/network/network-graph.ts');
  const box = document.querySelector('#view-reseau canvas').getBoundingClientRect();
  const towers = [];
  graph.G.scene().traverse((mesh) => {
    const attributes = mesh.geometry?.attributes;
    if (!attributes?.iPlace || !attributes.iRun || mesh.material.transparent) return;
    const place = attributes.iPlace.array;
    for (let i = 0; i < mesh.geometry.instanceCount; i += 1) {
      const [x, z, , h] = place.slice(4 * i, 4 * i + 4);
      if (h < 1) continue;
      towers.push({ x, z, points: [0.2, 0.35, 0.5, 0.65, 0.8].map((share) => {
        const at = graph.G.graph2ScreenCoords(x, h * share, z);
        return [Math.round(box.x + at.x), Math.round(box.y + at.y)];
      }) });
    }
  });
  return towers;
}

async function bodies(page, theme, view) {
  const towers = JSON.parse(fs.readFileSync(spots(theme, view), 'utf8'));
  const colours = await page.evaluate(async ([source, list]) => {
    const image = new Image();
    image.src = source;
    await image.decode();
    const canvas = Object.assign(document.createElement('canvas'), { width: image.width, height: image.height });
    const ink = canvas.getContext('2d', { willReadFrequently: true });
    ink.drawImage(image, 0, 0);
    return list.map((tower) => {
      const read = tower.points.map(([x, y]) => [...ink.getImageData(x, y, 1, 1).data].slice(0, 3));
      return [0, 1, 2].map((channel) => read.map((pixel) => pixel[channel]).sort((a, b) => a - b)[2]);
    });
  }, [`data:image/png;base64,${fs.readFileSync(file(theme, view)).toString('base64')}`, towers]);
  return towers.map((tower, i) => ({ ...tower, colour: colours[i] }));
}

async function compare() {
  const page = await browser.newPage();
  let wrong = 0;
  for (const [theme] of THEMES) {
    if (!fs.existsSync(spots(theme, 'today'))) continue;
    const today = await bodies(page, theme, 'today');
    for (const view of ['sideral', 'emeraude', 'forge', 'obsidienne', 'nocturne']) {
      const gaps = (await bodies(page, theme, view)).map((tower) => {
        const twin = today.reduce((best, other) => (Math.hypot(other.x - tower.x, other.z - tower.z)
          < Math.hypot(best.x - tower.x, best.z - tower.z) ? other : best), today[0]);
        return twin ? Math.max(...tower.colour.map((value, channel) => Math.abs(value - twin.colour[channel]))) : 255;
      });
      const worst = Math.max(0, ...gaps);
      console.log(`towers ${theme} ${view}: ${gaps.length} compared with today, widest gap ${worst}/255`);
      if (!gaps.length || worst > 10) wrong += 1;
    }
  }
  await page.close();
  return wrong;
}

async function board(theme, title) {
  const cells = Object.entries(NAMES).filter(([view]) => fs.existsSync(file(theme, view))).map(([view, name]) =>
    `<figure><figcaption>${name}</figcaption><img src="data:image/png;base64,${fs.readFileSync(file(theme, view)).toString('base64')}"></figure>`);
  const page = await browser.newPage({ viewport: { width: 1968, height: 600 } });
  await page.setContent(`<meta charset="utf-8"><style>
    body{margin:0;padding:12px;background:#16161a;color:#f2f2f2;font:22px sans-serif}
    h1{margin:4px 0 14px;font-size:32px}
    main{display:grid;grid-template-columns:repeat(3,640px);gap:12px}
    figure{margin:0}figcaption{padding:0 0 6px}img{display:block;width:640px;height:400px}
  </style><h1>${title}</h1><main>${cells.join('')}</main>`);
  await page.screenshot({ path: path.join(out, `board-${theme}.png`), fullPage: true });
  await page.close();
}

const mode = process.argv[2];
let failed = 0;
if (mode === 'boards') {
  for (const [theme, title] of THEMES) await board(theme, title);
  failed += await compare();
} else {
  const storageState = await signIn();
  const views = mode === 'today' ? [['today', 'sideral']]
    : Object.keys(NAMES).filter((view) => view !== 'today').map((view) => [view, view]);
  for (const [theme, , scheme] of THEMES) {
    for (const [view, palette] of views) failed += await shoot(storageState, theme, scheme, palette, view);
  }
}
await browser.close();
process.exit(failed ? 1 : 0);
