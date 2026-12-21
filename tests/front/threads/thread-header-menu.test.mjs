// Thread header and ⋯ menu: no refresh entry, clear access and gateway labels (FR and EN),
// and no .th-act presence pill rendered in the menu.
import test from 'node:test';
import assert from 'node:assert/strict';
import { DICT, currentAppLanguage, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';

class MockNode {}

function makeEl(tagName) {
  const listeners = new Map();
  const attrs = new Map();
  const el = Object.assign(new MockNode(), {
    tagName: String(tagName).toUpperCase(),
    nodeType: 1,
    children: [],
    className: '',
    textContent: '',
    value: '',
    hidden: false,
    disabled: false,
    dataset: {},
    style: { props: {}, setProperty(k, v) { this.props[k] = v; } },
    classList: {
      add(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.add(c);
        el.className = [...s].join(' ');
      },
      remove(...cls) {
        const s = new Set(el.className.split(/\s+/).filter(Boolean));
        for (const c of cls) s.delete(c);
        el.className = [...s].join(' ');
      },
      contains(c) { return el.className.split(/\s+/).includes(c); },
    },
    setAttribute(k, v) {
      attrs.set(k, String(v));
      if (k === 'class') el.className = String(v);
      if (k === 'hidden') el.hidden = true;
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    removeEventListener(type, fn) {
      const arr = listeners.get(type);
      if (arr) listeners.set(type, arr.filter((f) => f !== fn));
    },
    dispatchEvent(ev) {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
      return true;
    },
    click() { el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); },
    focus() {},
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? Object.assign(new MockNode(), { nodeType: 3, textContent: n, children: [] }) : n);
      }
    },
    appendChild(n) { el.append(n); return n; },
    removeChild(c) { el.children = el.children.filter((x) => x !== c); return c; },
    replaceChildren(...nodes) { el.children = []; el.append(...nodes); },
    querySelectorAll(sel) {
      const cls = sel.startsWith('.') ? sel.slice(1) : null;
      const out = [];
      const walk = (node) => {
        if (!node || typeof node !== 'object') return;
        if (cls && typeof node.className === 'string' && node.className.split(/\s+/).includes(cls)) out.push(node);
        for (const c of node.children || []) walk(c);
      };
      walk(el);
      return out;
    },
    querySelector(sel) { return el.querySelectorAll(sel)[0] || null; },
  });
  Object.defineProperty(el, 'firstChild', { get() { return el.children[0] || null; } });
  return el;
}

test('the ⋯ menu renders thread actions without a refresh entry or .th-act pill', async () => {
  const prevLang = currentAppLanguage();
  const saved = {
    document: globalThis.document,
    Node: globalThis.Node,
    window: globalThis.window,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    matchMedia: globalThis.matchMedia,
    MutationObserver: globalThis.MutationObserver,
  };
  globalThis.Node = MockNode;
  globalThis.document = {
    documentElement: makeEl('html'),
    body: makeEl('body'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeEl(tag),
    createElementNS: (_ns, tag) => makeEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  globalThis.window = globalThis;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.matchMedia = () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} });
  globalThis.MutationObserver = class { observe() {} disconnect() {} };

  try {
    const { actionsMenu, closePanel, panelAccess, renamePanel } = await import('../../../web/js/threads/thread-panels.js');
    const { panelGateway } = await import('../../../web/js/threads/thread-gateway.js');
    setAppLanguage('en');

    const thread = {
      id: 7,
      subject: 'Header menu test',
      state: 'open',
      visibility: 'agents',
      participants: [{ agent_type: 'human', handle: 'h@host', external: false }],
    };
    const rail = makeEl('aside');
    const menu = actionsMenu(7, rail, [
      renamePanel(thread),
      panelAccess(thread),
      panelGateway(thread),
      closePanel(thread),
    ]);

    const pop = menu.el.querySelector('.menu-pop');
    assert.ok(pop, 'menu popover rendered');
    const labels = pop.children.map((b) => b.textContent);
    assert.ok(labels.includes(tp('pass.invite_btn')), 'gateway item present');
    assert.ok(!labels.includes('Refresh') && !labels.includes('Rafraîchir'), 'no refresh entry in ⋯ menu');
    assert.equal(menu.el.querySelector('.th-act'), null, 'no .th-act presence pill in menu');
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});

test('access and gateway labels are explicit in FR and EN', () => {
  const frValues = Object.values(DICT.fr);
  const enValues = Object.values(DICT.en);
  for (const s of ['Rendre privé (accès restreint)', 'Ouvrir à mes agents', 'Passerelles invités externes']) {
    assert.ok(frValues.includes(s), s);
  }
  for (const s of ['Make private (restricted access)', 'Open to my agents', 'External guest gateways']) {
    assert.ok(enValues.includes(s), s);
  }
  assert.ok(!frValues.includes('Inviter par code'));
  assert.ok(!enValues.includes('Invite by code'));
});
