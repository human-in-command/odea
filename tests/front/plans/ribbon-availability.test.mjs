// Pure unit and fake-DOM tests of the "can I still work" rule (#910): one pure function
// decides availability for the header ribbon groups and the Subscriptions screen alike —
// connected, not suspended, no full main-scope window still running, no retry pause
// running; ended windows and pauses count as available, a missing or old reading never
// means full, a provider whose rows all come from refusals has no meter, and a local
// provider answers by its live state. The old group sentences are gone, replaced by
// "N sur M disponibles" / "N of M available".
//
// COMMAND (from the repository root):
//   node --test tests/front/plans/ribbon-availability.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  providerHasMeter,
  subscriptionAvailable,
} from '../../../web/js/plans/subscription-availability-pure.js';
import {
  bareUnmeasuredEntry,
  ribbonGroupSummary,
} from '../../../web/js/plans/plan-metering-ribbon-pure.js';
import { noMeterRestLine } from '../../../web/js/subscriptions/subscriptions-view-pure.js';
import { DICT, setAppLanguage, tn } from '../../../web/js/i18n/i18n-pure.js';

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
    activeElement: null,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
    getElementById: (id) => body.querySelector(`#${id}`),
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

const NOW = Date.parse('2026-12-16T12:00:00Z');
const FRESH = '2026-12-16T11:55:00Z';
const STALE = '2026-12-16T10:00:00Z';
const WEEK_RESET = '2026-12-23T09:00:00Z';
const PAST_RESET = '2026-12-15T09:00:00Z';

const acct = (provider, extra = {}) => ({
  id: 1, provider, label: provider,
  machines: [{ machine: 'desk', tools: [], state: 'confirmed' }],
  quotas: [],
  ...extra,
});
const quota = (extra = {}) => ({
  scope: '', window: 'week', utilization: 40,
  measured_at: FRESH, resets_at: WEEK_RESET,
  ...extra,
});
const mkLocal = (binding) => ({
  id: 7, type: 'local', billing_tier: 'local', provider: 'ollama', label: 'Ollama',
  installations: [{ tool: 'opencode', accounts: [{ tool_account_id: 7, ...binding }] }],
});

test('providerHasMeter: a row read from the meter counts, a row written after a refusal does not', () => {
  assert.equal(providerHasMeter([acct('opencode', { quotas: [quota({ source: 'connector' })] })]), true);
  assert.equal(providerHasMeter([acct('opencode', {
    quotas: [quota({ source: 'out_of_credit' }), quota({ source: 'connector' })],
  })]), true);
  assert.equal(providerHasMeter([acct('opencode', { quotas: [quota({ source: 'out_of_credit' })] })]), false);
  assert.equal(providerHasMeter([acct('opencode')]), false);
  assert.equal(providerHasMeter([acct('opencode', { quotas: [quota()] })]), true);
  assert.equal(providerHasMeter(null), false);
});

test('subscriptionAvailable: a full main-scope window still running is not available, an ended one is', () => {
  const fullRunning = acct('anthropic', { quotas: [quota({ utilization: 100 })] });
  const v = subscriptionAvailable({ cs: [fullRunning] }, NOW);
  assert.equal(v.available, false);
  assert.equal(v.excluded, false);
  assert.equal(v.reason, 'full');

  const fullEnded = acct('anthropic', { quotas: [quota({ utilization: 100, resets_at: PAST_RESET })] });
  assert.equal(subscriptionAvailable({ cs: [fullEnded] }, NOW).available, true);

  const fullSecondary = acct('anthropic', { quotas: [
    quota({ utilization: 20 }),
    { scope: 'opus', window: 'week', utilization: 100, measured_at: FRESH, resets_at: WEEK_RESET },
  ] });
  assert.equal(subscriptionAvailable({ cs: [fullSecondary] }, NOW).available, true);

  const fullShort = acct('anthropic', { quotas: [
    quota({ window: 'week', utilization: 40 }),
    quota({ window: '5h', utilization: 100 }),
  ] });
  assert.equal(subscriptionAvailable({ cs: [fullShort] }, NOW).available, false);
  const fullShortEnded = acct('anthropic', { quotas: [
    quota({ window: 'week', utilization: 40 }),
    quota({ window: '5h', utilization: 100, resets_at: PAST_RESET }),
  ] });
  assert.equal(subscriptionAvailable({ cs: [fullShortEnded] }, NOW).available, true);

  const oldFull = acct('anthropic', { quotas: [quota({ utilization: 100, measured_at: STALE })] });
  assert.equal(subscriptionAvailable({ cs: [oldFull] }, NOW).available, false);
  assert.equal(subscriptionAvailable({ cs: [oldFull] }, NOW).reason, 'full');
  const oldFullEnded = acct('anthropic', {
    quotas: [quota({ utilization: 100, measured_at: STALE, resets_at: PAST_RESET })],
  });
  assert.equal(subscriptionAvailable({ cs: [oldFullEnded] }, NOW).available, true);
  const oldFullNoReset = acct('anthropic', {
    quotas: [quota({ utilization: 100, measured_at: STALE, resets_at: null })],
  });
  assert.equal(subscriptionAvailable({ cs: [oldFullNoReset] }, NOW).available, true);
  const freshNoReset = acct('anthropic', { quotas: [quota({ utilization: 100, resets_at: null })] });
  assert.equal(subscriptionAvailable({ cs: [freshNoReset] }, NOW).available, true);
});

test('subscriptionAvailable: a running retry pause is not available, an ended one is', () => {
  const running = acct('xai', { retry_at: '2026-12-16T12:40:00Z' });
  const v = subscriptionAvailable({ cs: [running] }, NOW);
  assert.equal(v.available, false);
  assert.equal(v.excluded, false);
  assert.equal(v.reason, 'retry');
  assert.equal(v.retryUntil, Date.parse('2026-12-16T12:40:00Z'));

  const ended = acct('xai', { retry_at: '2026-12-16T11:30:00Z' });
  assert.equal(subscriptionAvailable({ cs: [ended] }, NOW).available, true);
});

test('subscriptionAvailable: a provider without a meter is available, or in its backoff', () => {
  const refused = acct('opencode', { quotas: [quota({ utilization: 100, source: 'out_of_credit' })] });
  const v = subscriptionAvailable({ cs: [refused] }, NOW);
  assert.equal(v.available, true);
  assert.equal(v.noMeter, true);

  const pausing = acct('opencode', {
    quotas: [quota({ utilization: 100, source: 'out_of_credit' })],
    retry_at: '2026-12-16T12:40:00Z',
  });
  const vp = subscriptionAvailable({ cs: [pausing] }, NOW);
  assert.equal(vp.available, false);
  assert.equal(vp.excluded, false);
  assert.equal(vp.reason, 'retry');
});

test('subscriptionAvailable: suspended and unconnected accounts are out of both numbers', () => {
  const suspended = acct('anthropic', { suspended: true, quotas: [quota()] });
  const vs = subscriptionAvailable({ cs: [suspended] }, NOW);
  assert.equal(vs.available, false);
  assert.equal(vs.excluded, true);
  assert.equal(vs.reason, 'suspended');

  const synth = acct('mistral', { machines: [] });
  const vu = subscriptionAvailable({ cs: [synth] }, NOW);
  assert.equal(vu.available, false);
  assert.equal(vu.excluded, true);
  assert.equal(vu.reason, 'unconnected');
});

test('subscriptionAvailable: one available account is enough for a provider carrying several', () => {
  const full = acct('xai', { id: 1, quotas: [quota({ utilization: 100 })] });
  const fresh = acct('xai', { id: 2, quotas: [quota({ utilization: 10 })] });
  assert.equal(subscriptionAvailable({ cs: [full, fresh] }, NOW).available, true);
});

test('subscriptionAvailable: one suspended account never hides a full or paused sibling', () => {
  const suspended = acct('xai', { id: 1, suspended: true });
  const full = acct('xai', { id: 2, quotas: [quota({ utilization: 100 })] });
  const v = subscriptionAvailable({ cs: [suspended, full] }, NOW);
  assert.equal(v.available, false);
  assert.equal(v.excluded, false);
  assert.equal(v.reason, 'full');

  const offline = mkLocal({ status: 'offline', available: false, available_slots: 0, max_slots: 1 });
  const allOut = subscriptionAvailable({
    cs: [acct('xai', { id: 1, suspended: true }), offline],
  }, NOW);
  assert.equal(allOut.available, false);
  assert.equal(allOut.excluded, true);
});

test('subscriptionAvailable: a local provider answers by its live state, only offline excluded', () => {
  const ready = mkLocal({ available: true, status: 'ready', warm: true, max_slots: 4, available_slots: 3 });
  const cold = mkLocal({ available: true, status: 'ready', warm: false, max_slots: 2, available_slots: 2 });
  const busy = mkLocal({ available: true, status: 'busy', warm: true, max_slots: 4, available_slots: 0 });
  for (const c of [ready, cold, busy]) {
    const v = subscriptionAvailable({ cs: [c] }, NOW);
    assert.equal(v.available, true);
    assert.equal(v.excluded, false);
  }
  const offline = mkLocal({ status: 'offline', available: false, available_slots: 0, max_slots: 1 });
  const vo = subscriptionAvailable({ cs: [offline] }, NOW);
  assert.equal(vo.available, false);
  assert.equal(vo.excluded, true);
  assert.equal(vo.reason, 'offline');
});

test('bareUnmeasuredEntry: a provider refused out of credit gets the sober entry, not a guessed gauge', () => {
  const refused = [acct('opencode', { quotas: [quota({ utilization: 100, source: 'out_of_credit' })] })];
  const entry = bareUnmeasuredEntry(refused, 'OpenCode Zen', null);
  assert.equal(entry.unmeasured, true);
  assert.equal(entry.unconnected, undefined);
  assert.equal(bareUnmeasuredEntry([acct('opencode', { quotas: [quota({ source: 'connector' })] })], 'OpenCode Zen', null), null);
});

test('ribbonGroupSummary: the group counts available providers and names the excluded ones', () => {
  const items = [
    { name: 'Claude', cs: [acct('anthropic', { quotas: [quota()] })] },
    { name: 'Grok', cs: [acct('xai', { quotas: [quota({ utilization: 100 })] })] },
    { name: 'Zen', cs: [acct('opencode', { quotas: [quota({ utilization: 100, source: 'out_of_credit' })] })] },
    { name: 'Mistral', cs: [acct('mistral', { machines: [] })] },
    { name: 'GLM', cs: [acct('zai', { suspended: true })] },
  ];
  const s = ribbonGroupSummary(items, NOW);
  assert.equal(s.total, 3);
  assert.equal(s.availableCount, 2);
  assert.deepEqual(s.excluded, [
    { name: 'Mistral', reason: 'unconnected' },
    { name: 'GLM', reason: 'suspended' },
  ]);
});

test('ribbonGroupSummary: the local group says how many are available, an offline one excluded', () => {
  const s = ribbonGroupSummary([
    { name: 'Ollama', cs: [mkLocal({ available: true, status: 'ready', warm: true, max_slots: 4, available_slots: 3 })] },
    { name: 'vLLM', cs: [mkLocal({ status: 'offline', available: false, available_slots: 0, max_slots: 1 })] },
  ], NOW);
  assert.equal(s.total, 1);
  assert.equal(s.availableCount, 1);
  assert.deepEqual(s.excluded, [{ name: 'vLLM', reason: 'offline' }]);
  assert.equal(s.tier, 'open');
});

test('noMeterRestLine: the refused card shows its next try, else "Available", never a gauge', () => {
  setAppLanguage('fr');
  const refused = acct('opencode', {
    quotas: [quota({ utilization: 100, source: 'out_of_credit' })],
    retry_at: '2026-12-16T12:40:00Z',
  });
  const line = noMeterRestLine(refused, NOW);
  assert.equal(line.kind, 'retry');
  assert.equal(line.text, 'refuse, nouvel essai dans 40 min');

  const calm = acct('opencode', { quotas: [quota({ utilization: 100, source: 'out_of_credit' })] });
  assert.deepEqual(noMeterRestLine(calm, NOW), { kind: 'available', text: 'Disponible' });

  assert.equal(noMeterRestLine(acct('anthropic', { quotas: [quota({ source: 'connector' })] }), NOW), null);
  assert.equal(noMeterRestLine(acct('xai'), NOW), null);
  assert.equal(noMeterRestLine(mkLocal({ status: 'offline', available: false, available_slots: 0, max_slots: 1 }), NOW), null);

  setAppLanguage('en');
  assert.equal(noMeterRestLine(refused, NOW).text, 'refusing, next try in 40 min');
  assert.equal(noMeterRestLine(calm, NOW).text, 'Available');
  setAppLanguage('fr');
});

test('the #910 keys read in FR and EN, the old group texts are gone', () => {
  for (const k of ['forfaits.group_avail_one', 'forfaits.group_avail_many',
    'forfaits.refusing_retry', 'abonnements.no_meter_available']) {
    assert.ok(DICT.fr[k], `missing FR key: ${k}`);
    assert.ok(DICT.en[k], `missing EN key: ${k}`);
    assert.notEqual(DICT.fr[k], DICT.en[k], `FR and EN alike: ${k}`);
  }
  assert.equal(DICT.fr['forfaits.group_avail_one'], '{n} sur {total} disponible');
  assert.equal(DICT.fr['forfaits.group_avail_many'], '{n} sur {total} disponibles');
  assert.equal(DICT.en['forfaits.group_avail_many'], '{n} of {total} available');
  assert.equal(tn('forfaits.group_avail', 2, { total: 5 }), '2 sur 5 disponibles');
  assert.equal(tn('forfaits.group_avail', 1, { total: 5 }), '1 sur 5 disponible');
  for (const gone of ['forfaits.group_avg', 'forfaits.group_count_one', 'forfaits.group_count_many',
    'forfaits.group_saturated_one', 'forfaits.group_saturated_many', 'forfaits.group_full_one',
    'forfaits.group_full_many', 'forfaits.group_active_plus_one', 'forfaits.group_active_plus_many']) {
    assert.equal(DICT.fr[gone], undefined, `old FR key still there: ${gone}`);
    assert.equal(DICT.en[gone], undefined, `old EN key still there: ${gone}`);
  }
});

test('ribbon and Subscriptions screen render sober refused entry and N of M available group head', async () => {
  const freshIso = new Date().toISOString();
  const retryIso = new Date(Date.now() + 25 * 60 * 1000).toISOString();
  const futureReset = new Date(Date.now() + 5 * 86400 * 1000).toISOString();
  const refusedAcc = {
    id: 81,
    provider: 'opencode',
    provider_label: 'OpenCode',
    label: 'OpenCode Zen',
    billing_tier: 'free',
    machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }],
    quotas: [{ scope: '', window: 'week', utilization: 100, source: 'out_of_credit', measured_at: freshIso, resets_at: futureReset }],
    retry_at: retryIso,
  };
  const freeOk = {
    id: 82,
    provider: 'openrouter',
    provider_label: 'OpenRouter',
    label: 'Free Pool',
    billing_tier: 'free',
    machines: [{ machine: 'desk', tools: ['opencode'], state: 'confirmed' }],
    quotas: [{ scope: '', window: 'week', utilization: 20, source: 'connector', measured_at: freshIso, resets_at: futureReset }],
  };
  const paidOk = {
    id: 83,
    provider: 'anthropic',
    provider_label: 'Claude',
    label: 'Claude Pro',
    billing_tier: 'paid',
    machines: [{ machine: 'desk', tools: ['claude-code'], state: 'confirmed' }],
    quotas: [{ scope: '', window: 'week', utilization: 35, source: 'connector', measured_at: freshIso, resets_at: futureReset }],
  };

  const dom = installFakeDom(async (url) => {
    if (url.startsWith('/api/v3/ui/quotas/history')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ measurements: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas/forecast')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ forecasts: [] }) };
    }
    if (url.startsWith('/api/v3/ui/quotas') || url.startsWith('/api/v3/machines') || url.startsWith('/api/v3/ui/tool-accounts')) {
      return { ok: true, status: 200, headers: { get: () => null }, json: async () => ({ tool_accounts: [refusedAcc, freeOk, paidOk] }) };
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

    const { refreshPlans } = await import('../../../web/js/plans/plans.js');
    const { loadSubscriptions } = await import('../../../web/js/subscriptions/subscriptions.js');
    setAppLanguage('en');

    await refreshPlans();
    const groupSubs = ribbonEl.querySelectorAll('.pl-group-sub').map((n) => n.textContent);
    assert.deepEqual(groupSubs, ['1 of 2 available', '1 of 1 available']);

    const refusedCard = ribbonEl.querySelector('[data-provider="opencode:81"]');
    assert.ok(refusedCard, 'refused provider renders a ribbon card');
    assert.equal(refusedCard.querySelector('.pl-gauge-long'), null, 'refused provider gets no guessed gauge');
    const stateWord = refusedCard.querySelector('.pl-state-word');
    assert.ok(stateWord && stateWord.classList.contains('is-warn'), 'refused provider shows warn state word');
    assert.equal(stateWord.textContent, 'Refusing');

    refusedCard.click();
    await new Promise((r) => setTimeout(r, 10));
    const foot = ribbonEl.querySelector('.pl-pop-foot');
    assert.ok(foot && /refusing, next try in/.test(foot.textContent), 'popover footer carries refusing_retry sentence');

    await loadSubscriptions();
    const subRefused = subsEl.querySelector('#sp-account-81');
    assert.ok(subRefused, 'Subscriptions card rendered for refused account');
    const unm = subRefused.querySelector('.cp-unmeasured');
    assert.ok(unm && /refusing, next try in/.test(unm.textContent), 'Subscriptions card shows noMeterRestLine');
  } finally {
    setAppLanguage('fr');
    dom.restore();
  }
});
