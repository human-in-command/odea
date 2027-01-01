import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { call } from './calls.mjs';
import { show } from './nav.mjs';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const SIZES = {
  desktop: { viewport: { width: 1440, height: 1000 } },
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
};
const THEMES = { light: 'clair', dark: 'sombre' };
const PALETTES = ['editorial', 'sideral'];
const LANGS = { fr: 'fr-FR', en: 'en-GB' };

const read = (name) => JSON.parse(fs.readFileSync(path.join(process.env.SCREENS_STATE, name), 'utf8'));
const base = read('base.json');
const { ids, labels, renews } = read('seed.json').keycredit;
const out = path.join(process.env.SCREENS_OUT, 'keycredit');
fs.mkdirSync(out, { recursive: true });
const report = [];

const browser = await chromium.launch({
  executablePath: process.env.SCREENS_CHROME || '/usr/bin/google-chrome',
  args: ['--no-sandbox'],
});
const first = await browser.newContext({ baseURL: process.env.SCREENS_URL });
const lock = await first.newPage();
await lock.goto('/');
await lock.fill('#lock-code', base.password);
await lock.click('#lock-go');
await lock.waitForSelector('#app:not([hidden])', { timeout: 20000 });
const storageState = await first.storageState();
await first.close();

async function visit(size, palette, theme, lang, run) {
  const name = `${size}-${palette}-${theme}-${lang}`;
  const context = await browser.newContext({ ...SIZES[size], baseURL: process.env.SCREENS_URL, storageState,
    locale: LANGS[lang], colorScheme: theme, reducedMotion: 'reduce', serviceWorkers: 'block' });
  await context.addInitScript(([t, p, l]) => {
    localStorage.setItem('odea.theme', t);
    localStorage.setItem('odea.palette', p);
    localStorage.setItem('odea.lang', l);
  }, [THEMES[theme], palette, lang]);
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  page.on('console', (m) => { if (m.type() === 'error') report.push(`${name}: ${m.text()}`); });
  page.on('pageerror', (e) => report.push(`${name}: ${e.stack || e}`));
  try {
    await show(page, async (route) => {
      await page.goto(route);
      await page.waitForSelector('#app:not([hidden])', { timeout: 20000 });
    }, 'abonnements');
    await run(page, name);
  } catch (e) {
    report.push(`${name}: ${String(e.message || e).split('\n').slice(0, 6).join(' | ')}`);
    await page.screenshot({ path: path.join(out, `FAIL-${name}.png`) }).catch(() => {});
  }
  await context.close();
}

async function openSheet(page, kind) {
  const card = page.locator('#view-abonnements button.sp-card', { hasText: labels[kind] }).first();
  await card.waitFor({ state: 'attached' });
  if (!await card.isVisible()) await page.locator('#view-abonnements details.sp-inactive-fold > summary').click();
  await card.click();
  const sheet = page.locator(`#view-abonnements .sp-drawer[data-account-id="${ids[kind]}"]`);
  await sheet.locator('.sp-dr-terms input[type="date"]').waitFor();
  return sheet;
}

async function shoot(page, sheet, file) {
  await sheet.evaluate((node) => node.scrollIntoView({ block: 'start' }));
  await page.waitForTimeout(500);
  await page.screenshot({ path: path.join(out, `${file}-screen.png`) });
  await sheet.locator('.sp-dr-terms').scrollIntoViewIfNeeded();
  await page.screenshot({ path: path.join(out, `${file}-terms.png`) });
  await sheet.screenshot({ path: path.join(out, `${file}-sheet.png`) });
  const spill = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  if (spill > 0) report.push(`${file}: the page spills ${spill}px sideways`);
}

const stored = async () => (await call('GET', '/api/v3/ui/quotas', null, base.owner))
  .tool_accounts.find((a) => a.id === ids.typed);

await visit('desktop', 'editorial', 'light', 'fr', async (page, name) => {
  const sheet = await openSheet(page, 'typed');
  const amount = sheet.locator('input[name="credit_per_month_usd"]');
  const date = sheet.locator('input[name="credit_renews_on"]');
  const save = sheet.locator('.sp-dr-terms button[type="submit"]');
  await amount.fill('80');
  await date.fill(renews);
  await save.click();
  await sheet.locator('[data-credit]', { hasText: '%' }).waitFor();
  assert.deepEqual([(await stored()).credit_per_month_usd, (await stored()).credit_renews_on], [80, renews]);
  await shoot(page, sheet, `${name}-typed`);
  await amount.fill('');
  await date.fill('');
  await save.click();
  await sheet.locator('[data-credit]', { hasText: 'Il manque' }).waitFor();
  assert.deepEqual([(await stored()).credit_per_month_usd, (await stored()).credit_renews_on], [null, null]);
  await shoot(page, sheet, `${name}-erased`);
});

for (const size of Object.keys(SIZES)) {
  for (const palette of PALETTES) {
    for (const theme of Object.keys(THEMES)) {
      for (const lang of Object.keys(LANGS)) {
        await visit(size, palette, theme, lang, async (page, name) => {
          const kinds = palette === 'editorial' ? ['filled', 'blank', 'half', 'unknown'] : ['filled', 'blank'];
          for (const kind of kinds) {
            const sheet = await openSheet(page, kind);
            await shoot(page, sheet, `${name}-${kind}`);
            await sheet.locator('.sp-dr-close').click();
            await sheet.waitFor({ state: 'detached' });
          }
        });
      }
    }
  }
}

await browser.close();
fs.writeFileSync(path.join(out, 'report.txt'), report.join('\n'));
console.log(report.length ? report.join('\n') : 'no failure, no console error, no sideways spill');
process.exit(report.length ? 1 : 0);
