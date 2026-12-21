// Pure unit and fake-DOM tests for the multi-scope 7-day activity view: one stacked
// curve per scope in canonical order, each scaled to its own peak with its own color dot,
// short label and peak text, while the global header omits a misleading merged peak and
// keeps the 7-day token tooltip.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { scopeCurveModels } from '../../../web/js/plans/plan-metering.js';
import { setAppLanguage } from '../../../web/js/i18n/i18n-pure.js';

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
      this.textContent = '';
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
    appendChild(child) {
      if (child) { child.parentNode = this; this.children.push(child); }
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
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; }
    querySelectorAll(sel) {
      const out = [];
      const wantClass = sel.startsWith('.') ? sel.slice(1) : null;
      const wantTag = !wantClass ? sel.toUpperCase() : null;
      const walk = (node) => {
        for (const child of node.children || []) {
          if ((wantClass && child.classList.contains(wantClass)) || (wantTag && child.tagName === wantTag)) {
            out.push(child);
          }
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
    querySelector: (sel) => body.querySelector(sel),
    querySelectorAll: (sel) => body.querySelectorAll(sel),
  };
  return () => {
    for (const [k, v] of Object.entries(saved)) {
      if (v === undefined) delete globalThis[k];
      else globalThis[k] = v;
    }
  };
}

test('scopeCurveModels scales each scope to its own peak and computes segments, isolated dots and end point', () => {
  setAppLanguage('en');
  try {
    const models = scopeCurveModels([
      { scope: 'gemini', points: [0, null, 3.1, 6.2], total: 9.3, peak: 6.2 },
      { scope: 'claude-gpt', points: [0, 40, null, 20], total: 60, peak: 40 },
    ], { step: 4, days: 7, width: 168, height: 28 });

    assert.equal(models.length, 2);
    assert.equal(models[0].scope, 'gemini');
    assert.equal(models[0].label, 'Gem');
    assert.equal(models[0].cls, 'a');
    assert.equal(models[0].peak, 6.2);
    assert.equal(models[0].peakText, 'peak 6.2%/4 h');
    assert.match(models[0].aria, /^Gem — /);
    // Point 0 is isolated (followed by null), points 2..3 form one segment, point 3 is endPoint.
    assert.deepEqual(models[0].isolatedPoints, [{ cx: '0.0', cy: '26.5' }]);
    assert.equal(models[0].segments.length, 1);
    assert.equal(models[0].segments[0].lineD, 'M112.0 14.0L168.0 1.5');
    assert.equal(models[0].segments[0].areaD, 'M112.0 14.0L168.0 1.5L168.0 27L112.0 27Z');
    assert.deepEqual(models[0].endPoint, { cx: '168.0', cy: '1.5' });

    // Second scope scales to its own peak (40), so value 40 reaches top y = 1.5,
    // and trailing single point at index 3 is endPoint rather than isolatedPoints.
    assert.equal(models[1].scope, 'claude-gpt');
    assert.equal(models[1].cls, 'b');
    assert.equal(models[1].peakText, 'peak 40%/4 h');
    assert.deepEqual(models[1].isolatedPoints, []);
    assert.equal(models[1].segments.length, 1);
    assert.equal(models[1].segments[0].lineD, 'M0.0 26.5L56.0 1.5');
    assert.deepEqual(models[1].endPoint, { cx: '168.0', cy: '14.0' });

    assert.deepEqual(scopeCurveModels([]), []);
    assert.deepEqual(scopeCurveModels(null), []);
  } finally {
    setAppLanguage('fr');
  }
});

test('renderDetailPopover draws multi-scope stacked curves without merged peak in header', async () => {
  const restore = installFakeDom();
  try {
    const { renderDetailPopover } = await import('../../../web/js/plans/plans-popover.js');
    setAppLanguage('en');

    const pop = renderDetailPopover({
      provider: 'google',
      name: 'Google',
      fullLabel: 'Google',
      tokens7d: 120000,
      cs: [{ id: 5, provider: 'google', label: 'Google', quotas: [] }],
      qs: [],
      credit: [2, 3, 40, 20],
      creditScopes: [
        { scope: 'gemini', points: [0, null, 3.1, 6.2], total: 9.3, peak: 6.2 },
        { scope: 'claude-gpt', points: [0, 40, null, 20], total: 60, peak: 40 },
      ],
      period: { step: 4, days: 7 },
      deltas: [],
      forecasts: [],
    }, Date.parse('2026-12-14T10:00:00Z'), () => {});

    const head = pop.querySelector('.pl-pop-trend-head');
    assert.ok(head, 'trend header rendered');
    assert.equal(head.title, '120 k tokens over 7 d (sessions followed by Odea)', '7-day token tooltip stays on header');
    assert.equal(head.children.length, 1, 'multi-scope header omits the right-side merged peak');

    const curvesWrap = pop.querySelector('.pl-pop-curves');
    assert.ok(curvesWrap, 'stacked curves container rendered');
    const rows = pop.querySelectorAll('.pl-pop-scope-curve');
    assert.equal(rows.length, 2, 'one row per scope');
    assert.deepEqual(
      pop.querySelectorAll('.pl-pop-scope-curve-peak').map((n) => n.textContent),
      ['peak 6.2%/4 h', 'peak 40%/4 h'],
    );
    assert.ok(pop.querySelector('.pl-pop-curves-axis'), 'shared 7d/24h axis rendered');
    assert.equal(pop.querySelectorAll('.pl-pop-curve-leg').length, 0, 'legacy legend removed');
    // Each row SVG contains its own path elements scaled independently.
    assert.ok(rows[0].querySelectorAll('path').length >= 2);
    assert.ok(rows[1].querySelectorAll('path').length >= 2);
  } finally {
    setAppLanguage('fr');
    restore();
  }
});
