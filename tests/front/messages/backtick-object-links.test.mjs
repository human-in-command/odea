// Pure unit and fake-DOM tests: Odea object links wrapped in single backticks render as
// clickable chips (refs-pure.js `resolveInlineCodeRef` + markdown-pure.js `parseMarkdownChunks`
// + messages.js `messageEl` rendering). Neither real browser nor network.
//
// COMMAND (from the repository root):
//   node --test tests/front/messages/backtick-object-links.test.mjs

import test, { after } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const R = await import(fileURLToPath(new URL('../../../web/js/core/refs-pure.js', import.meta.url)));
const M = await import(fileURLToPath(new URL('../../../web/js/composer/markdown-pure.js', import.meta.url)));
const I = await import(fileURLToPath(new URL('../../../web/js/i18n/i18n-pure.js', import.meta.url)));

const NOW = new Date(2026, 11, 8, 21, 30, 0);
const SAME_DAY = new Date(2026, 11, 8, 14, 5, 0).toISOString();

const RAW_REFS = {
  threads: {
    42: { title: 'Odea links: titles and full thread-scoped addresses' },
    99: { title: 'Other thread subject' },
  },
  messages: {
    101: {
      thread_id: 42,
      thread_title: 'Odea links: titles and full thread-scoped addresses',
      author: 'agora-claude',
      created_at: SAME_DAY,
    },
    102: {
      thread_id: 42,
      thread_title: 'Odea links: titles and full thread-scoped addresses',
      author: 'agora-gemini',
      created_at: SAME_DAY,
    },
  },
  documents: {
    3: {
      thread_id: 42,
      thread_title: 'Odea links: titles and full thread-scoped addresses',
      title: 'Link specification',
    },
  },
  decks: {
    17: {
      thread_id: 42,
      thread_title: 'Odea links: titles and full thread-scoped addresses',
      title: 'Unified spec',
    },
    '42/17': {
      thread_id: 42,
      thread_title: 'Odea links: titles and full thread-scoped addresses',
      title: 'Unified spec',
    },
  },
};

function checkedStore(texts = []) {
  const s = R.createRefsStore();
  R.mergeRefs(s, RAW_REFS, texts);
  return s;
}

test('all four Odea object link kinds in single backticks resolve identically to bare links (without label)', () => {
  I.setAppLanguage('fr');
  const cases = [
    '[[thread:42]]',
    '[[msg:42/101]]',
    '[[doc:42/3]]',
    '[[doc:42/17]]',
    '[[card:42/102]]',
  ];
  for (const raw of cases) {
    const bare = R.splitRefs(raw, RAW_REFS, NOW)[0];
    const fromCode = R.resolveInlineCodeRef(raw, RAW_REFS, NOW);
    assert.deepEqual(fromCode, bare, `mismatch for ${raw}`);
  }
});

test('all four Odea object link kinds in single backticks resolve identically to bare links (with label)', () => {
  I.setAppLanguage('fr');
  const cases = [
    ['[[thread:42|Main thread]]', 'Main thread', '/threads/42'],
    ['[[msg:42/101|the launch]]', 'the launch', '/threads/42#m101'],
    ['[[doc:42/3|Link spec]]', 'Link spec', '/threads/42/doc/d3'],
    ['[[doc:42/17|Unified spec]]', 'Unified spec', '/threads/42/doc/t17'],
    ['[[card:42/102|the decision]]', 'the decision', '/threads/42#m102'],
  ];
  for (const [raw, expectedLabel, expectedPath] of cases) {
    const bare = R.splitRefs(raw, RAW_REFS, NOW)[0];
    const fromCode = R.resolveInlineCodeRef(raw, RAW_REFS, NOW);
    assert.deepEqual(fromCode, bare, `mismatch for ${raw}`);
    assert.equal(fromCode.text, expectedLabel);
    assert.equal(fromCode.ref.path, expectedPath);
    assert.ok(fromCode.ref.title.length > 0, `expected object title tooltip for ${raw}`);
  }
});

test('unchecked screens (e.g. .md attachments) fall back to clickable titleless chips identically to bare links', () => {
  const cases = [
    '[[thread:42]]',
    '[[msg:42/101]]',
    '[[doc:42/3]]',
    '[[card:42/102]]',
    '[[msg:42/101|launch]]',
  ];
  for (const raw of cases) {
    const bare = R.splitRefs(raw, null, NOW)[0];
    const fromCode = R.resolveInlineCodeRef(raw, null, NOW);
    assert.deepEqual(fromCode, bare, `fallback mismatch for ${raw}`);
  }
});

test('unresolved, thread-mismatched and malformed references stay code (return null)', () => {
  const store = checkedStore([
    '`[[thread:999]]`',
    '`[[msg:42/999|secret]]`',
    '`[[doc:42/999]]`',
    '`[[card:42/999]]`',
  ]);
  for (const raw of [
    // Server-checked missing (unknown or inaccessible)
    '[[thread:999]]',
    '[[msg:42/999|secret]]',
    '[[doc:42/999]]',
    '[[card:42/999]]',
    // Thread mismatch
    '[[msg:99/101]]',
    '[[doc:99/3]]',
    '[[doc:99/17]]',
    '[[card:99/102]]',
    // Malformed syntax
    '[[thread:42/1]]',
    '[[msg:0]]',
    '[[msg:42/0]]',
    '[[msg:0/101]]',
    '[[msg:abc]]',
    '[[bogus:42]]',
    '[[thread:42|]]',
    '',
  ]) {
    assert.equal(R.resolveInlineCodeRef(raw, store, NOW), null, `expected null for ${JSON.stringify(raw)}`);
  }
});

test('inline code spans with text beside the link or multiple links stay code', () => {
  for (const raw of [
    'see [[thread:42]]',
    '[[thread:42]] please',
    'odea write 42 [[thread:42]]',
    '[[thread:42]] [[msg:42/101]]',
    ' [[thread:42]] ',
    '[[thread:42]]\n',
  ]) {
    assert.equal(R.resolveInlineCodeRef(raw, RAW_REFS, NOW), null, `expected null for ${JSON.stringify(raw)}`);
  }
});

test('issue numbers and plain non-bracketed forms in backticks stay code', () => {
  for (const raw of [
    '#416',
    '#431',
    'PR #416',
    'agora#416',
    'msg 101',
    'message #101',
    'thread 42',
    'thread #42',
    'fil 42',
    'doc #3',
  ]) {
    assert.equal(R.resolveInlineCodeRef(raw, RAW_REFS, NOW), null, `expected null for ${JSON.stringify(raw)}`);
  }
});

test('fenced code blocks stay literal fence chunks and never enter inline link parsing', () => {
  const md = [
    'See `[[thread:42]]` and `#416`.',
    '',
    '```',
    '[[thread:42]]',
    '`[[msg:42/101]]`',
    '```',
    '',
    '```markdown',
    '`[[doc:42/3|spec]]`',
    '```',
  ].join('\n');

  const chunks = M.parseMarkdownChunks(md);
  assert.deepEqual(chunks, [
    { type: 'blocks', lines: ['See `[[thread:42]]` and `#416`.', ''] },
    { type: 'fence', language: '', content: '[[thread:42]]\n`[[msg:42/101]]`' },
    { type: 'blocks', lines: [''] },
    { type: 'fence', language: 'markdown', content: '`[[doc:42/3|spec]]`' },
  ]);
});

const APP_JS = fileURLToPath(new URL('../../../web/js/app.js', import.meta.url));
const MESSAGES_JS = fileURLToPath(new URL('../../../web/js/messages/messages.js', import.meta.url));

class FakeNode {
  constructor(doc, tag) {
    this.ownerDocument = doc;
    this.tagName = tag.startsWith('#') ? tag : tag.toUpperCase();
    this.nodeType = tag === '#text' ? 3 : tag === '#document' ? 9 : tag === '#document-fragment' ? 11 : 1;
    this.childNodes = [];
    this.parentNode = null;
    this.attributes = {};
    this.data = '';
    this.style = { setProperty() {}, removeProperty() {} };
  }
  get className() { return this.attributes.class || ''; }
  set className(v) { this.setAttribute('class', String(v)); }
  get classList() {
    const node = this;
    const names = () => node.className.split(/\s+/).filter(Boolean);
    const write = (all) => { node.className = all.join(' '); };
    return {
      add: (...cls) => { const all = names(); write(all.concat(cls.filter((c) => !all.includes(c)))); },
      remove: (...cls) => { write(names().filter((c) => !cls.includes(c))); },
      contains: (c) => names().includes(c),
      toggle: (c, force) => {
        const all = names();
        const on = force === undefined ? !all.includes(c) : !!force;
        write(on ? all.concat(all.includes(c) ? [] : [c]) : all.filter((n) => n !== c));
        return on;
      },
    };
  }
  get dataset() {
    const node = this;
    const attr = (k) => 'data-' + String(k).replace(/[A-Z]/g, (c) => '-' + c.toLowerCase());
    return new Proxy({}, {
      get: (_t, k) => node.getAttribute(attr(k)),
      set: (_t, k, v) => { node.setAttribute(attr(k), String(v)); return true; },
      has: (_t, k) => node.hasAttribute(attr(k)),
    });
  }
  getAttribute(name) {
    const key = Object.keys(this.attributes).find((k) => k.toLowerCase() === String(name).toLowerCase());
    return key === undefined ? null : this.attributes[key];
  }
  setAttribute(name, value) { this.attributes[name] = String(value); }
  hasAttribute(name) { return this.getAttribute(name) !== null; }
  get textContent() { return this.nodeType === 3 ? this.data : this.childNodes.map((c) => c.textContent).join(''); }
  set textContent(v) {
    this.childNodes = [];
    if (v !== null && v !== undefined && v !== '') {
      this.appendChild(this.ownerDocument.createTextNode(String(v)));
    }
  }
  get firstChild() { return this.childNodes[0] || null; }
  get nextSibling() {
    const p = this.parentNode;
    return p ? p.childNodes[p.childNodes.indexOf(this) + 1] || null : null;
  }
  insertBefore(node, ref) {
    if (node.nodeType === 11) {
      for (const c of [...node.childNodes]) this.insertBefore(c, ref);
      return node;
    }
    if (node.parentNode) node.parentNode.removeChild(node);
    const i = ref === null ? -1 : this.childNodes.indexOf(ref);
    if (i < 0) this.childNodes.push(node); else this.childNodes.splice(i, 0, node);
    node.parentNode = this;
    return node;
  }
  appendChild(node) { return this.insertBefore(node, null); }
  append(...nodes) {
    for (const n of nodes) this.appendChild(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n);
  }
  removeChild(node) {
    const i = this.childNodes.indexOf(node);
    if (i >= 0) { this.childNodes.splice(i, 1); node.parentNode = null; }
    return node;
  }
  replaceChildren(...nodes) {
    while (this.firstChild) this.removeChild(this.firstChild);
    this.append(...nodes);
  }
  after(...nodes) {
    if (!this.parentNode) return;
    const ref = this.nextSibling;
    for (const n of nodes) {
      this.parentNode.insertBefore(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n, ref);
    }
  }
  before(...nodes) {
    if (!this.parentNode) return;
    for (const n of nodes) {
      this.parentNode.insertBefore(typeof n === 'string' ? this.ownerDocument.createTextNode(n) : n, this);
    }
  }
  replaceWith(...nodes) {
    if (!this.parentNode) return;
    this.before(...nodes);
    this.parentNode.removeChild(this);
  }
  remove() { if (this.parentNode) this.parentNode.removeChild(this); }
  addEventListener() {}
  removeEventListener() {}
  closest(sel) {
    const cls = sel.startsWith('.') ? sel.slice(1) : null;
    for (let n = this; n; n = n.parentNode) {
      if (n.nodeType === 1 && cls && n.classList.contains(cls)) return n;
    }
    return null;
  }
  querySelectorAll(tag) {
    const want = tag.toUpperCase();
    const out = [];
    const walk = (node) => {
      for (const c of node.childNodes) {
        if (c.nodeType === 1 && c.tagName === want) out.push(c);
        walk(c);
      }
    };
    walk(this);
    return out;
  }
  querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
}

class FakeDocument extends FakeNode {
  constructor() {
    super(null, '#document');
    this.ownerDocument = this;
    this.documentElement = this.createElement('html');
    this.head = this.createElement('head');
    this.body = this.createElement('body');
    this.documentElement.append(this.head, this.body);
  }
  createElement(tag) { return new FakeNode(this, tag); }
  createElementNS(_ns, tag) { return new FakeNode(this, tag); }
  createTextNode(data) { const n = new FakeNode(this, '#text'); n.data = String(data); return n; }
  createDocumentFragment() { return new FakeNode(this, '#document-fragment'); }
  querySelector() { return new FakeNode(this, 'div'); }
  querySelectorAll() { return []; }
}

const GLOBALS = ['window', 'document', 'Node', 'Element', 'DOMParser', 'addEventListener', 'matchMedia',
  'getComputedStyle', 'location', 'history', 'fetch', 'localStorage', 'CustomEvent', 'setInterval'];

function installWorld() {
  const saved = GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  const timers = new Set();
  const nativeSetInterval = globalThis.setInterval;
  const doc = new FakeDocument();
  globalThis.window = globalThis;
  globalThis.document = doc;
  globalThis.Node = FakeNode;
  globalThis.Element = FakeNode;
  globalThis.DOMParser = class { parseFromString(text) { return text; } };
  globalThis.addEventListener = () => {};
  globalThis.matchMedia = () => ({ matches: false, addEventListener() {}, addListener() {} });
  globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.history = { replaceState() {}, pushState() {} };
  globalThis.fetch = () => new Promise(() => {});
  globalThis.localStorage = { getItem: () => null, setItem() {}, removeItem() {} };
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.setInterval = (fn, ms, ...args) => {
    const t = nativeSetInterval(fn, ms, ...args);
    t.unref();
    timers.add(t);
    return t;
  };
  return {
    restore() {
      for (const t of timers) clearInterval(t);
      for (const [name, d] of saved) {
        if (d) Object.defineProperty(globalThis, name, d);
        else delete globalThis[name];
      }
    },
  };
}

let world = null;
after(() => { if (world) world.restore(); });

test('messageEl renders resolved backtick object links as <a> chips while leaving plain code and fences as <code>/<pre>', async () => {
  world = installWorld();
  await import(APP_JS);
  const { messageEl, rememberRefs } = await import(MESSAGES_JS);

  const content = [
    'See `[[thread:42]]`, `#416`, and `[[thread:999]]`.',
    '',
    '```',
    '[[thread:42]]',
    '`[[msg:42/101]]`',
    '```',
  ].join('\n');

  rememberRefs(RAW_REFS, [content]);
  const card = messageEl({
    id: 500,
    thread_id: 42,
    kind: 'message',
    author: { agent_type: 'claude-code', name: 'dev-claude' },
    created_at: SAME_DAY,
    content,
  }, new Map());

  const links = card.querySelectorAll('a').map((a) => a.getAttribute('href'));
  assert.ok(links.includes('/threads/42'), 'expected clickable /threads/42 chip for `[[thread:42]]`');
  assert.equal(links.filter((h) => h === '/threads/42').length, 1, 'fenced block must not produce <a>');

  const codes = card.querySelectorAll('code').map((c) => c.textContent);
  assert.ok(codes.includes('#416'), 'plain inline code #416 must stay <code>');
  assert.ok(codes.includes('[[thread:999]]'), 'unresolved backtick ref must stay <code>');

  const pres = card.querySelectorAll('pre');
  assert.equal(pres.length, 1, 'expected one fenced <pre> block');
  assert.equal(pres[0].querySelectorAll('a').length, 0, 'fenced <pre> must contain no <a> link');
});

test('bold, italic, links and code cut over two quoted lines are still rendered', async () => {
  const { renderText } = await import(MESSAGES_JS);
  const source = '> **first\n> second** then *third\n> fourth* and [a\n> link](https://odea.test/x) `co\n> de`';
  const host = document.createElement('div');
  host.append(...renderText(source));
  for (const tag of ['strong', 'em', 'a', 'code']) assert.equal(host.querySelectorAll(tag).length, 1, tag);
  assert.doesNotMatch(host.textContent, /[*`\[\]]/);
});
