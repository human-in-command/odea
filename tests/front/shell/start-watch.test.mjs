// Unit tests: a start that fails is retried once, then said. A module that is not loaded
// (network cut) reloads the page once, then shows the failure — never a loop.
//
// COMMAND (from the repository root):
//   node --test tests/front/shell/start-watch.test.mjs
//
// theme-boot.js is a classic script: it runs once, on import, against this minimal page.
// A reload keeps the tab's storage and gets a fresh document: `newPage` does the same.

import test from 'node:test';
import assert from 'node:assert/strict';

const stored = new Map();
const classes = new Set();
const listeners = [];
let reloads = 0;
let refused = false;
const window = {
  localStorage: { getItem: () => null },
  sessionStorage: {
    getItem: (k) => { if (refused) throw new Error('refused'); return stored.has(k) ? stored.get(k) : null; },
    setItem: (k, v) => stored.set(k, v),
    removeItem: (k) => stored.delete(k),
  },
  navigator: { language: 'en-GB' },
  location: { reload: () => { reloads += 1; } },
  setTimeout: (fn) => fn(),
  addEventListener: (type, fn, capture) => listeners.push({ type, fn, capture }),
};
const root = { dataset: {}, lang: 'fr', classList: { add: (c) => classes.add(c) } };
globalThis.window = window;
globalThis.document = { documentElement: root, querySelectorAll: () => [] };
globalThis.getComputedStyle = () => ({ getPropertyValue: () => '' });

await import('../../../web/js/theme-boot.js');

function newPage() { classes.clear(); reloads = 0; }
function newTab() { newPage(); stored.clear(); refused = false; }
function lose(target = { tagName: 'SCRIPT', type: 'module' }) {
  for (const l of listeners) if (l.type === 'error' && l.capture) l.fn({ target });
}

test('a module not loaded: one reload, then the failure message, never a loop', () => {
  newTab();
  lose();
  assert.equal(reloads, 1);
  assert.ok(!classes.has('boot-failure'));
  for (let i = 0; i < 3; i += 1) {
    newPage();
    lose();
    assert.equal(reloads, 0);
    assert.ok(classes.has('boot-failure'));
  }
});

test('after a successful start, a later failure reloads once again', () => {
  newTab();
  lose();
  newPage();
  window.odeaBoot.started();
  newPage();
  window.odeaBoot.failed();
  assert.equal(reloads, 1);
});

test('storage refused: no automatic reload, the message at once', () => {
  newTab();
  refused = true;
  lose();
  assert.equal(reloads, 0);
  assert.ok(classes.has('boot-failure'));
});

test('a lost image or a classic script does not fail the start', () => {
  newTab();
  lose({ tagName: 'IMG' });
  lose({ tagName: 'SCRIPT', type: '' });
  assert.equal(reloads, 0);
  assert.equal(classes.size, 0);
});

test('the start notice follows the language of the browser', () => {
  assert.equal(root.lang, 'en');
});

test('retry reloads the address as it is, so that an invitation is not lost', () => {
  newTab();
  let held = 0;
  const click = (hit) => {
    for (const l of listeners) {
      if (l.type === 'click') l.fn({ target: { closest: () => hit }, preventDefault: () => { held += 1; } });
    }
  };
  click(null);
  assert.equal(reloads, 0);
  click({});
  assert.equal(reloads, 1);
  assert.equal(held, 1);
});
