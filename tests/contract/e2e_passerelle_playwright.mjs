// Playwright E2E verification for the guest gateway page (/guest).
// Activates a one-time #agp-... gateway code, then drives what the guest's permission mode
// allows: read_write reads, replies, deposits a document; read_only only reads; write_only
// writes and deposits without reading, and survives a reload; read_ask reads and asks a
// question. A refused call makes the page fail the run (#1741). Prints the acquired guest
// token as JSON on stdout.
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const baseURL = process.argv[2];
const gatewayCode = process.argv[3];
const expectedSeedText = process.argv[4];
const guestReplyText = process.argv[5];
const guestDocTitle = process.argv[6];
const guestDocBody = process.argv[7];
const mode = process.argv[8] || 'read_write';

if (!baseURL || !gatewayCode || !expectedSeedText || !guestReplyText || !guestDocTitle || !guestDocBody) {
  console.error('usage: node e2e_passerelle_playwright.mjs <baseURL> <code> <seedText> <replyText> <docTitle> <docBody> [mode]');
  process.exit(2);
}
if (!['read_write', 'read_only', 'write_only', 'read_ask'].includes(mode)) {
  console.error(`unknown permission mode: ${mode}`);
  process.exit(2);
}

const consoleErrors = [];
const pageErrors = [];
const failedRequests = [];

const launchOpts = { headless: true };
if (process.env.PLAYWRIGHT_CHROME_PATH) {
  launchOpts.executablePath = process.env.PLAYWRIGHT_CHROME_PATH;
} else {
  launchOpts.executablePath = '/usr/bin/google-chrome';
}
const browser = await chromium.launch(launchOpts);
try {
  const context = await browser.newContext();
  const page = await context.newPage();

  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text());
    }
  });
  page.on('pageerror', (err) => {
    pageErrors.push(String(err));
  });
  page.on('response', (resp) => {
    if (resp.status() >= 400 && !resp.url().includes('/favicon.ico')) {
      failedRequests.push(`${resp.status()} ${resp.request().method()} ${resp.url()}`);
    }
  });

  const targetURL = `${baseURL.replace(/\/$/, '')}/guest#${gatewayCode}`;
  await page.goto(targetURL, { waitUntil: 'domcontentloaded', timeout: 20000 });

  // Wait for the activation card and click Enter.
  await page.waitForSelector('#guest-entry:not([hidden])', { timeout: 15000 });
  await page.click('#guest-enter');

  // Wait for the thread section; the writing area appears only where the rights allow it.
  await page.waitForSelector('#guest-thread:not([hidden])', { timeout: 15000 });

  const waitSeed = () => page.waitForFunction(
    (expected) => {
      const list = document.querySelector('#guest-messages');
      return list && list.textContent && list.textContent.includes(expected);
    },
    expectedSeedText,
    { timeout: 15000 },
  );
  const sendReply = async (text) => {
    await page.waitForSelector('#guest-compose:not([hidden]) #guest-text:not([disabled])', { timeout: 15000 });
    await page.fill('#guest-text', text);
    await page.click('#guest-send');
    await page.waitForFunction(() => document.querySelector('#guest-text').value === '', null, { timeout: 15000 });
  };
  const deposit = async (title, content) => {
    await page.click('#guest-open-deposit');
    await page.waitForSelector('#guest-deposit:not([hidden])', { timeout: 10000 });
    await page.fill('#guest-deposit-title', title);
    await page.fill('#guest-deposit-content', content);
    await page.click('#guest-deposit button[type="submit"]');
    await page.waitForSelector('#guest-deposit', { state: 'hidden', timeout: 15000 });
  };

  if (mode === 'read_write') {
    // Verify the seed message posted before gateway creation is visible.
    await waitSeed();
    await page.waitForSelector('#guest-compose:not([hidden])', { timeout: 15000 });
    await sendReply(guestReplyText);
    await page.waitForFunction(
      (expected) => {
        const list = document.querySelector('#guest-messages');
        return list && list.textContent && list.textContent.includes(expected);
      },
      guestReplyText,
      { timeout: 15000 },
    );
    await deposit(guestDocTitle, guestDocBody);
    await page.waitForFunction(
      (title) => {
        const list = document.querySelector('#guest-docs-list');
        return list && list.textContent && list.textContent.includes(title);
      },
      guestDocTitle,
      { timeout: 15000 },
    );
  } else if (mode === 'read_only') {
    await waitSeed();
    if (await page.isVisible('#guest-compose')) throw new Error('read_only shows the writing area');
    if (await page.isVisible('#guest-open-deposit')) throw new Error('read_only shows the document button');
    await page.waitForSelector('#guest-notice:not([hidden])', { timeout: 15000 });
  } else if (mode === 'write_only') {
    // The thread cannot be read with this access: no messages list, the writing area only.
    await page.waitForSelector('#guest-notice:not([hidden])', { timeout: 15000 });
    if (await page.isVisible('#guest-messages')) throw new Error('write_only shows the messages');
    await sendReply(guestReplyText);
    // A reload: the page reads the rights again and draws the same access.
    await page.reload({ waitUntil: 'domcontentloaded', timeout: 20000 });
    await page.waitForSelector('#guest-notice:not([hidden])', { timeout: 15000 });
    await sendReply(`${guestReplyText} (after reload)`);
    await deposit(guestDocTitle, guestDocBody);
  } else if (mode === 'read_ask') {
    await waitSeed();
    if (await page.isVisible('#guest-text')) throw new Error('read_ask shows the writing area');
    await page.click('#guest-open-question');
    await page.waitForSelector('#guest-question:not([hidden])', { timeout: 10000 });
    await page.fill('#guest-question-text', guestReplyText);
    await page.click('#guest-question button[type="submit"]');
    await page.waitForSelector('#guest-question', { state: 'hidden', timeout: 15000 });
  }

  // Extract the acquired guest token from browser storage for follow-up API assertions.
  const guestToken = await page.evaluate(() => {
    for (const store of [window.localStorage, window.sessionStorage]) {
      for (let i = 0; i < store.length; i++) {
        const k = store.key(i);
        const v = store.getItem(k) || '';
        if (v.startsWith('agt-') || v.includes('agt-')) {
          try {
            const parsed = JSON.parse(v);
            if (typeof parsed === 'string' && parsed.startsWith('agt-')) return parsed;
            if (parsed && typeof parsed.token === 'string') return parsed.token;
          } catch {
            if (v.startsWith('agt-')) return v;
          }
        }
      }
    }
    return '';
  });

  if (consoleErrors.length > 0 || pageErrors.length > 0 || failedRequests.length > 0) {
    console.error(JSON.stringify({
      ok: false,
      consoleErrors,
      pageErrors,
      failedRequests,
    }));
    process.exit(1);
  }

  console.log(JSON.stringify({
    ok: true,
    guest_token: guestToken,
  }));
} finally {
  await browser.close();
}
