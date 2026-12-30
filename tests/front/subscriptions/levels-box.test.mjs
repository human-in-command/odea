import assert from 'node:assert/strict';
import { test } from 'node:test';

import { setAppLanguage, tp } from '../../../web/js/i18n/i18n-pure.ts';

function installMinimalDom() {
  const saved = {
    window: globalThis.window,
    document: globalThis.document,
    Node: globalThis.Node,
    addEventListener: globalThis.addEventListener,
    removeEventListener: globalThis.removeEventListener,
    location: globalThis.location,
    localStorage: globalThis.localStorage,
    matchMedia: globalThis.matchMedia,
  };
  class FakeNode {
    constructor(tag) {
      this.tagName = String(tag).toUpperCase();
      this.children = [];
      this.parentNode = null;
      this.attributes = {};
      this.style = {};
      this.value = '';
      this.id = '';
      this.className = '';
      this._text = '';
      this.listeners = new Map();
    }
    get textContent() { return this.children.length ? this.children.map((c) => c.textContent).join('') : this._text; }
    set textContent(v) { this.children = []; this._text = String(v ?? ''); }
    setAttribute(k, v) {
      this.attributes[k] = String(v);
      if (k === 'class') this.className = String(v);
      if (k === 'id') this.id = String(v);
    }
    appendChild(child) {
      if (child.parentNode) child.parentNode.children = child.parentNode.children.filter((c) => c !== child);
      child.parentNode = this;
      this.children.push(child);
      return child;
    }
    addEventListener(type, fn) {
      if (!this.listeners.has(type)) this.listeners.set(type, []);
      this.listeners.get(type).push(fn);
    }
    querySelectorAll(sel) {
      const cls = sel.startsWith('.') ? sel.slice(1) : '';
      const out = [];
      const walk = (n) => {
        for (const c of n.children || []) {
          if (cls && String(c.className || '').split(/\s+/).includes(cls)) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    }
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
  }
  globalThis.Node = FakeNode;
  globalThis.addEventListener = () => {};
  globalThis.removeEventListener = () => {};
  globalThis.location = { pathname: '/', search: '', hash: '' };
  globalThis.localStorage = { getItem: () => null, setItem: () => {} };
  globalThis.matchMedia = () => ({ matches: false, addEventListener: () => {}, removeEventListener: () => {} });
  globalThis.window = globalThis;
  globalThis.document = {
    head: new FakeNode('head'),
    body: new FakeNode('body'),
    documentElement: new FakeNode('html'),
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    createElement: (tag) => new FakeNode(tag),
    createTextNode: (t) => Object.assign(new FakeNode('#text'), { _text: String(t) }),
    createDocumentFragment: () => new FakeNode('#fragment'),
  };
  return () => {
    globalThis.window = saved.window;
    globalThis.document = saved.document;
    globalThis.Node = saved.Node;
    globalThis.addEventListener = saved.addEventListener;
    globalThis.removeEventListener = saved.removeEventListener;
    globalThis.location = saved.location;
    globalThis.localStorage = saved.localStorage;
    globalThis.matchMedia = saved.matchMedia;
  };
}

test('multi-quota drawer shows the levels title once and keeps a row and restore button for a level cleared by a choice', async () => {
  const restoreDom = installMinimalDom();
  try {
    const { levelBoxes } = await import('../../../web/js/subscriptions/subscriptions-levels-box.ts');
    setAppLanguage('en');
    const account = {
      id: 2,
      provider: 'google',
      preferred_tool: 'gemini',
      allowances: [{ quota_key: 'gemini', state: 'open' }, { quota_key: 'claude-gpt', state: 'open' }],
    };
    const view = {
      models: [
        { provider: 'google', tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10], quota_key: 'gemini' },
        { provider: 'google', tool: 'gemini', model: 'gemini-4-neon', effort: '', rank: 10, default_rank: 10, current: false, serves_ranks: [10], quota_key: 'claude-gpt' },
      ],
      choices: [],
      level_slots: [
        { account_id: 2, quota_key: 'gemini', rank: 10, tool: 'gemini', model: 'gemini-4-hydrogen', effort: '', source: 'default' },
        { account_id: 2, quota_key: 'gemini', rank: 30, tool: 'gemini', model: null, effort: null, source: 'choice' },
        { account_id: 2, quota_key: 'gemini', rank: 40, tool: null, model: null, effort: null, source: 'none' },
      ],
    };
    const root = levelBoxes(account, view, globalThis.document.createElement('div'), async () => {});
    assert.ok(root);
    assert.equal(root.className, 'sp-levels-quotas');
    assert.equal(root.querySelectorAll('.sp-h').length, 1);
    assert.equal(root.querySelector('.sp-h').textContent, tp('abonnements.levels_title'));

    const quotaBlocks = root.querySelectorAll('.sp-levels-quota');
    assert.equal(quotaBlocks.length, 2);
    const geminiRows = quotaBlocks[0].querySelectorAll('.sp-l');
    assert.equal(geminiRows.length, 2);

    const clearedRow = geminiRows[1];
    assert.equal(clearedRow.querySelector('.sp-lv').textContent, 'Advanced');
    const sel = clearedRow.querySelector('.sp-model');
    assert.equal(sel.value, '');
    assert.equal(sel.className, 'sp-model none');
    const restoreBtn = clearedRow.querySelector('.sp-link');
    assert.ok(restoreBtn);
    assert.equal(restoreBtn.textContent, tp('abonnements.restore'));
  } finally {
    restoreDom();
  }
});

test('an API account has no automatic levels box', async () => {
  const restoreDom = installMinimalDom();
  try {
    const { levelBoxes } = await import('../../../web/js/subscriptions/subscriptions-levels-box.ts');
    const view = {
      models: [{ provider: 'google', tool: 'gemini', model: 'm', effort: '', rank: 10, default_rank: 10, current: true, serves_ranks: [10] }],
      choices: [],
    };
    const draw = (type) => levelBoxes({ id: 2, provider: 'google', type }, view,
      globalThis.document.createElement('div'), async () => {});
    assert.ok(draw('subscription'));
    assert.equal(draw('api'), null);
  } finally {
    restoreDom();
  }
});
