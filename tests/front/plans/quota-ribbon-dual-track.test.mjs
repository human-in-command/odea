// Pure unit and fake-DOM tests for #519: dual-track quota ribbon (longWindow 6 px bar +
// optional 5 h 3.5 px rail) and Primary vs Secondary pool partitioning in the detail popover.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  isShortWindowTension,
  levelTier,
  mainScope,
  partitionProviderQuotas,
  windowLengthRank,
} from '../../../web/js/plans/plan-metering.ts';
import { DICT, setAppLanguage, translate } from '../../../web/js/i18n/i18n-pure.ts';

function installFakeDom(fetchHandler) {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    fetch: globalThis.fetch,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
    requestAnimationFrame: globalThis.requestAnimationFrame,
    cancelAnimationFrame: globalThis.cancelAnimationFrame,
    matchMedia: globalThis.matchMedia,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.dataset = {};
      this.style = { setProperty(k, v) { this[k] = v; } };
      this.hidden = false;
      this.disabled = false;
      this.id = '';
      this.className = '';
      this._text = '';
      this.listeners = {};
      this.scrollLeft = 0;
      this.scrollWidth = 0;
      this.clientWidth = 0;
      this.classList = {
        add: (...cls) => {
          const set = new Set(this.className.split(/\s+/).filter(Boolean));
          for (const c of cls) set.add(c);
          this.className = [...set].join(' ');
        },
        remove: (...cls) => {
          const drop = new Set(cls);
          this.className = this.className.split(/\s+/).filter((c) => c && !drop.has(c)).join(' ');
        },
        contains: (c) => this.className.split(/\s+/).includes(c),
        toggle: (c, force) => {
          const has = this.classList.contains(c);
          const next = force === undefined ? !has : Boolean(force);
          if (next) this.classList.add(c);
          else this.classList.remove(c);
          return next;
        },
      };
    }
    get textContent() { return this._text || this.children.map((c) => c.textContent).join(''); }
    set textContent(v) { this.children = []; this._text = v == null ? '' : String(v); }
    get firstChild() { return this.children[0] || null; }
    appendChild(child) {
      if (child) { child.parentNode = this; this.children.push(child); }
      return child;
    }
    removeChild(child) {
      const idx = this.children.indexOf(child);
      if (idx !== -1) { this.children.splice(idx, 1); child.parentNode = null; }
      return child;
    }
    append(...items) {
      for (const item of items) {
        if (item == null || item === false) continue;
        this.appendChild(typeof item === 'string' || typeof item === 'number'
          ? globalThis.document.createTextNode(String(item))
          : item);
      }
    }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
      if (k === 'id') this.id = String(v);
      if (k === 'class') this.className = String(v);
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        this.dataset[camel] = String(v);
      }
    }
    getAttribute(k) {
      if (k in this.attributes) return this.attributes[k];
      if (k.startsWith('data-')) {
        const camel = k.slice(5).replace(/-([a-z])/g, (_, ch) => ch.toUpperCase());
        if (camel in this.dataset) return String(this.dataset[camel]);
      }
      return null;
    }
    removeAttribute(k) { delete this.attributes[k]; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    }
    click() { if (this.disabled || this.getAttribute?.('disabled') != null) return;
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this, currentTarget: this });
    }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    focus() {}
    getBoundingClientRect() { return { top: 0, left: 0, right: 100, bottom: 20, width: 100, height: 20 }; }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) {
      const out = [];
      const walk = (node) => {
        for (const child of node.children || []) {
          let ok = true;
          if (sel.startsWith('#')) ok = child.id === sel.slice(1);
          else if (sel.startsWith('.')) {
            for (const c of sel.slice(1).split('.')) if (!child.classList.contains(c)) ok = false;
          } else if (sel.startsWith('[data-provider="')) {
            const val = sel.slice('[data-provider="'.length, -2);
            ok = child.dataset.provider === val;
          } else ok = false;
          if (ok) out.push(child);
          walk(child);
        }
      };
      walk(this);
      return out;
    }
  }
  const body = new FakeNode('body');
  const docEl = new FakeNode('html');
  docEl.appendChild(body);
  globalThis.window = globalThis;
  globalThis.Node = FakeNode;
  globalThis.CustomEvent = class CustomEvent { constructor(type, opts) { this.type = type; Object.assign(this, opts); } };
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.dispatchEvent = () => true;
  globalThis.requestAnimationFrame = (fn) => { fn(); return 1; };
  globalThis.cancelAnimationFrame = () => {};
  globalThis.matchMedia = () => ({ matches: false });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.fetch = fetchHandler;
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    addEventListener: () => {},
    removeEventListener: () => {},
  };
  return {
    body,
    FakeNode,
    restore: () => {
      for (const [k, v] of Object.entries(saved)) {
        if (v === undefined) delete globalThis[k];
        else globalThis[k] = v;
      }
    },
  };
}

const NOW = '2026-12-13T20:00:00Z';
const q = (window, utilization, extra = {}) => ({
  window,
  utilization,
  level: utilization >= 100 ? 'blocked' : utilization >= 85 ? 'warn' : utilization >= 70 ? 'warm' : 'open',
  measured_at: NOW,
  ...extra,
});

test('partitionProviderQuotas handles empty or malformed input cleanly', () => {
  for (const input of [null, undefined, [], [{ scope: '', quotas: [] }]]) {
    const res = partitionProviderQuotas(input);
    assert.equal(res.primaryScope, '');
    assert.equal(res.primaryGroup, null);
    assert.equal(res.longWindow, null);
    assert.equal(res.shortWindow, null);
    assert.deepEqual(res.secondaryPools, []);
  }
});

test('partitionProviderQuotas splits 5h shortWindow from longer primary window', () => {
  const w5 = q('5h', 42, { resets_at: '2026-12-13T22:41:00Z' });
  const wWeek = q('week', 25, { resets_at: '2026-12-19T20:00:00Z' });
  const res = partitionProviderQuotas([{ scope: '', quotas: [w5, wWeek] }]);
  assert.equal(res.primaryScope, '');
  assert.equal(res.longWindow, wWeek);
  assert.equal(res.shortWindow, w5);
  assert.deepEqual(res.secondaryPools, []);
});

test('partitionProviderQuotas keeps shortWindow null when 5h is the only window or absent', () => {
  const only5h = q('5h', 60);
  const res5h = partitionProviderQuotas([{ scope: '', quotas: [only5h] }]);
  assert.equal(res5h.longWindow, only5h);
  assert.equal(res5h.shortWindow, null);

  for (const win of ['day', 'jour', 'week', 'cycle', 'month']) {
    const solo = q(win, 75);
    const res = partitionProviderQuotas([{ scope: '', quotas: [solo] }]);
    assert.equal(res.longWindow, solo);
    assert.equal(res.shortWindow, null);
  }
});

test('partitionProviderQuotas isolates secondary pools even when saturated at 100%', () => {
  const gemWeek = q('week', 25, { scope: 'gemini' });
  const gem5h = q('5h', 42, { scope: 'gemini' });
  const cgWeek = q('week', 100, { scope: 'claude-gpt' });
  const cg5h = q('5h', 16, { scope: 'claude-gpt' });

  const res = partitionProviderQuotas([
    { scope: 'gemini', quotas: [gem5h, gemWeek] },
    { scope: 'claude-gpt', quotas: [cg5h, cgWeek] },
  ]);
  assert.equal(res.primaryScope, 'gemini');
  assert.equal(res.longWindow, gemWeek);
  assert.equal(res.shortWindow, gem5h);
  assert.equal(levelTier(res.longWindow), 'open');
  assert.equal(res.secondaryPools.length, 1);
  assert.equal(res.secondaryPools[0].scope, 'claude-gpt');
});

test('partitionProviderQuotas prefers account-wide "" by default and honors explicit primaryScope', () => {
  const mainWeek = q('week', 81, { scope: '' });
  const opusWeek = q('week', 100, { scope: 'opus' });
  const groups = [
    { scope: '', quotas: [mainWeek] },
    { scope: 'opus', quotas: [opusWeek] },
  ];

  const def = partitionProviderQuotas(groups);
  assert.equal(def.primaryScope, '');
  assert.equal(def.longWindow, mainWeek);
  assert.equal(def.secondaryPools.length, 1);
  assert.equal(def.secondaryPools[0].scope, 'opus');

  const explicit = partitionProviderQuotas(groups, 'opus');
  assert.equal(explicit.primaryScope, 'opus');
  assert.equal(explicit.longWindow, opusWeek);
  assert.equal(explicit.secondaryPools.length, 1);
  assert.equal(explicit.secondaryPools[0].scope, '');

  const fallback = partitionProviderQuotas(groups, 'nonexistent');
  assert.equal(fallback.primaryScope, '');
  assert.equal(fallback.longWindow, mainWeek);
});

test('mainScope honors explicit account primary_scope when present in shown windows', () => {
  const cs = [{
    id: 1,
    primary_scope: 'claude-gpt',
    quotas: [
      q('week', 25, { scope: 'gemini' }),
      q('week', 80, { scope: 'claude-gpt' }),
    ],
  }];
  assert.equal(mainScope(cs), 'claude-gpt');
  assert.equal(mainScope([{ ...cs[0], primary_scope: 'unknown' }]), 'gemini');
});

test('isShortWindowTension triggers only at >= 85% when not stale', () => {
  assert.equal(isShortWindowTension(null), false);
  assert.equal(isShortWindowTension(q('5h', 0)), false);
  assert.equal(isShortWindowTension(q('5h', 42)), false);
  assert.equal(isShortWindowTension(q('5h', 70)), false);
  assert.equal(isShortWindowTension(q('5h', 84.9)), false);
  assert.equal(isShortWindowTension(q('5h', 85)), true);
  assert.equal(isShortWindowTension(q('5h', 92)), true);
  assert.equal(isShortWindowTension(q('5h', 100)), true);
  assert.equal(isShortWindowTension(q('5h', 95), true), false);
  assert.equal(isShortWindowTension({ window: '5h', unit: 'amount', utilization: 100 }), false);
});

test('windowLengthRank orders 5h < day < week < cycle/month', () => {
  assert.ok(windowLengthRank('5h') < windowLengthRank('day'));
  assert.equal(windowLengthRank('day'), windowLengthRank('jour'));
  assert.ok(windowLengthRank('day') < windowLengthRank('week'));
  assert.ok(windowLengthRank('week') < windowLengthRank('cycle'));
  assert.equal(windowLengthRank('cycle'), windowLengthRank('month'));
});

test('refreshPlans renders unified card with primary gauge, secondary pill, and Primary/Secondary popover (#519, #911)', async () => {
  const freshIso = new Date().toISOString();
  const futureReset = new Date(Date.now() + 3 * 86400 * 1000).toISOString();
  const google = {
    id: 51,
    provider: 'google',
    label: 'Google AI',
    machines: [{ machine: 'desk', tools: ['gemini'], state: 'confirmed' }],
    availability: { available: true, excluded: false, reason: 'ready' },
    quotas: [
      { scope: 'gemini', window: 'week', utilization: 25, measured_at: freshIso, resets_at: futureReset },
      { scope: 'gemini', window: '5h', utilization: 42, measured_at: freshIso, resets_at: futureReset },
      { scope: 'claude-gpt', window: 'week', utilization: 100, measured_at: freshIso, resets_at: futureReset },
    ],
  };

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [google] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [], levels: {} }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ sessions: [] }) };
  });

  try {
    const host = new dom.FakeNode('div');
    host.id = 'forfaits';
    dom.body.appendChild(host);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts?world=quota-ribbon-dual-track');
    setAppLanguage('en');
    await refreshPlans();

    const card = host.querySelector('.pl-card');
    assert.ok(card, 'unified ribbon card rendered');
    assert.ok(card.classList.contains('is-open'), 'card tone follows primary gemini scope, never saturated secondary');
    assert.ok(card.querySelector('.pl-gauge-long'), 'primary long-window gauge rendered on card');
    const secPill = card.querySelector('.pl-sec-pill');
    assert.ok(secPill, 'secondary pool count pill rendered');
    assert.equal(secPill.textContent, '+1');

    card.click();
    await new Promise((r) => setTimeout(r, 10));

    const pop = host.querySelector('.pl-pop');
    assert.ok(pop, 'detail popover opened');
    assert.ok(pop.querySelector('.pl-badge.is-open'), 'popover title badge keeps primary tone');
    assert.ok(pop.querySelector('.pl-role-badge.is-primary'), 'primary pool role badge rendered');
    assert.ok(pop.querySelector('.pl-pop-secondary'), 'secondary pool section rendered');
    assert.ok(pop.querySelector('.pl-role-badge.is-secondary'), 'secondary pool role badge rendered');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('FR and EN i18n keys for Primary/Secondary pools exist and differ by language', () => {
  const keys = [
    'forfaits.primary_pool_tag',
    'forfaits.secondary_pool_tag',
    'forfaits.secondary_pool_note',
    'forfaits.secondary_badge_tip_one',
    'forfaits.secondary_badge_tip_many',
  ];
  for (const k of keys) {
    assert.ok(DICT.fr[k], `missing FR key ${k}`);
    assert.ok(DICT.en[k], `missing EN key ${k}`);
    assert.notEqual(DICT.fr[k], DICT.en[k], `FR and EN identical for ${k}`);
  }
  assert.equal(translate('fr', 'forfaits.primary_pool_tag'), 'Quota principal');
  assert.equal(translate('en', 'forfaits.primary_pool_tag'), 'Primary quota');
  assert.equal(translate('fr', 'forfaits.secondary_pool_tag'), 'Secondaire');
  assert.equal(translate('en', 'forfaits.secondary_pool_tag'), 'Secondary');
});
