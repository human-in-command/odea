import test, { afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { currentAppLanguage, setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';
import { formatPendingRequest } from '../../../web/js/threads/thread-close-warning-pure.ts';

afterEach(() => setAppLanguage('fr'));

test('formatPendingRequest formats recipient_details, states, excerpt, and age in EN and FR', () => {
  const prev = currentAppLanguage();
  try {
    setAppLanguage('en');
    const resEn = formatPendingRequest({
      request_id: 101,
      recipient_details: [
        { display_name: 'Alice', role: 'Owner', handle: 'alice@host-a', state: 'in_progress' },
        { role: 'Reviewer', handle: 'rev@host-b', state: 'pending' },
        { handle: 'ops@host-b' },
      ],
      excerpt: 'Please confirm deployment window',
      created_at: '2026-12-29T12:00:00Z',
    }, () => '5m ago');
    assert.equal(resEn.recipients, 'Alice (in progress), Reviewer (waiting), ops@host-b');
    assert.equal(resEn.excerpt, 'Please confirm deployment window');
    assert.equal(resEn.age, '5m ago');

    setAppLanguage('fr');
    const resFr = formatPendingRequest({
      request_id: 101,
      recipient_details: [
        { display_name: 'Alice', state: 'in_progress' },
        { handle: 'rev@host-b', state: 'pending' },
      ],
      excerpt: '  Confirmer la fenêtre  ',
    });
    assert.equal(resFr.recipients, 'Alice (en cours), rev@host-b (en attente)');
    assert.equal(resFr.excerpt, 'Confirmer la fenêtre');
    assert.equal(resFr.age, '');
  } finally {
    setAppLanguage(prev);
  }
});

test('formatPendingRequest falls back cleanly to recipients or request_id when recipient_details is missing', () => {
  const prev = currentAppLanguage();
  try {
    setAppLanguage('en');
    const withRecipients = formatPendingRequest({
      request_id: 42,
      recipients: ['alice@host-a', 'bob@host-a'],
    });
    assert.equal(withRecipients.recipients, 'alice@host-a, bob@host-a');
    assert.equal(withRecipients.excerpt, '');
    assert.equal(withRecipients.age, '');

    const empty = formatPendingRequest({ request_id: 42 });
    assert.equal(empty.recipients, 'request #42');

    setAppLanguage('fr');
    const emptyFr = formatPendingRequest({ request_id: 42 });
    assert.equal(emptyFr.recipients, 'demande #42');
  } finally {
    setAppLanguage(prev);
  }
});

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
    },
    getAttribute(k) { return attrs.get(k) ?? null; },
    appendChild(child) {
      if (child != null) el.children.push(child);
      return child;
    },
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, []);
      listeners.get(type).push(fn);
    },
    click() { if (this.disabled || this.getAttribute?.('disabled') != null) return;
      for (const fn of listeners.get('click') || []) fn({ type: 'click', target: el, preventDefault() {} });
    },
    focus() {},
    querySelectorAll(sel) {
      const out = [];
      const cls = sel.startsWith('.') ? sel.slice(1) : null;
      const walk = (n) => {
        for (const c of n.children || []) {
          if (cls ? c.classList?.contains(cls) : c.tagName === sel.toUpperCase()) out.push(c);
          walk(c);
        }
      };
      walk(el);
      return out;
    },
  });
  return el;
}

test('closePanel renders Close anyway button before .waiting-list in DOM order and sends confirm: true', async () => {
  const prevDoc = globalThis.document;
  const prevWin = globalThis.window;
  const prevNode = globalThis.Node;
  const prevFetch = globalThis.fetch;
  const prevAddEvent = globalThis.addEventListener;
  const prevLang = currentAppLanguage();
  const calls = [];

  globalThis.Node = MockNode;
  globalThis.addEventListener = () => {};
  globalThis.window = { addEventListener: () => {}, matchMedia: () => ({ matches: false, addEventListener: () => {} }), location: { pathname: '/', search: '' } };
  globalThis.document = {
    createElement: (tag) => makeEl(tag),
    createTextNode: (t) => ({ nodeType: 3, textContent: String(t), children: [] }),
    addEventListener: () => {},
    querySelector: () => null,
    querySelectorAll: () => [],
  };

  let callIndex = 0;
  globalThis.fetch = async (url, init) => {
    calls.push({ url, body: JSON.parse(init?.body || '{}') });
    callIndex += 1;
    if (callIndex === 1) {
      const pending = Array.from({ length: 10 }, (_, i) => ({
        request_id: i + 1,
        recipient_details: [{ display_name: `Agent ${i + 1}`, state: 'pending' }],
        excerpt: `Question ${i + 1}`,
        created_at: '2026-12-29T12:00:00Z',
      }));
      return {
        ok: false,
        status: 409,
        headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
        text: async () => JSON.stringify({ error: 'pending_requests', pending }),
        json: async () => ({ error: 'pending_requests', pending }),
      };
    }
    return {
      ok: true,
      status: 200,
      headers: { get: (k) => (k.toLowerCase() === 'content-type' ? 'application/json' : null) },
      text: async () => JSON.stringify({ ok: true }),
      json: async () => ({ ok: true }),
    };
  };

  try {
    setAppLanguage('en');
    const { closePanel } = await import('../../../web/js/threads/thread-panels.ts');
    const { panel } = closePanel({ id: 101, title: 'Test', state: 'open' });
    const closeBtn = panel.querySelectorAll('.danger')[0];
    closeBtn.click();
    await new Promise((r) => setTimeout(r, 20));

    const alertBox = panel.querySelectorAll('.error-line')[0];
    assert.ok(alertBox, 'alert box should be rendered');
    assert.equal(alertBox.getAttribute('role'), 'alert');

    const flat = [];
    const walk = (n) => {
      flat.push(n);
      for (const c of n.children || []) walk(c);
    };
    walk(alertBox);

    const anywayBtn = flat.find((n) => n.tagName === 'BUTTON');
    const waitingList = flat.find((n) => n.tagName === 'UL' && n.classList?.contains('waiting-list'));
    assert.ok(anywayBtn, 'Close anyway button should be present');
    assert.equal(anywayBtn.textContent, tp('fil.close_anyway'));
    assert.ok(waitingList, '.waiting-list should be present');
    assert.ok(flat.indexOf(anywayBtn) < flat.indexOf(waitingList), 'Close anyway button must appear before .waiting-list in DOM order');
    assert.equal(waitingList.children.length, 10);

    anywayBtn.click();
    await new Promise((r) => setTimeout(r, 20));
    const closeCalls = calls.filter((c) => c.url.endsWith('/close'));
    assert.equal(closeCalls.length, 2);
    assert.deepEqual(closeCalls[1].body, { conclusion: '', confirm: true });
  } finally {
    globalThis.document = prevDoc;
    globalThis.window = prevWin;
    globalThis.Node = prevNode;
    globalThis.fetch = prevFetch;
    globalThis.addEventListener = prevAddEvent;
    setAppLanguage(prevLang);
  }
});
