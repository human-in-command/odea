// Own-process runner for guest.ts (#1741): keeps module singletons and retry timers isolated per case.
import { register } from 'node:module';
import { routeKey } from '../../../web/guest/guest-page-pure.ts';

register('./web-static-hooks.mjs', import.meta.url);

// The page pauses five seconds between retries: the tests run those pauses at 10 ms.
const realSetTimeout = globalThis.setTimeout;
globalThis.setTimeout = (fn, ms, ...args) => realSetTimeout(fn, Math.min(ms ?? 0, 10), ...args);


const PAGE_IDS = [
  'guest-can', 'guest-compose', 'guest-compose-error', 'guest-deposit', 'guest-deposit-cancel',
  'guest-deposit-content', 'guest-deposit-error', 'guest-deposit-file', 'guest-deposit-title', 'guest-doc',
  'guest-doc-close', 'guest-doc-content', 'guest-doc-files', 'guest-docs', 'guest-docs-list', 'guest-docs-title', 'guest-doc-title',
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

const ALLOWED = {
  read_write: ['read', 'write', 'ask', 'deposit a document', 'wait'],
  read_only: ['read', 'wait'],
  write_only: ['write', 'ask', 'deposit a document'],
  read_ask: ['read', 'ask', 'wait'],
};

async function runPage(c) {
  const allowedRoutes = c.matrixOf[c.mode];
  const token = `agt-${c.name.replace(/\W/g, '')}-${Math.random().toString(36).slice(2)}`;
  const calls = [];
  const sent = [];
  let refusals = 0;
  let stopped = false;
  let noticeSeen = false;
  const meFailures = [...(c.meFailures || [])];
  let mode = c.mode;
  let meCount = 0;
  const meta = { name: 'Guest', thread_id: 45, expires_on: '2099-01-01T00:00:00Z' };
  let closedNow = c.closed;
  const view = () => ({ thread: 45, subject: 'Sujet', permissions: mode, allowed: ALLOWED[mode],
    closed: closedNow, messages: c.messages || [], documents: [], documents_total: 0, last: 0, more_remaining: false,
    older: false, help: '' });
  const storage = new Map([['odea-guest-token', token]]);

  const elements = new Map();
  for (const id of PAGE_IDS) elements.set(id, fakeElement(id));
  for (const id of ['guest-entry', 'guest-closed', 'guest-thread', 'guest-notice', 'guest-doc', 'guest-deposit', 'guest-compose', 'guest-question']) {
    elements.get(id).hidden = true;
  }
  globalThis.document = {
    title: '', documentElement: { lang: '' }, body: { scrollHeight: 1000 },
    getElementById: (id) => elements.get(id) || byId.get(id) || null,
    querySelectorAll: () => [],
    createElement: () => fakeElement(''),
    createDocumentFragment: () => fakeElement(''),
  };
  const store = { getItem: (k) => storage.get(k) ?? null, setItem: (k, v) => storage.set(k, String(v)), removeItem: (k) => storage.delete(k) };
  globalThis.window = { innerHeight: 800, scrollY: 0, localStorage: store, scrollTo() {} };
  globalThis.FileReader = class {
    readAsDataURL() { setTimeout(() => { this.result = 'data:image/png;base64,ZmlsZQ=='; if (this.onload) this.onload(); }, 0); }
  };
  setGlobal('localStorage', store);
  setGlobal('navigator', { language: 'fr-FR' });
  setGlobal('location', { hash: '', pathname: '/guest' });
  setGlobal('history', { replaceState() {} });
  globalThis.fetch = async (url, opts = {}) => {
    if (!elements.get('guest-notice').hidden) noticeSeen = true;
    const headers = opts.headers || {};
    if (!url.startsWith('/api/v3/gateway')) {
      return reply({ lang: 'fr' });
    }
    if (headers['X-Odea-Gateway'] !== token || stopped) return new Promise(() => {});
    const method = opts.method || 'GET';
    const bare = url.replace('/api/v3/gateway', '').split('?')[0];
    const key = routeKey(method, bare);
    calls.push(key);
    if (key === 'GET /wait') await new Promise((r) => realSetTimeout(r, 15));
    if (key === ME) {
      meCount += 1;
      const failure = meFailures.shift();
      if (failure === '503') return reply({ why: 'Unavailable.' }, 503);
      if (failure === 'network') throw new TypeError('network down');
      return reply({ ...meta, permissions: mode });
    }
    if (key === WAIT && c.waitDenied) {
      refusals += 1;
      return reply({ error: 'gateway_permission_denied', why: 'Refused.' }, 403);
    }
    if (!c.matrixOf[mode].includes(key)) {
      refusals += 1;
      return reply({ error: 'gateway_permission_denied', why: 'Refused.' }, 403);
    }
    if (key === 'GET /thread' || key === 'GET /wait') return reply(view());
    if (key === 'GET /attachments/{id}') {
      return { ok: true, status: 200, json: async () => ({}), blob: async () => new Blob(['file']) };
    }
    if (key === MESSAGE && c.closeOnSend) {
      closedNow = true;
      return reply({ error: 'thread_closed', why: 'The thread is closed.' }, 409);
    }
    if (key === 'GET /documents/{id}') return reply({ title: 'd', content: 'c' });
    sent.push(key);
    return reply({});
  };

  await import(`../../../web/guest/guest.ts?run=${encodeURIComponent(token)}`);
  const wantCompose = [MESSAGE, DEPOSIT, ASK].some((r) => allowedRoutes.includes(r));
  const ready = () => calls.includes(ME)
    && (!allowedRoutes.includes(THREAD) || calls.includes(THREAD))
    && elements.get('guest-compose').hidden === !wantCompose
    && (!c.waitDenied || (meCount >= 2 && elements.get('guest-status').textContent !== ''));
  for (let i = 0; i < 400 && !ready(); i += 1) await settle5();
  await settleBrief();
  if (c.switchTo) mode = c.switchTo;

  const shown = (id) => !elements.get(id).hidden;
  if (c.sends.includes('text') && shown('guest-compose') && shown('guest-text') && !elements.get('guest-text').disabled) {
    elements.get('guest-text').value = 'bonjour';
    await elements.get('guest-compose').fire('submit');
  }
  const formBar = { deposit: null, question: null };
  if (c.sends.includes('deposit') && shown('guest-open-deposit') && !elements.get('guest-open-deposit').disabled) {
    await elements.get('guest-open-deposit').fire('click');
    formBar.deposit = { hiddenWhileOpen: elements.get('guest-compose').hidden };
    elements.get('guest-deposit-title').value = 'Titre';
    elements.get('guest-deposit-content').value = 'Corps';
    await elements.get('guest-deposit').fire('submit');
    formBar.deposit.backAfterSend = !elements.get('guest-compose').hidden;
  }
  if (c.sends.includes('question') && shown('guest-open-question') && !elements.get('guest-open-question').disabled) {
    await elements.get('guest-open-question').fire('click');
    formBar.question = { hiddenWhileOpen: elements.get('guest-compose').hidden };
    elements.get('guest-question-text').value = 'Une question ?';
    await elements.get('guest-question').fire('submit');
    formBar.question.backAfterSend = !elements.get('guest-compose').hidden;
  }
  if (c.switchTo) {
    for (let i = 0; i < 200 && !(meCount >= 2 && calls.includes(THREAD)); i += 1) await settle5();
  }
  await settleBrief();
  stopped = true;
  return { formBar, calls, sent, refusals, meCount, noticeSeen, threadShown: !elements.get('guest-thread').hidden,
    statusLine: elements.get('guest-status').textContent, text: elements.get('guest-text').value,
    textDisabled: elements.get('guest-text').disabled, composeError: elements.get('guest-compose-error').textContent,
    filesShown: countFiles(elements.get('guest-messages')) };
}

function countFiles(node) {
  let n = node.className === 'guest-file' ? 1 : 0;
  for (const child of node.children || []) n += countFiles(child);
  return n;
}

// Node exposes some of these as getters: they are replaced by define, not assignment.
function setGlobal(name, value) {
  Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
}

const byId = new Map();
function registerIds(node) {
  if (!node || typeof node !== 'object') return;
  const id = node.id || (node.attrs && node.attrs.id);
  if (id) byId.set(id, node);
  for (const child of node.children || []) registerIds(child);
}

const settleBrief = () => new Promise((r) => realSetTimeout(r, 20));
const settle5 = () => new Promise((r) => realSetTimeout(r, 5));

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
    append(...n) { el.children.push(...n); for (const c of n) registerIds(c); },
    prepend(n) { el.children.unshift(n); registerIds(n); },
    replaceChildren(...n) { el.children = n; },
    setAttribute(k, v) { el.attrs[k] = v; },
  };
  return el;
}

function reply(body, status = 200) {
  return Promise.resolve({ ok: status < 400, status, json: async () => body });
}


const c = JSON.parse(process.argv[2]);
const result = await runPage(c);
process.stdout.write(`${JSON.stringify(result)}\n`);
