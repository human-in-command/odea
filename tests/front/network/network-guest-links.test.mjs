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

test('g5LinkWidth: the agents rule, by the liveliness of the thread', () => {
  const W = (o) => R.g5LinkWidth({ kind: 'agent', active: false, working: false, hovered: false, ...o });
  assert.equal(W({ active: true }), 1.0);
  assert.equal(W({ active: true, working: true }), 1.5);
  assert.equal(W({}), 0.9, 'at rest');
  assert.equal(W({ active: true, hovered: true }), 1.5, 'hovered: +0.5');
  assert.equal(R.g5LinkWidth({ kind: 'human', active: true, hovered: true }), 0,
    'the human line stays the thin one');
});

test('g5LinkOpacity: at rest a line steps back, it never vanishes', () => {
  for (const kind of ['human', 'agent']) for (const dark of [true, false]) for (const member of [true, false]) {
    const [on, pause, off] = ['actif', 'pause', 'eteint'].map((state) => R.g5LinkOpacity({ kind, state, member, dark }));
    assert.ok(off >= 0.3, `${kind} ${dark} ${member}: ${off}`);
    assert.ok(on > pause && pause >= off, `${kind} ${dark} ${member}: ${on} ${pause} ${off}`);
  }
});

test('dashedIndex: only a member who never wrote is cut into dashes', () => {
  assert.deepEqual(R.dashedIndex([0, 1, 2, 3, 4, 5, 6, 7, 8, 9], 2, 2, 1), [0, 1, 2, 3, 6, 7, 8, 9]);
});

test('forces, linkWidth, updateGlows, and initGraph apply guest/agent parity, member dashes, and composer MSAA', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { vendor, graphApi, state } = createFakeVendor3D();
    env.win.AgoraVendor3D = vendor;

    const { humanThread, agentThread } = await import(STATIC + 'js/network/network-forces.js');
    const { linkWidth, updateGlows } = await import(STATIC + 'js/network/network-links.js');
    const { initGraph } = await import(STATIC + 'js/network/network-init.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    const guestLink = { source: { ...guest, x: 0, y: 0, z: 0 }, target: { ...thread, x: 40, y: 0, z: 0 }, membre: false };
    const sessionLink = { source: { ...session, x: 0, y: 0, z: 10 }, target: { ...thread, x: 40, y: 0, z: 0 }, membre: false };
    const humanLink = { source: { ...human, x: 0, y: 0, z: -10 }, target: { ...thread, x: 40, y: 0, z: 0 }, membre: false };
    const memberLink = { source: { ...guest, x: 0, y: 0, z: 20 }, target: { ...thread, x: 40, y: 0, z: 0 }, membre: true };

    assert.equal(humanThread(humanLink), true);
    assert.equal(agentThread(humanLink), false);
    assert.equal(humanThread(guestLink), false);
    assert.equal(agentThread(guestLink), true, 'guest link follows agent rule');
    assert.equal(agentThread(sessionLink), true);

    assert.equal(linkWidth(guestLink), linkWidth(sessionLink), 'guest link width matches agent link width');
    assert.ok(linkWidth(guestLink) > 0);
    assert.equal(linkWidth(humanLink), 0, 'human link stays thin');
    assert.equal(linkWidth(memberLink), 0, 'silent member link renders as dashed line');

    // updateGlows cuts vaulted member tubes via dashedIndex and keeps speaking tubes full
    graph.V = vendor;
    graph.G = graphApi;
    graph.auras = new Map();
    graph.links = new Map([['speaking', guestLink], ['silent', memberLink]]);
    updateGlows();
    const speakingTube = graph.auras.get('speaking').grp.children[0].geometry;
    const silentTube = graph.auras.get('silent').grp.children[0].geometry;
    assert.equal(speakingTube.lastSetIndex, null, 'speaking link tube stays full (un-dashed)');
    assert.ok(Array.isArray(silentTube.lastSetIndex) && silentTube.lastSetIndex.length > 0,
      'silent member link tube is cut into dashes via dashedIndex');

    // initGraph configures 4x MSAA on composer render targets so full thin lines do not break into dashes
    graph.G = null;
    initGraph(() => {});
    assert.equal(state.composer.renderTarget1.samples, 4);
    assert.equal(state.composer.renderTarget2.samples, 4);
  } finally {
    env.restore();
  }
});
