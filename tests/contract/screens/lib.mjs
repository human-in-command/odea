// The base of the screen trial. A scenario is scn_<screen>.mjs:
//   export default async function ({ page, seed, step, shot, open, api, variant, note })
// seed is what every seed_<screen>.py returned, plus seed.base. step(name, fn) records
// a failure and goes on; shot(name) photographs the window; note(text) goes in the report.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const SIZES = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, deviceScaleFactor: 2 },
};
const THEMES = { dark: 'sombre', light: 'clair' };
const LANGS = { fr: 'fr-FR', en: 'en-GB' };

export async function run() {
  const url = process.env.SCREENS_URL;
  const out = process.env.SCREENS_OUT;
  const state = process.env.SCREENS_STATE;
  const read = (name) => (fs.existsSync(path.join(state, name))
    ? JSON.parse(fs.readFileSync(path.join(state, name), 'utf8')) : {});
  const seed = { ...read('seed.json'), base: read('base.json') };
  const here = path.dirname(new URL(import.meta.url).pathname);
  const only = (process.env.ONLY || '').split(',').filter(Boolean);
  const screens = fs.readdirSync(here).filter((f) => /^scn_.*\.mjs$/.test(f)).sort()
    .map((f) => f.slice(4, -4)).filter((s) => !only.length || only.includes(s));

  const browser = await chromium.launch({
    executablePath: process.env.SCREENS_CHROME || '/usr/bin/google-chrome',
    args: ['--no-sandbox'],
  });
  // One sign-in for every variant: repeated ones would meet the rate limit.
  const signIn = await browser.newContext({ baseURL: url });
  const lock = await signIn.newPage();
  await lock.goto('/');
  await lock.fill('#lock-code', seed.base.password);
  await lock.click('#lock-go');
  await lock.waitForSelector('#app:not([hidden])', { timeout: 20000 });
  const storageState = await signIn.storageState();
  await signIn.close();

  const report = [];
  for (const screen of screens) {
    const scenario = (await import(`./scn_${screen}.mjs`)).default;
    for (const [size, device] of Object.entries(SIZES)) {
      for (const [theme, stored] of Object.entries(THEMES)) {
        for (const [lang, locale] of Object.entries(LANGS)) {
          const variant = `${size}-${theme}-${lang}`;
          const entry = { screen, variant, failed: [], console: [], requests: [], notes: [] };
          report.push(entry);
          const context = await browser.newContext({
            ...device, baseURL: url, storageState, locale,
            colorScheme: theme, reducedMotion: 'reduce',
          });
          await context.addInitScript(([t, l]) => {
            localStorage.setItem('odea.theme', t);
            localStorage.setItem('odea.lang', l);
          }, [stored, lang]);
          const page = await context.newPage();
          page.setDefaultTimeout(10000);
          let current = 'load';
          page.on('console', (m) => {
            if (m.type() === 'error') entry.console.push(`[${current}] ${m.text()}`);
          });
          page.on('pageerror', (e) => entry.console.push(`[${current}] ${e.stack || e}`));
          page.on('response', (r) => {
            if (r.status() >= 400) {
              entry.requests.push(`[${current}] ${r.status()} ${r.request().method()} ${new URL(r.url()).pathname}`);
            }
          });
          const folder = path.join(out, screen, variant);
          fs.mkdirSync(folder, { recursive: true });
          let count = 0;
          const shot = async (name) => {
            count += 1;
            await page.waitForTimeout(400);
            await page.screenshot({ path: path.join(folder, `${String(count).padStart(2, '0')}-${name}.png`) });
          };
          const step = async (name, fn) => {
            current = name;
            try {
              await fn();
              return true;
            } catch (e) {
              entry.failed.push(`${name}: ${String(e.message || e).split('\n').slice(0, 4).join(' | ')}`);
              await shot(`FAIL-${name.replace(/[^a-z0-9]+/gi, '-')}`).catch(() => {});
              return false;
            }
          };
          const open = async (route) => {
            await page.goto(route);
            await page.waitForSelector('#app:not([hidden])', { timeout: 20000 });
            await page.waitForTimeout(700);
          };
          const note = (text) => entry.notes.push(text);
          const api = async (method, route, body, headers) => {
            const res = await context.request.fetch(route, { method, data: body, headers });
            return { status: res.status(), body: await res.json().catch(() => null) };
          };
          await step('scenario', () => scenario({ page, seed, step, shot, open, api, note,
            variant: { name: variant, size, theme, lang } }));
          await context.close();
          console.log(`${screen} ${variant}: ${entry.failed.length} failed step(s), `
            + `${entry.console.length} console error(s), ${entry.requests.length} refused request(s)`);
        }
      }
    }
  }
  await browser.close();
  fs.writeFileSync(path.join(out, 'report.json'), JSON.stringify(report, null, 2));
  for (const e of report) {
    for (const line of [...e.failed, ...e.console, ...e.requests]) console.log(`  ${e.screen} ${e.variant} ${line}`);
  }
  return report.some((e) => e.failed.length || e.console.length) ? 1 : 0;
}
