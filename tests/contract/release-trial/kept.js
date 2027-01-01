// kept.js send|check <thread>: attaches a text and an image from the composer, or checks that the account, messages and files are the same.
const { chromium } = require('playwright');
const zlib = require('zlib');
const { BASE: base, LOGIN: login, CODE: code } = process.env;
const [mode, thread] = process.argv.slice(2);
const H = { 'X-Odea-Interface': '1' };

const chunk = (type, data) => {
  const out = Buffer.alloc(12 + data.length);
  out.writeUInt32BE(data.length, 0);
  out.write(type, 4, 'latin1');
  data.copy(out, 8);
  out.writeUInt32BE(zlib.crc32(out.subarray(4, 8 + data.length)), 8 + data.length);
  return out;
};
const header = Buffer.alloc(13);
header.writeUInt32BE(64, 0);
header.writeUInt32BE(64, 4);
header[8] = 8;
header[9] = 2;
const pixels = Buffer.alloc(64 * 193);
for (let y = 0; y < 64; y++) for (let x = 0; x < 64; x++) pixels.set([x * 4, y * 4, 120], y * 193 + 1 + x * 3);
const png = Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk('IHDR', header), chunk('IDAT', zlib.deflateSync(pixels)), chunk('IEND', Buffer.alloc(0))]);
const files = [
  { name: 'trial-note.txt', mimeType: 'text/plain', buffer: Buffer.from('attached text, accents é à ç\n') },
  { name: 'trial-image.png', mimeType: 'image/png', buffer: png },
];

(async () => {
  const browser = await chromium.launch({ executablePath: '/usr/bin/google-chrome', headless: true });
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, locale: 'en-US', serviceWorkers: 'block' });
  const signed = await context.request.post(base + '/api/v3/ui/login', { headers: H, data: { login, code } });
  if (signed.status() > 299) throw Error('login ' + signed.status());
  const page = await context.newPage();
  page.setDefaultTimeout(30000);
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  page.on('response', (answer) => { if (answer.status() >= 400) errors.push(answer.status() + ' ' + answer.url().replace(base, '')); });
  await page.goto(base + '/threads/' + thread, { waitUntil: 'domcontentloaded' });
  const message = page.locator('.msg[data-mid]', { hasText: 'two files here' }).first();
  if (mode === 'send') {
    const box = page.locator('textarea').filter({ visible: true }).last();
    await box.waitFor();
    await page.locator('input[type=file][multiple]').last().setInputFiles(files);
    await page.waitForTimeout(800);
    await box.fill('two files here');
    await page.locator('button:has-text("Send")').filter({ visible: true }).last().click();
  }
  await message.waitFor();
  await page.waitForTimeout(1200);
  const got = await page.evaluate(async (id) => {
    const headers = { 'X-Odea-Interface': '1' };
    const list = await (await fetch(`/api/v3/threads/${id}/attachments`, { headers })).json();
    const found = {};
    for (const item of list.items || []) {
      const answer = await fetch(`/api/v3/threads/${id}/attachments/${item.id}`, { headers });
      found[item.name] = [...new Uint8Array(await answer.arrayBuffer())];
    }
    return found;
  }, thread);
  const same = files.filter((file) => got[file.name] && Buffer.from(got[file.name]).equals(file.buffer)).length;
  console.log(mode, same, 'of', files.length, 'files identical, errors', JSON.stringify([...new Set(errors)]).slice(0, 500));
  await browser.close();
  process.exit(same === files.length && !errors.length ? 0 : 1);
})().catch((error) => { console.log('KO', error.stack.slice(0, 500)); process.exit(1); });
