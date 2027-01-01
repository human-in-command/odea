import { createRequire } from 'node:module';
import { mkdirSync } from 'node:fs';

const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE_PATH);
const base = process.argv[2];
const shots = process.env.SHOTS || 'shots';
const chromePath = process.env.CHROME_PATH || '/usr/bin/google-chrome';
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

const thread = await call('POST', '/api/v3/threads', { subject: 'Trial sessions of a thread', goal: 'trial', participants: ['admin@odea'], message: 'seed' }, agent);

const node = (sessionId, role, tool, state) => ({
  children: null, code: `c${sessionId}`, handle: `h${sessionId}`, hibernated: false,
  launcher: 'admin', launcher_human: true, level: 'basic', role, session_id: sessionId, state, tool, work_thread: null,
});
const answers = {
  open: { sessions: [node(11, 'Builder', 'claude-code', 'busy'), node(12, 'Reviewer', 'gemini', 'inactive')], ended: 2, hidden: 2, omitted: 0 },
  empty: { sessions: [], ended: 3, hidden: 0, omitted: 0 },
};
const labels = {
  en: { lead: 'Open sessions', none: 'No open session', hidden: '+2 hidden' },
  fr: { lead: 'Sessions ouvertes', none: 'Aucune session ouverte', hidden: '+2 masquées' },
};
const fails = [];
const check = (ok, message) => { if (!ok) fails.push(message); };
const covered = (locator) => locator.evaluate((el) => {
  const r = el.getBoundingClientRect();
  const hit = document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2);
  return !!hit && el.contains(hit);
});

const browser = await chromium.launch({ headless: true, executablePath: chromePath, args: ['--no-sandbox'] });
const viewports = [['computer', { width: 1440, height: 900 }], ['phone', { width: 390, height: 844 }]];

for (const [device, viewport] of viewports) {
  for (const theme of ['clair', 'sombre']) {
    for (const lang of ['en', 'fr']) {
      const name = `${device}-${theme}-${lang}`;
      const text = labels[lang];
      let answer = answers.open;
      let teamCalls = 0;
      const context = await browser.newContext({ viewport });
      await context.addInitScript(([t, l]) => {
        localStorage.setItem('odea.theme', t);
        localStorage.setItem('odea.lang', l);
      }, [theme, lang]);
      const page = await context.newPage();
      page.on('pageerror', (e) => fails.push(`${name} PAGEERROR ${e}`));
      await page.route('**/api/v3/ui/threads/*/team', (route) => {
        teamCalls += 1;
        route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answer) });
      });

      await page.goto(`${base}/ui`);
      await page.fill('#lock-code', CODE);
      await page.click('#lock-go');
      await page.waitForSelector('#app:not([hidden])');
      await page.goto(`${base}/threads/${thread.id}`);
      await page.waitForSelector('.thread-head');
      if (device === 'phone') await page.click('.thread-head .thread-title');

      const head = await page.locator('.thread-head').innerText();
      check(!/finished|terminée/.test(head), `${name}: the header still counts finished sessions`);
      check(!(await page.locator('.thread-head .th-delegations').count()), `${name}: the header still has the launched-sessions line`);

      const toggle = page.locator('.ppl-sessions button.ppl-group-title');
      await toggle.waitFor({ state: 'visible' });
      check(await covered(toggle), `${name}: the toggle is covered by another layer`);
      await sleep(1500);
      check(teamCalls === 0, `${name}: the route was read while the section is folded`);
      await page.screenshot({ path: `${shots}/${name}-1-folded.png` });

      await page.click('.ppl-sessions button.ppl-group-title');
      await page.waitForSelector('.ppl-sessions .ppl');
      check(teamCalls === 1, `${name}: the route was not read once on unfolding`);
      const rows = await page.locator('.ppl-sessions .ppl').count();
      check(rows === 2, `${name}: expected 2 open sessions, got ${rows}`);
      const body = await page.locator('.ppl-sessions').innerText();
      check(body.includes(text.lead), `${name}: missing the section title`);
      check(body.includes(text.hidden), `${name}: missing the hidden count`);
      check(!/finished|terminée/.test(body), `${name}: finished sessions are named or counted`);
      if (device === 'phone') {
        const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
        check(overflow <= 0, `${name}: horizontal scroll of ${overflow} px at 390 px`);
      }
      await page.screenshot({ path: `${shots}/${name}-2-open.png` });

      answer = answers.empty;
      await page.click('.ppl-sessions button.ppl-group-title');
      await page.click('.ppl-sessions button.ppl-group-title');
      await page.waitForSelector(`.ppl-sessions .ppl-empty:text-is("${text.none}")`);
      check(teamCalls === 2, `${name}: the route was not read again on unfolding`);
      check(await page.locator('.ppl-sessions .ppl').count() === 0, `${name}: a session row remains with none open`);
      await page.screenshot({ path: `${shots}/${name}-3-empty.png` });

      await context.close();
    }
  }
}

await browser.close();
if (fails.length) {
  console.error(fails.join('\n'));
  process.exit(1);
}
console.log(`thread sessions trial: ${viewports.length * 4} states checked, no failure`);
