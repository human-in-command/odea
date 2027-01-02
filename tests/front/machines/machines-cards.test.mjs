import assert from 'node:assert/strict';
import { afterEach, beforeEach, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const P = await import(STATIC + 'js/machines/machines-pure.ts');
const CP = await import(STATIC + 'js/machines/machines-cards-pure.ts');

let n = 0; let echecs = 0;
function cas(nom, f) {
  n += 1;
  try { f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

cas('initials: first two words including digits; single word, its first two letters', () => {
  assert.equal(P.sessionInitials('Expert UX UI Odea'), 'EU');
  assert.equal(P.sessionInitials('Lot 617'), 'L6');
  assert.equal(P.sessionInitials('Support INC23 — plateforme'), 'SI');
  assert.equal(P.sessionInitials('cupuk'), 'CU');
  assert.equal(P.sessionInitials('Média'), 'MÉ');
  assert.equal(P.sessionInitials(''), '?');
  assert.equal(P.sessionInitials(null), '?');
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);

class FakeNode {
  constructor(tag = '') {
    this.tagName = tag.toUpperCase();
    this.nodeType = tag ? 1 : 3;
    this.children = [];
    this.listeners = {};
    this.attrs = {};
    this.dataset = {};
    this.style = { setProperty: () => {} };
    this.className = '';
    this.value = '';
    this.own = '';
  }
  get textContent() { return this.own + this.children.map((child) => child.textContent).join(''); }
  set textContent(value) { this.own = String(value); this.children = []; }
  appendChild(child) { this.children.push(child); return child; }
  append(...nodes) {
    for (const node of nodes) if (node != null) this.appendChild(typeof node === 'string' ? textNode(node) : node);
  }
  replaceChildren(...nodes) { this.own = ''; this.children = []; this.append(...nodes); }
  setAttribute(name, value) { this.attrs[name] = String(value); if (name === 'disabled') this.disabled = true; }
  getAttribute(name) { return name in this.attrs ? this.attrs[name] : null; }
  removeAttribute(name) { delete this.attrs[name]; }
  addEventListener(type, listener) { this.listeners[type] = listener; }
  async click() { return this.disabled ? undefined : await this.listeners.click({ stopPropagation: () => {} }); }
  remove() {}
  select() {}
  setSelectionRange() {}
}
const textNode = (text) => Object.assign(new FakeNode(), { own: String(text) });
const all = (node, keep) => [...(keep(node) ? [node] : []), ...node.children.flatMap((child) => all(child, keep))];
const byClass = (node, name) => all(node, (one) => one.className.split(' ').includes(name));

const GLOBALS = ['document', 'window', 'Node', 'localStorage', 'navigator', 'fetch', 'addEventListener', 'dispatchEvent', 'getComputedStyle', 'setInterval', 'clearInterval'];

function sampleCard({ health = 'live', linger, withUpdate = false } = {}) {
  const host = {
    id: 1,
    machine: 'box1',
    mine: true,
    linger,
    connector: { alive: health === 'live' },
    sessions: [],
    installations: withUpdate ? [{ tool: 'codex', version: '0.98.0', available_version: '0.99.0', state: 'confirmed' }] : [],
    inventory: { tools: [], roots: [] },
    repositories: [],
  };
  return {
    column: { id: 1, name: 'box1', mine: true, owner: null, health, host, token: null, unread: [] },
    items: [],
    consents: [],
    decisions: 0,
  };
}

function sampleContext() {
  return {
    marks: () => null,
    getPendingGroups: () => [],
    getBulkError: () => null,
    getFocusedKey: () => null,
    getView: () => ({ openRights: {}, rightSearch: {} }),
    show: () => {},
    reload: async () => {},
    connectView: {},
  };
}

function sampleModel() {
  return {
    machines: [],
    claimed: new Map(),
    accountsById: new Map(),
    availabilities: null,
    tokensList: [],
  };
}

test('lingerInactive: true only when linger is explicitly inactive', () => {
  assert.equal(CP.lingerInactive({ linger: 'inactive' }), true);
  assert.equal(CP.lingerInactive({ linger: 'active' }), false);
  assert.equal(CP.lingerInactive({ linger: 'not_applicable' }), false);
  assert.equal(CP.lingerInactive({}), false);
  assert.equal(CP.lingerInactive({ linger: null }), false);
  assert.equal(CP.lingerInactive({ linger: '' }), false);
  assert.equal(CP.lingerInactive(null), false);
  assert.equal(CP.lingerInactive(undefined), false);
});

describe('machines cards and opened page DOM', () => {
  let saved = null;
  let clipboardWrites = [];
  let clipboardError = false;
  let setAppLanguageRef = null;

  beforeEach(() => {
    saved = new Map(GLOBALS.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));
    const origNavLanguage = globalThis.navigator?.language || 'fr-FR';
    clipboardWrites = [];
    clipboardError = false;
    const body = new FakeNode('body');
    globalThis.document = {
      body,
      createElement: (tag) => new FakeNode(tag),
      createElementNS: (_ns, tag) => new FakeNode(tag),
      createTextNode: textNode,
      querySelector: () => null,
      execCommand: () => false,
    };
    globalThis.window = {
      isSecureContext: true,
      addEventListener: () => {},
      dispatchEvent: () => {},
      matchMedia: () => ({ matches: false, addEventListener: () => {} }),
    };
    Object.defineProperty(globalThis, 'navigator', {
      configurable: true,
      value: {
        language: origNavLanguage,
        clipboard: {
          writeText: async (text) => {
            if (clipboardError) throw new Error('denied');
            clipboardWrites.push(text);
          },
        },
      },
    });
    globalThis.fetch = async () => ({
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      json: async () => ({}),
      text: async () => '{}',
    });
    globalThis.addEventListener = () => {};
    globalThis.dispatchEvent = () => {};
    globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });
    globalThis.setInterval = () => 0;
    globalThis.clearInterval = () => {};
    globalThis.Node = FakeNode;
    globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  });

  afterEach(() => {
    if (setAppLanguageRef) setAppLanguageRef('fr');
    if (saved) {
      for (const [name, descriptor] of saved) {
        if (descriptor) Object.defineProperty(globalThis, name, descriptor);
        else delete globalThis[name];
      }
      saved = null;
    }
  });

  test('machine card footer warns before update when linger is inactive, even when away', async () => {
    const { createCardCells } = await import(STATIC + 'js/machines/machines-cards.ts');
    const { tp, setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.ts');
    setAppLanguageRef = setAppLanguage;
    setAppLanguage('fr');
    const { machineCard } = createCardCells(sampleContext());
    const model = sampleModel();

    for (const health of ['live', 'away']) {
      const el = machineCard(sampleCard({ health, linger: 'inactive', withUpdate: true }), model);
      const foot = byClass(el, 'mcard-foot')[0];
      const classes = foot.children.map((child) => child.className);
      const lingerIdx = classes.indexOf('mcard-linger');
      const updateIdx = classes.indexOf('mcard-update');
      assert.notEqual(lingerIdx, -1, `linger warning expected when health=${health}`);
      assert.notEqual(updateIdx, -1);
      assert.ok(lingerIdx < updateIdx, 'linger warning must appear before update');
      assert.equal(foot.children[lingerIdx].textContent, tp('machines.card_linger_off'));
    }

    for (const linger of ['active', 'not_applicable', undefined]) {
      const el = machineCard(sampleCard({ health: 'live', linger, withUpdate: true }), model);
      assert.equal(byClass(el, 'mcard-linger').length, 0, `no warning for linger=${String(linger)}`);
    }
  });

  test('opened machine page shows linger explanation and copyable command only when inactive', async () => {
    const { createOpenedPage } = await import(STATIC + 'js/machines/machines-opened.ts');
    const { tp, setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.ts');
    setAppLanguageRef = setAppLanguage;
    setAppLanguage('fr');
    const { openedPage } = createOpenedPage(sampleContext());
    const model = sampleModel();

    const inactive = openedPage(sampleCard({ linger: 'inactive' }), model);
    const boxes = byClass(inactive, 'mcard-linger-box');
    assert.equal(boxes.length, 1);
    assert.equal(boxes[0].getAttribute('role'), 'note');
    assert.equal(byClass(boxes[0], 'mcard-linger-why')[0].textContent, tp('machines.linger_explain'));
    assert.equal(byClass(boxes[0], 'mcard-linger-code')[0].textContent, CP.LINGER_ENABLE_COMMAND);

    const btn = all(boxes[0], (node) => node.tagName === 'BUTTON')[0];
    assert.equal(btn.textContent, tp('common.copy'));
    assert.equal(btn.getAttribute('aria-label'), tp('machines.linger_copy_aria'));
    const status = byClass(boxes[0], 'mcard-linger-status')[0];
    assert.equal(status.textContent, '');

    await btn.click();
    assert.deepEqual(clipboardWrites, [CP.LINGER_ENABLE_COMMAND]);
    assert.equal(status.textContent, tp('common.copied'));

    clipboardError = true;
    await btn.click();
    assert.equal(status.textContent, tp('common.copy_denied'));

    for (const linger of ['active', 'not_applicable', undefined]) {
      const el = openedPage(sampleCard({ linger }), model);
      assert.equal(byClass(el, 'mcard-linger-box').length, 0, `no notice for linger=${String(linger)}`);
    }
  });
});
