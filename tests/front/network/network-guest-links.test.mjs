// Unit and behavior tests for the lines of code gateway guests in the 3D Network view (agora#18):
// a guest writing in its thread gets the same line as an agent — width, full or dotted,
// halo, distance — by the activity of the thread; only a human's own line stays thin.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-guest-links.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const R = await import(STATIC + 'js/network/network-pure.js');

const thread = { id: 't:1', fil: { id: 1, __viv: 0.9 } };
const session = { id: 's:a', sess: { code: 'a' } };
const human = { id: 'h:me', humain: { handle: 'me@odea' } };
const guest = { id: 'h:g', humain: { handle: 'guest@box', invite: true }, invite: true };

test('threadLineKind: a guest line is an agent line; only a human keeps the human line', () => {
  assert.equal(R.threadLineKind(session, thread), 'agent');
  assert.equal(R.threadLineKind(thread, session), 'agent', 'either end');
  assert.equal(R.threadLineKind(guest, thread), 'agent', 'the guest writes like an agent');
  assert.equal(R.threadLineKind(human, thread), 'human');
  assert.equal(R.threadLineKind(thread, thread), null, 'thread to thread: not a participant line');
  assert.equal(R.threadLineKind(session, human), null, 'no thread end');
  assert.equal(R.threadLineKind('s:a', 't:1'), null, 'ids before the library resolves them');
});

test('initGraph configures composer MSAA', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { vendor, state } = createFakeVendor3D();
    env.win.AgoraVendor3D = vendor;

    const { initGraph } = await import(STATIC + 'js/network/network-init.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    // initGraph configures 4x MSAA on composer render targets so full thin lines do not break into dashes
    graph.G = null;
    initGraph(() => {});
    assert.equal(state.composer.renderTarget1.samples, 4);
    assert.equal(state.composer.renderTarget2.samples, 4);
  } finally {
    env.restore();
  }
});
