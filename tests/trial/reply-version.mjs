import { createRequire } from 'node:module';
import { mkdirSync } from 'node:fs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE_PATH);
const base = process.argv[2];
const shots = process.env.SHOTS || '/tmp/shots';
mkdirSync(shots, { recursive: true });
const CODE = 'trial-admin-code-2027';
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

let cookie = '';
let token = '';
async function call(method, path, body, headers = {}) {
  const res = await fetch(base + path, { method, headers: { 'Content-Type': 'application/json', ...headers }, body: body ? JSON.stringify(body) : undefined });
  const text = await res.text();
  if (!res.ok) throw new Error(`${method} ${path} ${res.status} ${text}`);
  const set = res.headers.getSetCookie().find((c) => c.startsWith('__Host-odea_interface=') && !c.startsWith('__Host-odea_interface=;'));
  if (set) cookie = set.split(';')[0];
  return text ? JSON.parse(text) : {};
}
const human = () => ({ Cookie: cookie, 'X-Odea-Interface': '1' });

await call('POST', '/api/v3/ui/setup', { login: 'admin', email: 'admin@example.com', display_name: 'Trial Admin', organization_name: 'Trial Org', personal_code: CODE }, { 'X-Odea-Interface': '1' });
const enroll = await call('POST', '/api/v3/enroll', { machine: 'trial-host', account: 'admin' });
await call('POST', `/api/v3/admin/enrollments/${enroll.user_code}/approve`, {}, human());
token = (await call('POST', '/api/v3/enroll/token', { device_code: enroll.device_code })).token;
const session = await call('POST', '/api/v3/sessions', { agent_type: 'gemini', adapter: 'gemini', name: 'writer', repo: 'trial', role: 'writer', session_key: 'trial-writer' }, { 'X-Odea-Token': token });
const agent = { 'X-Odea-Token': token, 'X-Odea-Session': String(session.session_id) };
const idOf = (r) => r.id ?? r.deck?.id ?? r.document?.id;

async function seed(title) {
  const thread = await call('POST', '/api/v3/threads', { subject: title, goal: 'trial', participants: ['admin@odea'], message: 'seed' }, agent);
  const deck = await call('POST', `/api/v3/threads/${thread.id}/decks`, { title }, agent);
  const path = `/api/v3/threads/${thread.id}/decks/${idOf(deck)}`;
  await call('POST', `${path}/blocks`, { kind: 'text', title: 'First question', content: 'Invented content, version one.', choices: ['Keep', 'Redo'] }, agent);
  await call('POST', `${path}/ready`, {}, agent);
  return { title, tid: thread.id, id: idOf(deck), path };
}
async function nextVersion(doc) {
  await call('POST', `${doc.path}/blocks`, { kind: 'text', title: 'Second question', content: 'Invented content, version two.', choices: ['Yes', 'No'] }, agent);
  await call('POST', `${doc.path}/ready`, {}, agent);
}
const serverView = async (doc) => {
  const d = await call('GET', `/api/v3/ui/threads/${doc.tid}/decks/${doc.id}`, null, human());
  return { round: d.round, state: d.state, reader: d.reader?.state, remarkRounds: (d.global_remarks || []).map((r) => r.round) };
};

const browser = await chromium.launch({ headless: true, executablePath: '/usr/bin/google-chrome', args: ['--no-sandbox'] });

async function open(viewport, name) {
  const context = await browser.newContext({ viewport });
  const page = await context.newPage();
  const log = [];
  page.on('request', (r) => {
    const u = new URL(r.url());
    if (/\/decks\/\d+(\/(remarks|feedback|verdicts))?$/.test(u.pathname)) log.push(`${r.method()} ${u.pathname.split('/decks/')[1]}${u.search}`);
  });
  page.on('pageerror', (e) => log.push(`PAGEERROR ${e}`));
  await page.goto(`${base}/ui`);
  await page.fill('#lock-code', CODE);
  await page.click('#lock-go');
  await page.waitForSelector('#app:not([hidden])');
  let n = 0;
  const shot = (label) => page.screenshot({ path: `${shots}/${name}-${++n}-${label}.png` });
  return { context, page, log, shot };
}

const forYou = async (page) => { await page.click('.tab[data-view="pourtoi"]'); };
const card = (page, doc) => page.locator('#view-pourtoi .pt-card', { hasText: doc.title });
async function openCard(page, doc) {
  const t0 = Date.now();
  const view = await call('GET', '/api/v3/ui/for-you', null, human()).then((r) => JSON.stringify(r).includes(doc.title), (e) => e.message);
  await card(page, doc).locator('.pt-dk-open').first().waitFor({ timeout: 150000 }).catch(async () => {
    console.log(`[${doc.title}] card absent after 150s, reloading`);
    await page.reload();
    await page.waitForSelector('#app:not([hidden])');
  });
  console.log(`[${doc.title}] card wait ${Date.now() - t0} ms, server lists it: ${view}`);
  await card(page, doc).locator('.pt-dk-open').first().click({ timeout: 30000 });
  await page.waitForSelector('.layer-doc .trv-ans-send', { state: 'attached', timeout: 15000 });
  await sleep(2000);
}
const onScreen = (page) => page.evaluate(() => {
  const text = (s) => document.querySelector(s)?.innerText?.replace(/\s+/g, ' ').trim() || '';
  const layer = document.querySelector('.layer-doc');
  return { path: location.pathname, layer: !!layer, secondQuestion: !!layer?.innerText.includes('version two'), versionLine: text('.layer-doc [class*="trv-round"]'), send: text('.layer-doc .trv-ans-send') };
});
async function remark(page, text) {
  await page.fill('.layer-doc .trv-ans-text', text);
  await page.click('.layer-doc .trv-ans-send');
  await sleep(3000);
}

async function scenario(name, title, steps, viewport = { width: 1440, height: 900 }) {
  const doc = await seed(title);
  const ui = await open(viewport, name);
  const say = async (label, extra) => {
    console.log(`[${name}] ${label}: ${JSON.stringify(extra ?? await onScreen(ui.page))}`);
    console.log(`[${name}]   requests: ${ui.log.splice(0).join(' | ')}`);
    await ui.shot(label);
  };
  try {
    await forYou(ui.page);
    await steps(ui.page, doc, say);
    await say('server', await serverView(doc));
    await forYou(ui.page);
    await sleep(6000);
    await say('card-still-there', { count: await card(ui.page, doc).count() });
  } catch (e) {
    console.log(`[${name}] FAILED ${e.message.split('\n')[0]}`);
    await say('failure');
  }
  await call('POST', `${doc.path}/archive`, {}, agent);
  await ui.context.close();
}

await scenario('A-sent-then-card', 'Trial A sent', async (page, doc, say) => {
  await openCard(page, doc);
  await say('v1-open');
  await remark(page, 'First remark, no choice.');
  await say('after-send');
  await nextVersion(doc);
  await forYou(page);
  await sleep(6000);
  await openCard(page, doc);
  await say('card-v2-opens');
  await remark(page, 'Second remark, no choice.');
  await say('after-second-send');
});

await scenario('B-left-then-card', 'Trial B left', async (page, doc, say) => {
  await openCard(page, doc);
  await say('v1-open');
  await forYou(page);
  await nextVersion(doc);
  await sleep(6000);
  await openCard(page, doc);
  await say('card-v2-opens');
  await remark(page, 'Remark after opening the card.');
  await say('after-send');
});

await scenario('C-stayed-open', 'Trial C stayed', async (page, doc, say) => {
  await openCard(page, doc);
  await page.fill('.layer-doc .trv-ans-text', 'Being written while the next version arrives.');
  await nextVersion(doc);
  await sleep(15000);
  await say('page-left-open-15s');
  await sleep(45000);
  await say('page-left-open-60s');
  await page.click('.layer-doc .trv-ans-send');
  await sleep(3000);
  await say('after-send');
});

await scenario('D-sent-v2-while-open', 'Trial D quick', async (page, doc, say) => {
  await openCard(page, doc);
  await page.fill('.layer-doc .trv-ans-text', 'First remark, no choice.');
  await page.click('.layer-doc .trv-ans-send');
  await sleep(6000);
  await nextVersion(doc);
  await say('after-send');
  await forYou(page);
  await sleep(6000);
  await openCard(page, doc);
  await say('card-v2-opens');
  await remark(page, 'Second remark, no choice.');
  await say('after-second-send');
});

await scenario('E-remark-not-sent', 'Trial E comment', async (page, doc, say) => {
  await openCard(page, doc);
  await call('POST', `/api/v3/ui/threads/${doc.tid}/decks/${doc.id}/remarks?round=1`, { body: 'Comment kept, not sent.' }, human());
  await sleep(10000);
  await forYou(page);
  await nextVersion(doc);
  await sleep(6000);
  await openCard(page, doc);
  await say('card-v2-opens');
});

await browser.close();
