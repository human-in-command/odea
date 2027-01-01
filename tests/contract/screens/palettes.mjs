import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { show } from './nav.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const SIZES = { wide: { width: 1280, height: 800 }, phone: { width: 390, height: 844 } };
const LANGS = ['fr', 'en'];

const out = path.join(process.env.SCREENS_OUT, 'palettes');
const base = JSON.parse(fs.readFileSync(path.join(process.env.SCREENS_STATE, 'base.json'), 'utf8'));
const file = (size, lang, view) => path.join(out, `${size}-${lang}-${view}.png`);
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

async function measure() {
  const box = (sel) => [...document.querySelectorAll(sel)].map((el) => el.getBoundingClientRect()).filter((r) => r.width);
  const right = (list) => Math.round(Math.max(0, ...list.map((r) => r.right)));
  const [tools] = box('#view-reseau .graph-tools:not(.graph-filter)');
  const [filters] = box('#view-reseau .graph-tools.graph-filter');
  const [phone] = box('#view-reseau .mo-filter');
  return JSON.stringify({
    toolsRight: tools && Math.round(tools.right), filtersLeft: filters && Math.round(filters.left),
    phoneBarRight: phone && Math.round(phone.right), lastFilterRight: phone && right(box('#view-reseau .mo-filter .gtool')),
  });
}

async function shoot(storageState, size, lang, view) {
  const context = await browser.newContext({ baseURL: process.env.SCREENS_URL, storageState, locale: lang,
    viewport: SIZES[size], deviceScaleFactor: 2, colorScheme: 'light', reducedMotion: 'reduce', serviceWorkers: 'block' });
  await context.addInitScript((tongue) => {
    localStorage.setItem('odea.theme', 'clair');
    localStorage.setItem('odea.lang', tongue);
  }, lang);
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on('console', (m) => { if (m.type() === 'error') errors.push(m.text()); });
  page.on('pageerror', (e) => errors.push(String(e.stack || e)));
  await show(page, async (route) => {
    await page.goto(route);
    await page.waitForSelector('#app:not([hidden])', { timeout: 20000 });
  }, 'reseau');
  await page.waitForTimeout(6000);
  if (size === 'phone') await page.locator('#view-reseau .mo-filter').scrollIntoViewIfNeeded();
  const clip = size === 'wide' ? { x: 0, y: 0, width: 1280, height: 200 } : undefined;
  await page.screenshot({ path: file(size, lang, view), clip });
  console.log(`${view} ${size} ${lang}: ${await page.evaluate(measure)} ${errors.length} console error(s)`);
  for (const line of errors) console.log(`  ${line}`);
  await context.close();
  return errors.length;
}

async function board(size, width) {
  const rows = LANGS.map((lang) => `<h2>${lang}</h2><div class="row">${[['before', 'Avant'], ['after', 'Apr\u00e8s']].map(([view, name]) =>
    `<figure><figcaption>${name}</figcaption><img style="width:${width}px" src="data:image/png;base64,${fs.readFileSync(file(size, lang, view)).toString('base64')}"></figure>`).join('')}</div>`);
  const page = await browser.newPage({ viewport: { width: size === 'wide' ? 1320 : 2 * width + 40, height: 600 } });
  await page.setContent(`<meta charset="utf-8"><style>body{margin:0;padding:12px;background:#16161a;color:#f2f2f2;font:22px sans-serif}
    .row{display:flex;gap:12px;flex-wrap:${size === 'wide' ? 'wrap' : 'nowrap'}}figure{margin:0}img{display:block}</style>${rows.join('')}`);
  await page.screenshot({ path: path.join(out, `board-${size}.png`), fullPage: true });
  await page.close();
}

const mode = process.argv[2];
let failed = 0;
if (mode === 'boards') {
  await board('wide', 1280);
  await board('phone', 390);
} else {
  const storageState = await signIn();
  for (const size of Object.keys(SIZES)) {
    for (const lang of LANGS) failed += await shoot(storageState, size, lang, mode === 'today' ? 'before' : 'after');
  }
}
await browser.close();
process.exit(failed ? 1 : 0);
