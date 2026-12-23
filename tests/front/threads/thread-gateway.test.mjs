// Pure unit tests: the gateway seen from the thread (gateway-pure.js).
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  DEFAULT_DURATION, DEFAULT_PERMISSION, DURATIONS, PERMISSIONS,
  actionsList, stateLabel, datesLine, validName, normalizePermissions, permissionLabel,
  invitationMessage,
} from '../../../web/js/threads/gateway-pure.js';
import { setAppLanguage, currentAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.js';

const f = (iso) => iso.slice(0, 10);

test('actions by state', () => {
  assert.deepEqual(actionsList({ state: 'to_activate' }), ['copier_envoi', 'copier_code', 'revoquer']);
  assert.deepEqual(actionsList({ state: 'active' }), ['prolonger', 'revoquer', 'rearmer']);
  assert.deepEqual(actionsList({ state: 'expired' }), ['prolonger', 'rearmer']);
  assert.deepEqual(actionsList({ state: 'revoked' }), ['rearmer']);
  assert.deepEqual(actionsList(null), []);
});

test('expired gateways can be extended or rearmed, revoked ones can only be rearmed', () => {
  const expired = actionsList({ state: 'expired' });
  const revoked = actionsList({ state: 'revoked' });
  assert.ok(expired.includes('prolonger'));
  assert.ok(expired.includes('rearmer'));
  assert.ok(!expired.includes('revoquer'));
  assert.ok(!revoked.includes('prolonger'));
  assert.deepEqual(revoked, ['rearmer']);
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
    style: {},
    dataset: {},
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
    dispatchEvent(ev) {
      for (const fn of listeners.get(ev.type) || []) fn(ev);
      return true;
    },
    click() { el.dispatchEvent({ type: 'click', preventDefault() {}, stopPropagation() {} }); },
    focus() {},
    append(...nodes) {
      for (const n of nodes) {
        if (n == null) continue;
        el.children.push(typeof n === 'string' ? { nodeType: 3, textContent: n, children: [] } : n);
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

test('rearm action forwards the selected duration', async () => {
  const prevLang = currentAppLanguage();
  const saved = {
    document: globalThis.document,
    Node: globalThis.Node,
    window: globalThis.window,
    fetch: globalThis.fetch,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
  };
  const calls = [];
  globalThis.Node = MockNode;
  globalThis.document = {
    documentElement: makeEl('html'),
    body: makeEl('body'),
    querySelector: () => null,
    querySelectorAll: () => [],
    addEventListener: () => {},
    removeEventListener: () => {},
    createElement: (tag) => makeEl(tag),
    createTextNode: (t) => Object.assign(new MockNode(), { nodeType: 3, textContent: t, children: [] }),
  };
  globalThis.window = globalThis;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.fetch = async (url, init = {}) => {
    const method = init.method || 'GET';
    const body = init.body ? JSON.parse(init.body) : null;
    calls.push({ method, url: String(url), body });
    if (method === 'GET') {
      const payload = {
        gateways: [{
          id: 9,
          name: 'Guest',
          state: 'revoked',
          history_scope: 'since',
          permissions: 'read_write',
          revoked_on: '2026-11-20T11:00:00Z',
          revoked_by: 'Emma',
        }],
      };
      return {
        ok: true,
        status: 200,
        headers: { get: () => 'application/json' },
        text: async () => JSON.stringify(payload),
        json: async () => payload,
      };
    }
    return {
      ok: true,
      status: 200,
      headers: { get: () => 'application/json' },
      text: async () => JSON.stringify({ ok: true }),
      json: async () => ({ ok: true }),
    };
  };

  try {
    const { panelGateway } = await import('../../../web/js/threads/thread-gateway.js');
    setAppLanguage('fr');
    const { button, panel } = panelGateway({ id: 42 });
    button.click();
    await new Promise((r) => setTimeout(r, 15));

    const durationSelect = panel.querySelector('.pass-duration');
    assert.ok(durationSelect, 'duration select rendered');
    durationSelect.value = '720';

    const rearmLabel = tp('pass.new_code');
    const buttons = panel.querySelectorAll('.btn');
    const rearmBtn = buttons.find((b) => b.textContent === rearmLabel);
    assert.ok(rearmBtn, 'rearm button rendered for revoked gateway');
    rearmBtn.click();
    await new Promise((r) => setTimeout(r, 15));

    const postCall = calls.find((c) => c.method === 'POST' && c.url.endsWith('/gateways/9/rearm'));
    assert.ok(postCall, 'POST /gateways/9/rearm called');
    assert.deepEqual(postCall.body, { duration_h: 720 });
  } finally {
    setAppLanguage(prevLang);
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  }
});

test('labels and dates', () => {
  assert.equal(stateLabel({ state: 'to_activate' }), 'code à transmettre');
  assert.equal(stateLabel({ state: 'active' }), 'entré');
  assert.match(datesLine({ state: 'to_activate', expires_on: '2026-11-21T10:00:00Z' }, f), /usage unique/);
  assert.match(datesLine({ state: 'active', activated_at: '2026-11-20T10:00Z', expires_on: '2026-11-21T10:00Z' }, f), /^entré le 2026-11-20/);
  assert.match(datesLine({ state: 'revoked', revoked_on: '2026-11-20T11:00Z', revoked_by: 'Emma' }, f), /par Emma$/);
});

test('durations and name', () => {
  assert.ok(DURATIONS.some((d) => d.h === DEFAULT_DURATION));
  const hours = DURATIONS.map((d) => d.h);
  assert.ok(hours.includes(720), 'includes 30d preset');
  assert.ok(hours.includes(2160), 'includes 90d preset');
  assert.ok(hours.includes(8760), 'includes 365d preset');
  assert.ok(validName(' Jean '));
  assert.ok(!validName('J'));
  assert.ok(!validName('x'.repeat(41)));
});

test('permissions normalization and FR/EN labels', () => {
  assert.deepEqual(PERMISSIONS.map((p) => p.key), ['read_write', 'read_only', 'write_only', 'read_ask']);
  assert.equal(DEFAULT_PERMISSION, 'read_write');
  assert.equal(normalizePermissions(''), 'read_write');
  assert.equal(normalizePermissions('unknown'), 'read_write');
  assert.equal(normalizePermissions('READ_ASK'), 'read_ask');

  setAppLanguage('fr');
  assert.equal(permissionLabel('read_write'), 'Lecture + écriture');
  assert.equal(permissionLabel('read_only'), 'Lecture seule');
  assert.equal(permissionLabel('write_only'), 'Écriture seule');
  assert.equal(permissionLabel('read_ask'), 'Lecture + questions');

  setAppLanguage('en');
  assert.equal(permissionLabel('read_write'), 'Read + write');
  assert.equal(permissionLabel('read_only'), 'Read only');
  assert.equal(permissionLabel('write_only'), 'Write only');
  assert.equal(permissionLabel('read_ask'), 'Read + ask');
  setAppLanguage('fr');
});

// The invitation message the host copies is built on the screen, in the
// host's language, from the link, the code, the guide and the end date (#1798);
// both places that copy it call this one function.
test('invitation message in the host language, FR and EN', () => {
  const prevLang = currentAppLanguage();
  const gw = {
    state: 'to_activate',
    link: 'https://odea.example/g/ABC123',
    code: 'ABC123',
    doc_link: 'https://odea.example/guide',
    expires_on: '2026-12-31T23:59:00Z',
  };
  const fmt = (iso) => iso.slice(0, 10);
  try {
    setAppLanguage('fr');
    const fr = invitationMessage(gw, fmt);
    assert.ok(fr.includes(gw.link), 'the link is in the message');
    assert.ok(fr.includes('Code : ABC123'), 'the code is in the message');
    assert.ok(fr.includes('2026-12-31'), 'the end date is in the message');
    assert.ok(fr.includes(gw.doc_link), 'the guide is in the message');
    assert.ok(fr.includes('une fois'), 'the message says the link works once');
    setAppLanguage('en');
    const en = invitationMessage(gw, fmt);
    assert.ok(en.includes(gw.link) && en.includes('Code: ABC123') && en.includes(gw.doc_link));
    assert.ok(en.includes('works once') && en.includes('2026-12-31'));
    assert.notEqual(fr, en, 'the message follows the host language');
  } finally {
    setAppLanguage(prevLang);
  }
});

// A gateway without code or guide still says what the link is, that it works
// once and until when; nothing to send yields an empty message.
test('invitation message without code or guide', () => {
  const prevLang = currentAppLanguage();
  const fmt = (iso) => iso.slice(0, 10);
  try {
    setAppLanguage('en');
    const msg = invitationMessage({ link: 'https://odea.example/g/X', expires_on: '2026-12-31T23:59:00Z' }, fmt);
    assert.ok(!msg.includes('Code:') && !msg.includes('guide'));
    assert.ok(msg.includes('works once') && msg.includes('2026-12-31'));
    assert.equal(invitationMessage(null, fmt), '');
  } finally {
    setAppLanguage(prevLang);
  }
});
