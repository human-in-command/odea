import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { show } from './nav.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const THEMES = [['clair', 'Clair', 'light']];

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

async function open(storageState, theme, scheme, palette, viewport, scale) {
  const context = await browser.newContext({ baseURL: process.env.SCREENS_URL, storageState, locale: 'fr-FR',
    viewport, deviceScaleFactor: scale, colorScheme: scheme, reducedMotion: 'reduce', serviceWorkers: 'block' });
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

async function shoot(storageState, theme, scheme, view) {
  const wide = await open(storageState, theme, scheme, 'emeraude', { width: 1280, height: 800 }, 4);
  const near = await wide.page.evaluate(frame);
  await wide.page.screenshot({ path: file(theme, view, 'near'), clip: near.clip });
  await wide.context.close();
  return report(`${theme} ${view}`, wide.errors);
}

async function board(theme) {
  const cells = [['before', 'Avant'], ['after', 'Apr\u00e8s']].map(([view, name]) =>
    `<figure><figcaption>${name}</figcaption><img style="width:900px" src="data:image/png;base64,${fs.readFileSync(file(theme, view, 'near')).toString('base64')}"></figure>`);
  const page = await browser.newPage({ viewport: { width: 1840, height: 600 } });
  await page.setContent(`<meta charset="utf-8"><style>body{margin:0;padding:12px;background:#16161a;color:#f2f2f2;font:24px sans-serif}
    main{display:flex;gap:12px}figure{margin:0}img{display:block}</style><h1>\u00c9meraude clair, pied des tours</h1><main>${cells.join('')}</main>`);
  await page.screenshot({ path: path.join(out, 'before-after.png'), fullPage: true });
  await page.close();
}

const mode = process.argv[2];
let failed = 0;
if (mode === 'boards') {
  for (const [theme] of THEMES) await board(theme);
} else {
  const storageState = await signIn();
  for (const [theme, , scheme] of THEMES) failed += await shoot(storageState, theme, scheme, mode === 'today' ? 'before' : 'after');
}
await browser.close();
process.exit(failed ? 1 : 0);
