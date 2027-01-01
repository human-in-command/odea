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
  await context.close();
  console.log(`${theme} ${view}: ${errors.length} console error(s)`);
  for (const line of errors) console.log(`  ${line}`);
  return errors.length;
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
