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

const forYou = async (page) => {
  if (page.viewportSize().width > 600) return page.click('.tab[data-view="pourtoi"]');
  for (let i = 0; i < 3 && await page.locator('.layer-doc').isVisible(); i++) {
    await page.evaluate(() => { history.pushState(null, '', '/'); dispatchEvent(new PopStateEvent('popstate')); });
    await sleep(800);
  }
};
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
const answers = async (page) => {
  const button = page.locator('.layer-doc .trv-m-answers');
  if (await button.count() && !(await page.locator('.layer-doc .trv-ans-send').isVisible())) { await button.first().click(); await sleep(800); }
};
const onScreen = (page) => page.evaluate(() => {
  const text = (s) => document.querySelector(s)?.innerText?.replace(/\s+/g, ' ').trim() || '';
  const layer = document.querySelector('.layer-doc');
  return { path: location.pathname, layer: !!layer, secondQuestion: !!layer?.innerText.includes('version two'), versionLine: text('.layer-doc [class*="trv-round"]'), send: text('.layer-doc .trv-ans-send'), underSend: text('.layer-doc .trv-ans-outcome'), field: layer?.querySelector('.trv-ans-text')?.value || '' };
});
async function remark(page, text) {
  await answers(page);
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

for (const [device, viewport] of [['computer', { width: 1440, height: 900 }], ['phone', { width: 390, height: 844 }]]) {
  await scenario(`${device}-left-then-card`, `Left ${device}`, async (page, doc, say) => {
    await openCard(page, doc);
    await forYou(page);
    await nextVersion(doc);
    await sleep(6000);
    await openCard(page, doc);
    await say('card-v2-opens');
    await remark(page, 'Remark after opening the card.');
    await say('after-send');
  }, viewport);
  await scenario(`${device}-stayed-open`, `Stayed ${device}`, async (page, doc, say) => {
    await openCard(page, doc);
    await answers(page);
    await page.fill('.layer-doc .trv-ans-text', 'Written on version one.');
    await nextVersion(doc);
    await page.click('.layer-doc .trv-ans-send');
    await sleep(3000);
    await answers(page);
    await say('first-send-refused');
    await say('server-after-refusal', await serverView(doc));
    await page.click('.layer-doc .trv-ans-outcome button');
    await sleep(3000);
    await answers(page);
    await say('new-version-text-kept');
    await page.click('.layer-doc .trv-ans-send');
    await sleep(3000);
    await say('after-send');
  }, viewport);
  await scenario(`${device}-keep-older`, `Older ${device}`, async (page, doc, say) => {
    await openCard(page, doc);
    await answers(page);
    await page.fill('.layer-doc .trv-ans-text', 'Meant for version one.');
    await nextVersion(doc);
    await page.click('.layer-doc .trv-ans-send');
    await sleep(3000);
    await answers(page);
    await page.click('.layer-doc .trv-ans-send');
    await sleep(3000);
    await say('second-send');
  }, viewport);
}

await browser.close();
