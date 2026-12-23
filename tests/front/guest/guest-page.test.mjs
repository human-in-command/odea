// The guest page follows the guest's rights (#1741). The table below is written out here,
// from the server's matrix (gateway API guide, section 7), not read from the page module.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { register } from 'node:module';
import { callAllowed, guestPageView, routeKey } from '../../../web/guest/guest-page-pure.js';

// The elements the page script looks up: the page must have each of them.
const PAGE_IDS = [
  'guest-can', 'guest-compose', 'guest-compose-error', 'guest-deposit', 'guest-deposit-cancel',
  'guest-deposit-content', 'guest-deposit-error', 'guest-deposit-file', 'guest-deposit-title', 'guest-doc',
  'guest-doc-close', 'guest-doc-content', 'guest-docs', 'guest-docs-list', 'guest-docs-title', 'guest-doc-title',
  'guest-enter', 'guest-entry', 'guest-entry-error', 'guest-help-agent', 'guest-messages', 'guest-notice',
  'guest-open-deposit', 'guest-open-question', 'guest-question', 'guest-question-cancel', 'guest-question-error',
  'guest-question-text', 'guest-send', 'guest-status', 'guest-subject', 'guest-text', 'guest-who',
  'guest-older', 'guest-closed', 'guest-thread',
];

const ME = 'GET /me';
const ACTIVATE = 'POST /activate';
const THREAD = 'GET /thread';
const DOCUMENT = 'GET /documents/{id}';
const WAIT = 'GET /wait';
const MESSAGE = 'POST /messages';
const ASK = 'POST /ask';
const DEPOSIT = 'POST /documents';

// The routes the server accepts per mode, written out from the matrix of the API guide.
const MATRIX = {
  read_write: [THREAD, DOCUMENT, WAIT, MESSAGE, ASK, DEPOSIT],
  read_only: [THREAD, DOCUMENT, WAIT],
  write_only: [MESSAGE, ASK, DEPOSIT],
  read_ask: [THREAD, DOCUMENT, WAIT, ASK],
};
// The capabilities the server sends in `allowed`, per mode.
const ALLOWED = {
  read_write: ['read', 'write', 'ask', 'deposit a document', 'wait'],
  read_only: ['read', 'wait'],
  write_only: ['write', 'ask', 'deposit a document'],
  read_ask: ['read', 'ask', 'wait'],
};

test('the page keys calls by method, path without query, and document id', () => {
  assert.equal(routeKey('get', '/thread?after=12'), 'GET /thread');
  assert.equal(routeKey('GET', '/documents/42'), 'GET /documents/{id}');
  assert.equal(routeKey('POST', '/documents'), 'POST /documents');
  assert.equal(callAllowed(['GET /thread'], 'GET', '/thread?after=0'), true);
  assert.equal(callAllowed(['GET /thread'], 'POST', '/messages'), false);
});

test('each known mode shows what its rights allow, and nothing more', () => {
  const expect = {
    read_write: { read: true, wait: true, write: true, deposit: true, ask: true, notice: '' },
    read_only: { read: true, wait: true, write: false, deposit: false, ask: false, notice: 'guest.notice_read_only' },
    write_only: { read: false, wait: false, write: true, deposit: true, ask: true, notice: 'guest.notice_write_only' },
    read_ask: { read: true, wait: true, write: false, deposit: false, ask: true, notice: 'guest.notice_read_ask' },
  };
  for (const [mode, want] of Object.entries(expect)) {
    for (const closed of [false, true]) {
      const v = guestPageView({ permissions: mode, allowed: ALLOWED[mode], closed });
      const got = { read: v.read, wait: v.wait, write: v.write, deposit: v.deposit, ask: v.ask, notice: v.notice };
      assert.deepEqual(got, want, `${mode} (closed: ${closed})`);
      assert.equal(v.writeEnabled, want.write && !closed, `${mode} write enabled`);
      assert.equal(v.depositEnabled, want.deposit && !closed, `${mode} deposit enabled`);
      assert.equal(v.askEnabled, want.ask && !closed, `${mode} ask enabled`);
    }
  }
});

test('no mode lets the page call a route its rights refuse, open or closed thread', () => {
  for (const mode of Object.keys(MATRIX)) {
    for (const closed of [false, true]) {
      const v = guestPageView({ permissions: mode, closed });
      for (const route of v.calls) {
        if (route === ME || route === ACTIVATE) continue;
        assert.ok(MATRIX[mode].includes(route), `${mode} may not call ${route}`);
      }
      for (const route of MATRIX[mode]) {
        assert.ok(v.calls.includes(route), `${mode} should call ${route}`);
      }
    }
  }
});

test('a mode the page does not know follows allowed, and shows one sentence without it', () => {
  const followed = guestPageView({ permissions: 'future_mode', allowed: ['read', 'wait'] });
  assert.equal(followed.read, true);
  assert.equal(followed.wait, true);
  assert.equal(followed.write, false);
  assert.deepEqual(followed.calls.slice().sort(), [ACTIVATE, ME, THREAD, DOCUMENT, WAIT].sort());

  const nothing = guestPageView({ permissions: 'future_mode' });
  assert.deepEqual(nothing.calls.slice().sort(), [ACTIVATE, ME].sort());
  assert.equal(nothing.notice, 'guest.notice_unknown');
  assert.equal(nothing.read, false);
  assert.equal(nothing.write, false);

  const emptyList = guestPageView({ permissions: 'read_write', allowed: ['weird'] });
  assert.equal(emptyList.read, false);
  assert.equal(emptyList.notice, 'guest.notice_unknown');
});

test('a known mode without allowed uses its matrix, as after a reload', () => {
  const v = guestPageView({ permissions: 'read_only', allowed: null });
  assert.equal(v.read, true);
  assert.equal(v.write, false);
});

test('the help lists only what the guest may do', () => {
  assert.deepEqual(guestPageView({ permissions: 'read_only' }).helpKeys, ['guest.help_can_read']);
  assert.deepEqual(guestPageView({ permissions: 'write_only' }).helpKeys,
    ['guest.help_can_write', 'guest.help_can_deposit', 'guest.help_can_ask']);
  assert.deepEqual(guestPageView({ permissions: 'read_ask' }).helpKeys, ['guest.help_can_read', 'guest.help_can_ask']);
});

test('the page never sends a route its rights refuse, when it runs in a browser-like page', async () => {
  // Drives the real guest.js against a fake server that enforces the matrix above.
  register('./web-static-hooks.mjs', import.meta.url);
  const cases = [
    { name: 'read_write', mode: 'read_write', closed: false, sends: ['text', 'deposit', 'question'] },
    { name: 'read_write closed', mode: 'read_write', closed: true, sends: [] },
    { name: 'read_only', mode: 'read_only', closed: false, sends: [] },
    { name: 'write_only', mode: 'write_only', closed: false, sends: ['text', 'deposit', 'question'] },
    { name: 'read_ask', mode: 'read_ask', closed: false, sends: ['question'] },
  ];
  for (const c of cases) {
    const result = await runPage(c, MATRIX[c.mode]);
    const refused = result.calls.filter((r) => !MATRIX[c.mode].includes(r) && r !== ME);
    assert.deepEqual(refused, [], `${c.name}: calls the server refused`);
    assert.equal(result.refusals, 0, `${c.name}: refusals received`);
    if (c.mode === 'read_only') assert.equal(result.sent.length, 0, 'read_only sends nothing');
    if (c.mode === 'write_only') assert.ok(!result.calls.includes(THREAD), 'write_only never reads the thread');
  }
});

test('a write-only guest learns that the thread is closed at the first refused send', async () => {
  register('./web-static-hooks.mjs', import.meta.url);
  const result = await runPage({ name: 'write_only closes', mode: 'write_only', closed: undefined,
    sends: ['text'], closeOnSend: true }, MATRIX.write_only);
  assert.equal(result.calls.includes(THREAD), false, 'no thread is read');
  assert.equal(result.text, 'bonjour', 'the typed text stays in place');
  assert.equal(result.textDisabled, true, 'the writing area is disabled');
  assert.equal(result.status, 'The thread is closed.', 'the reason is shown');
});

test('a rights change during a run redraws once: one more read of /gateway/me, no loop', async () => {
  register('./web-static-hooks.mjs', import.meta.url);
  // The guest is write-only, then the operator switches the access to read-only: the send is
  // refused once, /gateway/me is read once more, and the thread is read from then on.
  const result = await runPage({ name: 'switch', mode: 'write_only', closed: false,
    sends: ['text'], switchTo: 'read_only' }, MATRIX.write_only);
  assert.equal(result.refusals, 1, 'one refused send');
  assert.equal(result.meCount, 2, 'the rights are read again exactly once');
  assert.ok(result.calls.includes(THREAD), 'the thread is read once the rights allow it');
});

// Runs guest.js once with a token, lets it start, and performs the actions the mode allows.
async function runPage(c, allowedRoutes) {
  const token = `agt-${c.name.replace(/\W/g, '')}-${Math.random().toString(36).slice(2)}`;
  const calls = [];
  const sent = [];
  let refusals = 0;
  let stopped = false;
  // The server's mode can change during a run (c.switchTo), as when an operator changes the rights.
  let mode = c.mode;
  let meCount = 0;
  const meta = { name: 'Guest', thread_id: 45, expires_on: '2099-01-01T00:00:00Z' };
  let closedNow = c.closed;
  const view = () => ({ thread: 45, subject: 'Sujet', permissions: mode, allowed: ALLOWED[mode],
    closed: closedNow, messages: [], documents: [], documents_total: 0, last: 0, more_remaining: false,
    older: false, help: '' });
  const storage = new Map([['odea-guest-token', token]]);

  const elements = new Map();
  for (const id of PAGE_IDS) elements.set(id, fakeElement(id));
  globalThis.document = {
    title: '', documentElement: { lang: '' }, body: { scrollHeight: 1000 },
    getElementById: (id) => elements.get(id) || null,
    querySelectorAll: () => [],
    createElement: () => fakeElement(''),
    createDocumentFragment: () => fakeElement(''),
  };
  const store = { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) };
  globalThis.window = { innerHeight: 800, scrollY: 0, localStorage: store, scrollTo() {} };
  setGlobal('localStorage', store);
  setGlobal('navigator', { language: 'fr-FR' });
  setGlobal('location', { hash: '', pathname: '/guest' });
  setGlobal('history', { replaceState() {} });
  globalThis.fetch = async (url, opts = {}) => {
    const headers = opts.headers || {};
    if (!url.startsWith('/api/v3/gateway')) {
      return reply({ lang: 'fr' });
    }
    if (headers['X-Odea-Gateway'] !== token || stopped) return new Promise(() => {});
    const method = opts.method || 'GET';
    const bare = url.replace('/api/v3/gateway', '').split('?')[0];
    const key = routeKey(method, bare);
    calls.push(key);
    if (key === 'GET /wait') await new Promise((r) => setTimeout(r, 15));
    if (key === ME) {
      meCount += 1;
      return reply({ ...meta, permissions: mode });
    }
    if (!MATRIX[mode].includes(key)) {
      refusals += 1;
      return reply({ error: 'gateway_permission_denied', why: 'Refused.' }, 403);
    }
    if (key === 'GET /thread' || key === 'GET /wait') return reply(view());
    if (key === MESSAGE && c.closeOnSend) {
      closedNow = true;
      return reply({ error: 'thread_closed', why: 'The thread is closed.' }, 409);
    }
    if (key === 'GET /documents/{id}') return reply({ title: 'd', content: 'c' });
    sent.push(key);
    return reply({});
  };

  // Load the real page script; each run gets a fresh module instance.
  await import(`../../../web/guest/guest.js?run=${encodeURIComponent(token)}`);
  await settle();
  // The operator changes the access while the page is open.
  if (c.switchTo) mode = c.switchTo;

  const shown = (id) => !elements.get(id).hidden;
  if (c.sends.includes('text') && shown('guest-compose') && shown('guest-text') && !elements.get('guest-text').disabled) {
    elements.get('guest-text').value = 'bonjour';
    await elements.get('guest-compose').fire('submit');
  }
  if (c.sends.includes('deposit') && shown('guest-open-deposit') && !elements.get('guest-open-deposit').disabled) {
    await elements.get('guest-open-deposit').fire('click');
    elements.get('guest-deposit-title').value = 'Titre';
    elements.get('guest-deposit-content').value = 'Corps';
    await elements.get('guest-deposit').fire('submit');
  }
  if (c.sends.includes('question') && shown('guest-open-question') && !elements.get('guest-open-question').disabled) {
    await elements.get('guest-open-question').fire('click');
    elements.get('guest-question-text').value = 'Une question ?';
    await elements.get('guest-question').fire('submit');
  }
  await settle();
  stopped = true;
  return { calls, sent, refusals, meCount, text: elements.get('guest-text').value,
    textDisabled: elements.get('guest-text').disabled, status: elements.get('guest-compose-error').textContent };
}

// Node exposes some of these as getters: they are replaced by define, not assignment.
function setGlobal(name, value) {
  Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
}

const settle = () => new Promise((r) => setTimeout(r, 60));

function fakeElement(id) {
  const listeners = {};
  const el = {
    id, hidden: false, disabled: false, value: '', textContent: '', className: '', open: false, files: [],
    dataset: {}, children: [], attrs: {},
    style: {},
    addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
    async fire(type) {
      const ev = { preventDefault() {}, ctrlKey: false, metaKey: false, key: '' };
      for (const fn of listeners[type] || []) await fn(ev);
    },
    focus() {}, scrollIntoView() {}, reset() {}, requestSubmit() {},
    append(...n) { el.children.push(...n); },
    prepend(n) { el.children.unshift(n); },
    replaceChildren(...n) { el.children = n; },
    setAttribute(k, v) { el.attrs[k] = v; },
  };
  return el;
}

function reply(body, status = 200) {
  return Promise.resolve({ ok: status < 400, status, json: async () => body });
}
