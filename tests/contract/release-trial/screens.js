// Opens every screen in two sizes, writes a message and reads it after a reload. MODE=create makes the first account.
const { chromium } = require('playwright');
const { BASE: base, MODE: mode, LOGIN: login, CODE: code } = process.env;
const H = { 'X-Odea-Interface': '1' };
const SCREENS = ['for-you', 'threads', 'projects', 'documents', 'network', 'teams', 'usage', 'sessions', 'subscriptions', 'machines'];
let failed = false;
const fail = (...words) => { failed = true; console.log('KO', ...words); };

async function signIn(context) {
  const answer = await context.request.post(base + '/api/v3/ui/login', { headers: H, data: { login, code } });
  if (answer.status() > 299) fail('login', answer.status());
}

async function lane(browser, width, height, theme, touch) {
  const context = await browser.newContext({ viewport: { width, height }, locale: 'en-US', serviceWorkers: 'block', hasTouch: touch, isMobile: touch });
  await signIn(context);
  await context.addInitScript((value) => { localStorage.setItem('odea.theme', value); }, theme);
  const page = await context.newPage();
  page.setDefaultTimeout(60000);
  const errors = [];
  page.on('pageerror', (error) => errors.push('page ' + error.message));
  page.on('console', (line) => { if (line.type() === 'error') errors.push(line.text().slice(0, 160)); });
  page.on('response', (answer) => { if (answer.status() >= 400) errors.push(answer.status() + ' ' + answer.url().replace(base, '')); });
  for (const screen of SCREENS) {
    await page.goto(base + '/' + screen, { waitUntil: 'domcontentloaded' });
    await page.waitForTimeout(screen === 'network' ? 9000 : 3000);
    const size = (await page.locator('body').innerText()).length;
    if (size < 80) fail(width, screen, 'looks empty', size);
  }
  const created = await page.evaluate(async () => {
    const answer = await fetch('/api/v3/ui/threads', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Odea-Interface': '1' }, body: JSON.stringify({ subject: 'Trial of the version' }) });
    return answer.json();
  });
  await page.goto(base + '/threads/' + created.id);
  const box = page.locator('textarea').filter({ visible: true }).last();
  await box.waitFor();
  const word = 'hello-' + width;
  await box.fill(word);
  await box.press(touch ? 'Control+Enter' : 'Enter');
  await page.waitForTimeout(700);
  const message = page.locator('.msg[data-mid]', { hasText: word });
  if (!await message.count()) await page.locator('button[aria-label^="Send"], button:has-text("Send")').filter({ visible: true }).last().click();
  await message.first().waitFor();
  await page.reload();
  await message.first().waitFor();
  if (errors.length) fail(width, 'errors', JSON.stringify([...new Set(errors)]).slice(0, 1500));
  console.log(width, SCREENS.length, 'screens opened, message written and read again');
  await context.close();
}

(async () => {
  const browser = await chromium.launch({ executablePath: '/usr/bin/google-chrome', headless: true, args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  if (mode === 'create') {
    const context = await browser.newContext();
    const answer = await context.request.post(base + '/api/v3/ui/setup', { headers: H, data: { login, email: 'trial@example.org', display_name: 'Trial', organization_name: 'Trial', personal_code: code } });
    if (answer.status() !== 201) fail('first account', answer.status());
  }
  await lane(browser, 1280, 800, 'sombre', false);
  await lane(browser, 390, 844, 'clair', true);
  await browser.close();
  process.exit(failed ? 1 : 0);
})().catch((error) => { console.log('KO', error.stack.slice(0, 600)); process.exit(1); });
