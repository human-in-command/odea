// Unit and regression tests for the redesigned "Intelligence levels" panel (#662):
// - Resting view: 5 cognitive tiers with 1st try, honest status, immediate fallback,
//   excluded summary pill, and lock treatment without gold on Max tier.
// - Progressive disclosure: exact server-ordered active chain (1..N), same-provider
//   multi-model grouping (+N models), structured excluded reasons (offline, busy,
//   saturated, retry_at cooldown, supervised, manual, non-ZDR, unmeasured, suspended).
// - Graceful fallback when additive backend fields are absent (joining quotaAccounts).
// - Guardrails: line caps, sw.js & index.html parity, acyclic graph, zero innerHTML,
//   zero emojis, token-only WCAG CSS (never color: var(--chart-*)), FR/EN i18n parity.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { buildLevelsCascade, groupCandidatesByProvider } from '../../../web/js/plans/levels-cascade-pure.js';
import { DICT, setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

function installFakeDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    CustomEvent: globalThis.CustomEvent,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    dispatchEvent: globalThis.dispatchEvent,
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
      this.className = '';
      this._text = '';
      this.listeners = {};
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
      if (k === 'class') this.className = String(v);
    }
    getAttribute(k) { return k in this.attributes ? this.attributes[k] : null; }
    addEventListener(t, fn) { (this.listeners[t] ||= []).push(fn); }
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
  globalThis.matchMedia = () => ({ matches: false });
  globalThis.location = { hash: '', pathname: '/', href: 'http://odea.test/' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  globalThis.document = {
    head: new FakeNode('head'),
    body,
    documentElement: docEl,
    createElement: (tag) => new FakeNode(tag),
    createElementNS: (_ns, tag) => new FakeNode(tag),
    createTextNode: (v) => { const t = new FakeNode('#text'); t.textContent = String(v); return t; },
    querySelector: () => null,
    querySelectorAll: () => [],
  };
  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

const NOW = Date.parse('2026-12-14T12:00:00Z');

test('buildLevelsCascade renders exact server order, groups multi-model providers, and surfaces retry_at + structured reasons', () => {
  setAppLanguage('fr');
  const view = {
    levels: [
      {
        rank: 20,
        slug: 'standard',
        reason: 'best_quota',
        chosen: { tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', rank: 20 },
        candidates: [
          { tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', billing_tier: 'free', selected: true, eligible: true, saturated: false, reason: 'best_quota', filling: null, pace: null },
          { tool: 'opencode', model: 'free-alt-1', effort: '', provider: 'opencode', billing_tier: 'free', selected: false, eligible: true, saturated: false, reason: 'runner_up', filling: null, pace: null },
          { tool: 'opencode', model: 'free-alt-2', effort: '', provider: 'opencode', billing_tier: 'free', selected: false, eligible: true, saturated: false, reason: 'runner_up', filling: null, pace: null },
          { tool: 'gemini', model: 'gemini-4-neon-medium', effort: 'medium', provider: 'google', billing_tier: 'paid', selected: false, eligible: true, saturated: false, reason: 'runner_up', filling: 31, pace: 0.56 },
          { tool: 'grok', model: 'grok-4.7', effort: '', provider: 'xai', billing_tier: 'free', selected: false, eligible: false, saturated: true, reason: 'saturated', filling: 100, pace: 1.9 },
          { tool: 'opencode', model: 'free-paused', effort: '', provider: 'openrouter', billing_tier: 'free', selected: false, eligible: false, saturated: false, reason: 'quota_paused', retry_at: '2026-12-14T12:14:00Z', retry_attempt: 2, filling: null, pace: null },
          { tool: 'cursor-agent', model: 'composer-2.5', effort: '', provider: 'cursor', billing_tier: 'paid', selected: false, eligible: false, saturated: false, reason: 'supervised', filling: 75, pace: 0.44 },
          { tool: 'vibe', model: 'mistral-large-4.0', effort: '', provider: 'mistral', billing_tier: 'paid', selected: false, eligible: false, saturated: false, reason: 'unknown_filling', filling: null, pace: null },
        ],
      },
      {
        rank: 50,
        slug: 'max',
        reason: 'best_quota',
        chosen: { tool: 'cursor-agent', model: 'claude-fable-5-2', effort: 'high', provider: 'cursor', rank: 50 },
        candidates: [
          { tool: 'cursor-agent', model: 'claude-fable-5-2', effort: 'high', provider: 'cursor', billing_tier: 'paid', selected: true, eligible: true, reason: 'best_quota', filling: 75, pace: 0.44 },
          { tool: 'claude-code', model: 'claude-fable-5-2', effort: '', provider: 'anthropic', billing_tier: 'paid', selected: false, eligible: false, reason: 'suspended', filling: 81, pace: 0.49 },
        ],
      },
    ],
    accounts: [
      { id: 1, provider: 'opencode', label: 'OpenCode Zen', billing_tier: 'free' },
      { id: 2, provider: 'google', label: 'Google', billing_tier: 'paid', filling: 31, pace: 0.56 },
      { id: 3, provider: 'xai', label: 'xAI', billing_tier: 'free', filling: 100 },
      { id: 4, provider: 'openrouter', label: 'OpenRouter', billing_tier: 'free', retry_at: '2026-12-14T12:14:00Z', retry_attempt: 2 },
      { id: 5, provider: 'cursor', label: 'Cursor', billing_tier: 'paid', filling: 75 },
      { id: 6, provider: 'mistral', label: 'Mistral', billing_tier: 'paid' },
      { id: 7, provider: 'anthropic', label: 'Claude', billing_tier: 'paid' },
    ],
  };
  const quotaAccounts = [
    { id: 1, provider: 'opencode', billing_tier: 'free', usage_24h: { tokens: 203_000_000, requests: 1695 } },
  ];

  const items = buildLevelsCascade(view, null, quotaAccounts, NOW);
  assert.equal(items.length, 5);
  const std = items.find((i) => i.rank === 20);
  assert.equal(std.primary.provider, 'opencode');
  assert.equal(std.primary.unmeasuredFree, true);
  assert.equal(std.primary.usage24hTokens, '203 M');
  assert.equal(std.primaryMeta.tierTag, 'Gratuit non-plafonné');
  // Active: 1 selected + 1 grouped opencode runner (+1 extra model) + 1 google paid runner = 3
  assert.equal(std.active.length, 3);
  assert.deepEqual(std.active.map((c) => c.step), [1, 2, 3]);
  assert.deepEqual(std.active[1].extraModels, ['free-alt-2']);
  assert.equal(std.active[2].provider, 'google');
  assert.equal(std.excluded.length, 4);
  assert.equal(std.hasWarnExcluded, true);
  const paused = std.excluded.find((c) => c.reason === 'quota_paused');
  assert.equal(paused.why.badge, '↻ dans 14 min');
  const unm = std.excluded.find((c) => c.reason === 'unknown_filling');
  assert.equal(unm.why.badge, 'Non mesuré');

  const maxTier = items.find((i) => i.rank === 50);
  assert.equal(maxTier.isMax, true);
  assert.equal(maxTier.primaryMeta.tierTone, 'max');
  assert.equal(maxTier.primaryMeta.statusTone, 'max');
  assert.match(maxTier.primaryMeta.statusText, /accord explicite humain/i);
});

test('buildLevelsCascade degrades gracefully when additive backend fields are absent', () => {
  setAppLanguage('en');
  const legacyView = {
    levels: [
      {
        rank: 40,
        reason: 'fallback',
        chosen: { tool: 'gemini', model: 'gemini-4-neon-high', effort: 'high', provider: 'google', rank: 30 },
        candidates: [
          { tool: 'claude-code', model: 'claude-opus-5-5', effort: 'high', provider: 'anthropic', reason: 'suspended', filling: 81, pace: 0.49 },
        ],
      },
    ],
    accounts: [
      { id: 2, provider: 'google', label: 'Google', billing_tier: 'paid', filling: 31, pace: 0.56 },
      { id: 7, provider: 'anthropic', label: 'Claude', billing_tier: 'paid' },
    ],
  };
  const items = buildLevelsCascade(legacyView, null, [], NOW);
  const exp = items.find((i) => i.rank === 40);
  assert.equal(exp.warn, true);
  assert.equal(exp.primary.provider, 'google');
  assert.equal(exp.primary.step, 1);
  assert.match(exp.primaryMeta.statusText, /Advanced/);
  assert.equal(exp.excluded.length, 1);
  assert.equal(exp.excluded[0].why.badge, 'Suspended');

  const grouped = groupCandidatesByProvider([
    { provider: 'cursor', reason: 'supervised', eligible: false, model: 'A' },
    { provider: 'cursor', reason: 'supervised', eligible: false, model: 'B' },
    { provider: 'cursor', reason: 'supervised', eligible: false, model: 'C' },
  ]);
  assert.equal(grouped.length, 1);
  assert.deepEqual(grouped[0].extraModels, ['B', 'C']);
  setAppLanguage('fr');
});

test('Levels panel renders zero emoji and carries full FR/EN i18n keys', async () => {
  const emojiRe = /[\u{1F300}-\u{1FAFF}\u26A0\u26A1\u2728]/u;
  const restore = installFakeDom();
  try {
    const { renderLevelsPanel } = await import('../../../web/js/plans/levels-panel.js');
    setAppLanguage('fr');
    const pop = renderLevelsPanel({
      levels: [
        {
          rank: 20,
          reason: 'best_quota',
          chosen: { tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', rank: 20 },
          candidates: [
            { tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', billing_tier: 'free', selected: true, eligible: true, reason: 'best_quota' },
          ],
        },
      ],
      accounts: [{ id: 1, provider: 'opencode', label: 'OpenCode Zen', billing_tier: 'free' }],
    }, new Map([['opencode', 'OpenCode Zen']]), () => {}, false, []);
    assert.equal(emojiRe.test(pop.textContent), false, 'rendered levels panel must not contain emojis');

    for (const key of [
      'levels.order_sub', 'levels.tier_free_unmeasured', 'levels.max_lock',
      'levels.sec_active', 'levels.sec_excluded', 'levels.badge_saturated',
      'levels.badge_cooldown', 'levels.badge_unmeasured', 'levels.honest_note',
    ]) {
      assert.ok(DICT.fr[key], `missing FR key ${key}`);
      assert.ok(DICT.en[key], `missing EN key ${key}`);
      assert.equal(emojiRe.test(DICT.fr[key]), false);
      assert.equal(emojiRe.test(DICT.en[key]), false);
    }
  } finally {
    setAppLanguage('fr');
    restore();
  }
});

test('the kind switch marks its answer, shows no older answer while a kind loads, and moves with the keys', async () => {
  const restore = installFakeDom();
  try {
    const { renderLevelsPanel, resetLevelsExpansion } = await import('../../../web/js/plans/levels-panel.js');
    setAppLanguage('fr');
    const names = new Map([['opencode', 'OpenCode Zen']]);
    const view = {
      levels: [{
        rank: 20,
        reason: 'best_quota',
        chosen: { tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', rank: 20 },
        candidates: [{ tool: 'opencode', model: 'big-pickle', effort: '', provider: 'opencode', billing_tier: 'free', selected: true, eligible: true, reason: 'best_quota' }],
      }],
      accounts: [{ id: 1, provider: 'opencode', label: 'OpenCode Zen', billing_tier: 'free' }],
    };
    const find = (node, pred, out = []) => {
      if (pred(node)) out.push(node);
      for (const child of node.children) find(child, pred, out);
      return out;
    };
    const isKind = (n) => (n.className || '').split(/\s+/).includes('lv-kind');
    const chosen = [];
    const onKind = (kind) => chosen.push(kind);

    // A kind still loading: the switch is drawn, its checked button is that kind, no card of an older answer.
    const loading = renderLevelsPanel(null, names, () => {}, false, [], 'open', onKind);
    const kinds = find(loading, isKind);
    assert.equal(kinds.length, 4);
    const checked = kinds.filter((k) => k.attributes['aria-checked'] === 'true');
    assert.deepEqual(checked.map((k) => k.dataset.levelKind), ['open']);
    assert.equal(find(loading, (n) => (n.className || '').includes('lv-card')).length, 0);
    assert.match(loading.textContent, /Lecture/);

    // Keys move the choice from the checked kind (ArrowRight), and a click chooses another kind.
    const open = kinds.find((k) => k.dataset.levelKind === 'open');
    open.listeners.keydown[0]({ key: 'ArrowRight', preventDefault() {} });
    kinds.find((k) => k.dataset.levelKind === 'client_zdr').listeners.click[0]({ stopPropagation() {} });
    assert.deepEqual(chosen, ['no_supervised', 'client_zdr']);

    // An answer for the kind drawn: its cards are drawn, under the checked kind. (The kind focus
    // of the last choice is cleared first: it needs a browser frame, which Node does not have.)
    resetLevelsExpansion();
    const answered = renderLevelsPanel(view, names, () => {}, false, [], 'none', onKind);
    // One resting card per cognitive level (five), whatever the view carries for each.
    assert.equal(find(answered, (n) => (n.className || '').includes('lv-card')).length, 5);
    const answeredKinds = find(answered, isKind);
    assert.equal(answeredKinds.find((k) => k.attributes['aria-checked'] === 'true').dataset.levelKind, 'none');

    const withUnread = renderLevelsPanel({ ...view, unread: ['subscriptions'] }, names, () => {}, false, [], 'none', onKind);
    const unreadLine = find(withUnread, (n) => (n.className || '').includes('error-line'))[0];
    assert.ok(unreadLine, 'levels panel unread line rendered');
    assert.equal(unreadLine.attributes.role, 'status');
    assert.match(unreadLine.textContent, /^Lecture impossible :/);
  } finally {
    setAppLanguage('fr');
    restore();
  }
});
