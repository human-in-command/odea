// The wide "For You" screen draws the open card again when the panel list is read (#2360):
// the event `pt-boards-read` reaches `drawOpen`, which hides the shape when nothing is open.
import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const { dom } = installDom();
const handlers = {};
const wide = () => ({ matches: true, addEventListener() {}, removeEventListener() {} });
globalThis.window.matchMedia = wide;
globalThis.matchMedia = wide;
globalThis.window.addEventListener = (type, fn) => { handlers[type] = fn; };
globalThis.addEventListener ??= () => {};
globalThis.matchMedia = wide;
globalThis.Element ??= globalThis.Node;
globalThis.document.documentElement = { clientWidth: 1600 };
globalThis.window.innerHeight = 900;

const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');
const { mountFrieze } = await import('../../../web/js/for-you/for-you-frieze.js');

test('the event for read panels draws the open shape again, and hides it when nothing is open', () => {
  try {
    ptState.data = { questions: [], decks: [] };
    ptState.order = [];
    const layout = dom.makeEl('div');
    layout.dataset = {};
    mountFrieze(layout);
    const shape = layout.children[0];
    const list = layout.children[2];
    assert.ok(shape && list, 'the screen mounted its shape and its list');
    list.isConnected = true;
    shape.hidden = false;
    assert.equal(typeof handlers['pt-boards-read'], 'function', 'the screen listens for the event');
    handlers['pt-boards-read']();
    assert.equal(shape.hidden, true, 'drawOpen ran and found no open card');
  } finally {
    ptState.data = null;
  }
});
