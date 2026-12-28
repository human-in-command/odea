
import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  isRequestQuota,
  quotaPercent,
  quotaRequestCount,
  quotaDisplay,
  dayCurveHeading,
  dailyRequestSeries,
  levelTier,
  longestQuota,
} from '../../../web/js/plans/plan-metering.ts';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

const norm = (s) => String(s).replace(/[\u202f\u00a0]/g, ' ');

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
      this.open = false;
      this.value = '';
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
    get firstElementChild() { return this.children[0] || null; }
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
    replaceChildren(...items) { this.children = []; this._text = ''; this.append(...items); }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'title') this.title = String(v);
      if (k === 'id') this.id = String(v);
      if (k === 'class') this.className = String(v);
      if (k === 'open') this.open = true;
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
    click() {
      for (const fn of this.listeners.click || []) fn({ stopPropagation() {}, preventDefault() {}, target: this, currentTarget: this });
    }
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentNode; }
      return false;
    }
    matches() { return false; }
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
    activeElement: null,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    getElementById: (id) => body.querySelector(`#${id}`),
    listeners: {},
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); },
    removeEventListener(t, fn) {
      if (this.listeners[t]) this.listeners[t] = this.listeners[t].filter((f) => f !== fn);
    },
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

test('isRequestQuota and quotaRequestCount detect request-counted quotas generically', () => {
  const daily = { window: 'day', utilization: 12.4, unit: 'percent', limit: 1000 };
  assert.equal(isRequestQuota(daily), true);
  assert.equal(quotaPercent(daily), 12.4);
  assert.deepEqual(quotaRequestCount(daily), { used: 124, limit: 1000 });

  const explicit = { window: 'month', unit: 'requests', used: 45, limit: 500 };
  assert.equal(isRequestQuota(explicit), true);
  assert.equal(quotaPercent(explicit), 9);
  assert.deepEqual(quotaRequestCount(explicit), { used: 45, limit: 500 });

  const withUtil = { window: 'week', limit: 200, utilization: 37.5 };
  assert.equal(isRequestQuota(withUtil), true);
  assert.equal(quotaPercent(withUtil), 37.5);
  assert.deepEqual(quotaRequestCount(withUtil), { used: 75, limit: 200 });

  const standard = { window: 'week', utilization: 78, unit: 'percent' };
  assert.equal(isRequestQuota(standard), false);
  assert.equal(quotaPercent(standard), 78);
  assert.equal(quotaRequestCount(standard), null);

  assert.equal(quotaRequestCount({ window: 'day', utilization: 12.4, unit: 'percent' }), null);

  const amount = { window: 'balance USD', utilization: 12.5, unit: 'amount' };
  assert.equal(isRequestQuota(amount), false);
  assert.equal(quotaPercent(amount), null);
  assert.equal(quotaRequestCount(amount), null);
});

test('quotaDisplay shows percentage as main figure and raw count as discreet detail (FR & EN)', () => {
  const reqDaily = { window: 'day', utilization: 12.4, unit: 'percent', limit: 1000 };
  const reqSmall = { window: 'month', unit: 'requests', used: 24, limit: 500 };
  const standard = { window: 'week', utilization: 78, unit: 'percent' };
  const amount = { window: 'solde USD', utilization: 12.5, unit: 'amount' };

  try {
    setAppLanguage('fr');

    const tightFr = quotaDisplay(reqDaily, { style: 'tight' });
    assert.equal(tightFr.main, '12%');
    assert.equal(norm(tightFr.count), '124 / 1 000');
    assert.equal(norm(tightFr.detail), '124 / 1 000 requêtes');

    const compactFr = quotaDisplay(reqDaily, { style: 'compact' });
    assert.equal(compactFr.main, '12 %');
    assert.equal(norm(compactFr.count), '124 / 1 000');

    const fullFr = quotaDisplay(reqDaily, { style: 'full' });
    assert.equal(fullFr.main, '12,4 %');
    assert.equal(norm(fullFr.detail), '124 / 1 000 requêtes');

    const smallFr = quotaDisplay(reqSmall, { style: 'tight' });
    assert.equal(smallFr.main, '4,8%');
    assert.equal(norm(smallFr.count), '24 / 500');
    assert.equal(norm(smallFr.detail), '24 / 500 requêtes');

    const stdFr = quotaDisplay(standard, { style: 'tight' });
    assert.equal(stdFr.main, '78%');
    assert.equal(stdFr.count, null);
    assert.equal(stdFr.detail, null);

    const amtFr = quotaDisplay(amount, { style: 'full' });
    assert.equal(amtFr.main, '12,5');
    assert.equal(amtFr.count, null);
    assert.equal(amtFr.detail, null);

    setAppLanguage('en');

    const tightEn = quotaDisplay(reqDaily, { style: 'tight' });
    assert.equal(tightEn.main, '12%');
    assert.equal(tightEn.count, '124 / 1,000');
    assert.equal(tightEn.detail, '124 / 1,000 requests');

    const fullEn = quotaDisplay(reqDaily, { style: 'full' });
    assert.equal(fullEn.main, '12.4%');
    assert.equal(fullEn.detail, '124 / 1,000 requests');

    const stdEn = quotaDisplay(standard, { style: 'full' });
    assert.equal(stdEn.main, '78%');
    assert.equal(stdEn.count, null);
    assert.equal(stdEn.detail, null);
  } finally {
    setAppLanguage('fr');
  }
});

test('visual tiers and window selection treat request-counted quotas like other subscriptions', () => {
  const low = { window: 'day', unit: 'requests', used: 120, limit: 1000, level: 'open' };
  const warm = { window: 'day', unit: 'requests', used: 720, limit: 1000, level: 'warm' };
  const warn = { window: 'day', unit: 'requests', used: 880, limit: 1000, level: 'warn' };
  const blocked = { window: 'day', unit: 'requests', used: 1000, limit: 1000, level: 'blocked' };

  assert.equal(levelTier(low), 'open');
  assert.equal(levelTier(warm), 'warm');
  assert.equal(levelTier(warn), 'warn');
  assert.equal(levelTier(blocked), 'blocked');
  assert.equal(levelTier(warn, true), 'stale');

  assert.equal(longestQuota([{ window: '5h', utilization: 90 }, low]), low);
});

test('dayCurveHeading leads with percentage and keeps raw count as detail (FR & EN)', () => {
  const now = Date.parse('2026-10-07T18:40:00Z');
  const series = dailyRequestSeries([7], {
    measurements: [
      { tool_account_id: 7, window: 'day', utilization: 12.4, measured_at: '2026-10-07T13:00:00Z' },
    ],
  }, now, 1000);
  assert.ok(series);

  try {
    setAppLanguage('fr');
    const fr = dayCurveHeading(series);
    assert.equal(fr.title, 'Activité du jour');
    assert.equal(norm(fr.right), '12,4 % · 124 / 1 000');
    assert.equal(norm(fr.aria), 'Activité du jour : 12,4 % (124 / 1 000 requêtes)');

    setAppLanguage('en');
    const en = dayCurveHeading(series);
    assert.equal(en.title, 'Today’s activity');
    assert.equal(en.right, '12.4% · 124 / 1,000');
    assert.equal(en.aria, 'Today’s activity: 12.4% (124 / 1,000 requests)');
  } finally {
    setAppLanguage('fr');
  }
});

test('plans ribbon and subscriptions screen format request quotas generically via quotaDisplay', async () => {
  const nowIso = new Date().toISOString();
  const reqAccount = {
    id: 71,
    provider: 'custom-req',
    provider_label: 'CustomReq',
    label: 'Daily Pool',
    billing_tier: 'free',
    machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }],
    availability: { available: true, excluded: false, reason: 'ready' },
    quotas: [{ window: 'day', utilization: 12.4, unit: 'percent', limit: 1000, measured_at: nowIso }],
    quota_readable: { state: 'yes' },
  };
  const measurements = [
    { tool_account_id: 71, window: 'day', utilization: 12.4, measured_at: nowIso },
  ];

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [reqAccount] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [], models: [], choices: [], levels: {} }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ sessions: [] }) };
  });

  try {
    const ribbonEl = new dom.FakeNode('div');
    ribbonEl.id = 'forfaits';
    const subsEl = new dom.FakeNode('div');
    subsEl.id = 'view-abonnements';
    dom.body.appendChild(ribbonEl);
    dom.body.appendChild(subsEl);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.ts');
    setAppLanguage('en');

    await refreshPlans();
    const card = ribbonEl.querySelector('.pl-card');
    assert.ok(card, 'ribbon card rendered');
    assert.equal(card.querySelector('.pl-pct').textContent, '12%');

    card.click();
    await new Promise((r) => setTimeout(r, 10));
    const pop = ribbonEl.querySelector('.pl-pop');
    assert.ok(pop, 'popover opened');
    assert.equal(pop.querySelector('.pl-pop-count').textContent, '124 / 1,000');
    assert.match(pop.querySelector('.pl-pop-pct').textContent, /^12%/);
    const trendHead = pop.querySelector('.pl-pop-trend-head');
    assert.ok(trendHead, 'daily request curve heading rendered');
    assert.match(trendHead.textContent, /12\.4% · 124 \/ 1,000/);

    await loadSubscriptions();
    const subCard = subsEl.querySelector('#sp-account-71');
    assert.ok(subCard, 'subscription card rendered');
    assert.equal(subCard.querySelector('.sp-cg-val').textContent, '12.4%');
    subCard.click();
    const detailCount = subsEl.querySelector('.cp-fen-count');
    assert.ok(detailCount, 'drawer request count detail rendered');
    assert.equal(detailCount.textContent, '124 / 1,000 requests');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});

test('plans ribbon and subscriptions screen display unreadSentence and keep it across selection and Escape', async () => {
  const nowIso = new Date().toISOString();
  const reqAccount = {
    id: 72,
    provider: 'custom-req',
    provider_label: 'CustomReq',
    label: 'Pool',
    billing_tier: 'free',
    machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }],
    quotas: [{ window: 'day', utilization: 10, unit: 'percent', measured_at: nowIso }],
    quota_readable: { state: 'yes' },
  };
  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [reqAccount], unread: ['account_usage'] }) };
    }
    if (url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [reqAccount] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection/panel')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ accounts: [], levels: [], unread: ['project_index'] }) };
    }
    if (url.startsWith('/api/v3/ui/model-selection')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [], models: [], choices: [], levels: {} }) };
    }
    return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ sessions: [] }) };
  });

  try {
    const ribbonEl = new dom.FakeNode('div');
    ribbonEl.id = 'forfaits';
    const subsEl = new dom.FakeNode('div');
    subsEl.id = 'view-abonnements';
    subsEl.classList.add('on');
    dom.body.appendChild(ribbonEl);
    dom.body.appendChild(subsEl);

    const { refreshPlans } = await import('../../../web/js/plans/plans.ts');
    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.ts');
    const { unreadSentence } = await import('../../../web/js/core/unread-pure.js');
    setAppLanguage('en');

    await refreshPlans();
    const ribbonLine = ribbonEl.querySelector('.error-line');
    assert.ok(ribbonLine, 'plans ribbon unread line rendered');
    assert.equal(ribbonLine.textContent, unreadSentence(['account_usage'], 'en'));

    await loadSubscriptions();
    const wantSubsText = unreadSentence(['project_index', 'account_usage'], 'en');
    assert.equal(subsEl.querySelector('.error-line')?.textContent, wantSubsText);

    subsEl.querySelector('#sp-account-72').click();
    assert.equal(subsEl.querySelector('.error-line')?.textContent, wantSubsText);

    const esc = (globalThis.document.listeners.keydown || []);
    for (const fn of esc) fn({ key: 'Escape' });
    assert.equal(subsEl.querySelector('.error-line')?.textContent, wantSubsText);
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
