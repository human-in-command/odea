import { createRequire } from 'node:module';
import { mkdirSync } from 'node:fs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE_PATH);
const [before, after] = process.argv.slice(2);
const shots = process.env.SHOTS || '/tmp/shots';
mkdirSync(shots, { recursive: true });
const browser = await chromium.launch({ headless: true, executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] });
let failed = false;
const check = (label, ok) => { console.log(`[${ok ? 'ok' : 'FAIL'}] ${label}`); failed ||= !ok; };

async function open(base, viewport, colorScheme, locale) {
  const context = await browser.newContext({ viewport, colorScheme, locale });
  const page = await context.newPage();
  page.on('pageerror', (e) => check(`page error ${e}`, false));
  await page.goto(`${base}/ui`);
  await page.waitForSelector('#setup-form:not([hidden])');
  await page.evaluate(() => document.fonts.ready);
  return page;
}

for (const [device, viewport] of [['computer', { width: 1440, height: 900 }], ['phone', { width: 390, height: 844 }]]) {
  for (const [theme, locale] of [['light', 'fr-FR'], ['dark', 'en-US']]) {
    for (const [side, base] of [['before', before], ['after', after]]) {
      const name = `${device}-${theme}-${locale.slice(0, 2)}-${side}`;
      const page = await open(base, viewport, theme, locale);
      await page.screenshot({ path: `${shots}/${name}.png`, fullPage: true });
      check(`${name}: organisation field`, await page.locator('#setup-org').count() === (side === 'before' ? 1 : 0));
      check(`${name}: no horizontal scroll`, await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
      await page.context().close();
    }
  }
}

const page = await open(after, { width: 1440, height: 900 }, 'light', 'fr-FR');
await page.fill('#setup-name', 'Emma Moreau');
await page.fill('#setup-email', 'emma@example.com');
await page.locator('#setup-email').blur();
check('short name proposed from the e-mail', await page.inputValue('#setup-login') === 'emma');
await page.fill('#setup-code', 'trial-admin-code-2027');
await page.fill('#setup-code2', 'trial-admin-code-2027');
const answer = page.waitForResponse((r) => r.url().endsWith('/api/v3/ui/setup'));
await page.click('#setup-go');
check('account created without an organisation', (await answer).ok());
await page.waitForSelector('#app:not([hidden])');
await page.screenshot({ path: `${shots}/computer-after-created.png` });

await browser.close();
process.exit(failed ? 1 : 0);
