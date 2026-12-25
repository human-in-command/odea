import { test } from 'node:test';
import assert from 'node:assert/strict';

const el = () => ({
  style: {}, hidden: false, textContent: '', attrs: {}, on: false,
  classList: { toggle(_name, state) { this.owner.on = state; }, remove() {} },
  setAttribute(name, value) { this.attrs[name] = value; },
});
const bar = { '.ov-f-cursor': el(), '.ov-f-trace': el(), '.ov-f-note': el(), '.ov-reading': el() };
for (const part of Object.values(bar)) part.classList.owner = part;
const clicks = [];
let clock = 1000;

globalThis.window = { matchMedia: () => ({ matches: false, addEventListener() {} }), addEventListener() {} };
globalThis.document = {
  addEventListener: (type, fn) => { if (type === 'click') clicks.push(fn); },
  querySelector: (selector) => bar[selector.replace('#ov-frise ', '')] ?? null,
  documentElement: { dataset: {} },
};
let former = null;
globalThis.localStorage = { getItem: () => former, setItem() {} };
Object.defineProperty(globalThis, 'performance', { value: { now: () => clock }, configurable: true });

const { bindTime, followBar, lookedAt } = await import('../../../web/js/network/network-forest-time.js');

const HOUR = 36e5, now = Date.UTC(2026, 11, 24, 12), since = now - 24 * HOUR;

const press = (selector) => {
  const target = { closest: (s) => (s === selector ? bar[selector] : null) };
  for (const fn of clicks) fn({ target, stopImmediatePropagation() {} });
};

test('play launched from a moment chosen on the bar moves the cursor, the hour and the button', () => {
  bindTime(() => true);
  const frame = () => {
    const at = lookedAt(now, 12, now - 6 * HOUR, since);
    followBar(now, at);
  };
  frame();
  bar['.ov-f-cursor'].style.left = '75%';
  press('.ov-reading');
  clock += 1000;
  frame();
  assert.ok(parseFloat(bar['.ov-f-cursor'].style.left) > 75, 'the cursor runs on');
  assert.equal(bar['.ov-f-note'].hidden, false);
  assert.notEqual(bar['.ov-f-note'].textContent, '');
  assert.equal(bar['.ov-reading'].on, true);
});

test('play from now crosses the day at twelve minutes a second, from a hundred minutes after its start', (t) => {
  t.mock.timers.enable({ apis: ['Date'], now });
  const at = () => lookedAt(now, null, null, since);
  at();
  press('.ov-reading');
  assert.equal(at(), since + 100 * 60000);
  clock += 1000;
  assert.equal(at(), since + 112 * 60000);
  press('.ov-reading');
});

test('the former view of the forest keeps its pace: twenty minutes back, a minute a second', (t) => {
  t.mock.timers.enable({ apis: ['Date'], now });
  former = '0';
  const at = () => lookedAt(now, 1, null, since);
  at();
  press('.ov-reading');
  assert.equal(at(), now - 20 * 60000);
  clock += 1000;
  assert.equal(at(), now - 19 * 60000);
});
