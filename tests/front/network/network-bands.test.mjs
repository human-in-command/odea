// GH #955: the machine pill and the provider badge of a Network session become two name
// bands: the machine as a plinth below the head, the subscription as a lintel above it —
// always the subscription, never the model. Decisions and geometry here are measured, not
// read off a rendering.
// COMMAND: node --test tests/front/network/network-bands.test.mjs
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const {
  BANDS, LABEL_K, bandsFar, bandsOf, bandTint, farProfile, fitName, lintelProfile, plinthProfile,
  subscriptionOf,
} = await import(STATIC + 'js/network/network-bands-pure.js');

test('a single-vendor tool on its own subscription keeps no lintel', () => {
  for (const tool of ['claude-code', 'codex', 'gemini', 'zcode']) {
    assert.equal(subscriptionOf({}, tool), null, tool);
  }
  assert.equal(subscriptionOf({ provider: 'anthropic' }, 'claude-code'), null);
  assert.equal(subscriptionOf({ provider: 'openai' }, 'codex'), null);
  assert.equal(subscriptionOf({ provider: 'google' }, 'gemini'), null);
  assert.equal(subscriptionOf({ provider: 'zai' }, 'zcode'), null);
  assert.equal(subscriptionOf({ provider: 'cursor' }, 'cursor-ide'), null);
  assert.equal(subscriptionOf({}, 'cursor'), null, 'through its family, the plain id');
});

test('the account label never decides: the provider does, with the ribbon short name', () => {
  // real session shapes: every real session carries an account label
  assert.equal(subscriptionOf({ provider: 'anthropic', account_label: 'Claude' }, 'claude-code'), null);
  assert.equal(subscriptionOf({ provider: 'google', account_label: 'Google (Antigravity)' }, 'gemini'), null);
  const mistral = { text: 'Mistral', tint: 'depot-10' };
  assert.deepEqual(subscriptionOf({ provider: 'mistral', account_label: 'Mistral (Vibe)' }, 'vibe'), mistral);
  assert.deepEqual(subscriptionOf({ account_label: 'Mistral (Vibe)' }, 'vibe'), mistral, 'no provider: its own');
  assert.deepEqual(subscriptionOf({ provider: 'openrouter', account_label: 'OpenRouter (compte)' }, 'opencode'),
    { text: 'OpenRouter', tint: 'depot-4' });
  assert.deepEqual(subscriptionOf({ provider: 'mistral', account_label: 'Mistral (Vibe)' }, 'opencode'), mistral);
});

test('always the subscription, never the model: Vibe on GLM says Mistral', () => {
  assert.deepEqual(subscriptionOf({ provider: 'mistral', model: 'zai-glm-5-3' }, 'vibe'),
    { text: 'Mistral', tint: 'depot-10' });
  assert.deepEqual(subscriptionOf({ model: 'zai-glm-5-3' }, 'vibe'), { text: 'Mistral', tint: 'depot-10' });
});

test('OpenCode: the account it runs on, "?" when none is known', () => {
  assert.deepEqual(subscriptionOf({ provider: 'openrouter' }, 'opencode'), { text: 'OpenRouter', tint: 'depot-4' });
  assert.deepEqual(subscriptionOf({ provider: 'kilo' }, 'opencode'), { text: 'Kilo Gateway', tint: 'depot-9' });
  assert.deepEqual(subscriptionOf({ provider: 'opencode' }, 'opencode'), { text: 'OpenCode Zen', tint: 'depot-2' });
  assert.deepEqual(subscriptionOf({ provider: 'zai' }, 'opencode'), { text: 'GLM', tint: 'depot-0' });
  assert.deepEqual(subscriptionOf({ provider: 'deepseek' }, 'opencode'), { text: 'DeepSeek', tint: 'depot-5' });
  assert.deepEqual(subscriptionOf({ account_label: 'Kilo Gateway' }, 'opencode'),
    { text: '?', tint: 'compte-autre' }, 'a label is not an account: never a guess');
});

test('a local account says its name, an unknown subscription says "?"', () => {
  // the account label only names a local account
  assert.deepEqual(subscriptionOf({ provider: 'local', account_label: 'Local server' }, 'opencode'),
    { text: 'Local server', tint: 'depot-6' });
  assert.deepEqual(subscriptionOf({ provider: 'ollama', account_label: 'Atelier' }, 'opencode'),
    { text: 'Atelier', tint: 'depot-6' });
  for (const [p, nom] of [['ollama', 'Ollama'], ['local', 'Local'], ['lm-studio', 'LM Studio'],
    ['vllm', 'vLLM'], ['llamacpp', 'llama.cpp']]) {
    assert.deepEqual(subscriptionOf({ provider: p }, 'opencode'), { text: nom, tint: 'depot-6' }, p);
  }
  assert.deepEqual(subscriptionOf({ provider: 'acme' }, 'opencode'), { text: '?', tint: 'compte-autre' });
});

test('the plinth says the machine of the handle', () => {
  assert.deepEqual(bandsOf({ agent_handle: 'worker@host' }, 'vibe').plinth, { text: 'host' });
  assert.deepEqual(bandsOf({ agent_handle: 'worker@helios', provider: 'openrouter' }, 'opencode'),
    { lintel: { text: 'OpenRouter', tint: 'depot-4' }, plinth: { text: 'helios' } });
  assert.deepEqual(bandsOf({ agent_handle: 'nowhere' }, 'opencode').plinth, { text: '?' });
});

test('the tints read the scene palette', () => {
  const P = {
    depots: ['#a0', '#a1', '#a2', '#a3', '#a4', '#a5', '#a6', '#a7', '#a8', '#a9', '#aa', '#ab', '#ac', '#ad'],
    comptes: { autre: '#9aa0c4', openai: '#e07ad8' },
  };
  assert.equal(bandTint(P, 'depot-10'), '#aa', 'Mistral takes the free slot depot-10');
  assert.equal(bandTint(P, 'compte-openai'), '#e07ad8');
  assert.equal(bandTint(P, 'compte-autre'), '#9aa0c4');
  assert.equal(bandTint(P, 'autre chose'), '#9aa0c4');
});

test('the plates ride on the head: measured, not by eye', () => {
  const l = lintelProfile(100);
  assert.equal(l.anchorY, BANDS.APEX, 'the lintel rides on the apex');
  assert.ok(l.points.some(([x, y]) => x === 0 && y === BANDS.APEX), 'its notch follows the roof');
  assert.ok(l.points.every(([x, y]) => l.points.some(([X, Y]) => X === -x && Y === y)),
    'the plate is centered on the head');
  const p = plinthProfile(100);
  assert.ok(p.anchorY > -BANDS.APEX && Math.min(...p.points.map(([, y]) => y)) < -BANDS.APEX,
    'the bottom point of the head is planted in the plinth');
  assert.ok(p.points.every(([x, y]) => p.points.some(([X, Y]) => X === -x && Y === y)),
    'the plinth is centered on the head');
  // both bands stay within their bound, whatever the name
  assert.equal(lintelProfile(1e4).half, BANDS.LINTEL.max);
  assert.equal(plinthProfile(1e4).half, BANDS.PLINTH.max);
  assert.equal(lintelProfile(0).half, BANDS.LINTEL.min);
  assert.equal(plinthProfile(0).half, BANDS.PLINTH.min);
});

test('a long name is bounded, never cut in its middle without a sign', () => {
  const w = (t) => t.length * 10;   // a measure in head units
  assert.equal(fitName('OpenRouter', 172, w), 'OpenRouter');
  assert.equal(fitName('abcdefghij', 50, w), 'abcd…');
  assert.equal(fitName('abc', 50, w), 'abc');
  assert.equal(fitName('', 50, w), '?');
});

test('from afar: the color above, a neutral line below, and no blinking at the limit', () => {
  const h = farProfile('lintel'), b = farProfile('plinth');
  assert.ok(h.anchorY > BANDS.APEX, 'the lintel bar sits above the apex');
  assert.equal(h.cyFrac, 1, 'its bottom edge rests against the anchor');
  assert.ok(b.anchorY < -BANDS.APEX, 'the plinth bar sits below the point');
  assert.equal(b.cyFrac, 0, 'its top edge rests against the anchor');
  // the names go when the head is too small on screen; a hysteresis holds the switch
  assert.equal(bandsFar(false, 27), true, 'a small head drops the names');
  assert.equal(bandsFar(false, 29), false, 'a readable head keeps them');
  assert.equal(bandsFar(true, 29), true, 'inside the hysteresis, no blinking back');
  assert.equal(bandsFar(true, 31), false, 'past it, the names return');
  assert.equal(BANDS.FAR.headPx, 28);
});

test('the session label sits above the lintel, never on it', () => {
  assert.ok(LABEL_K >= (BANDS.LINTEL.top + 3) * BANDS.HEAD_K,
    'the label radius counts the lintel as part of the head');
});

test('sessionBands, dressBands, and session builders wire bands in front of the column', async () => {
  const env = installFakeDom();
  try {
    const { vendor, THREE } = createFakeVendor3D();
    const { sessionBands, dressBands } = await import(STATIC + 'js/network/network-bands.js');
    const { HOLO } = await import(STATIC + 'js/network/network-render-holo.js');
    const { PLAIN } = await import(STATIC + 'js/network/network-render-plain.js');
    const { buildGeometries } = await import(STATIC + 'js/network/network-geometries.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');

    const keys = [];
    const strip = (key) => { keys.push(key); return { key }; };
    const sprite = (map, color) => new THREE.Sprite(new THREE.SpriteMaterial({ map, color }));
    const P1 = {
      version: 1, fond: '#03050b', vif: '#ffffff',
      depots: Array.from({ length: 14 }, (_, i) => `#00000${i.toString(16)}`),
      comptes: { autre: '#9aa0c4' },
    };
    const P2 = { ...P1, version: 2 };

    const [plinth, lintel] = sessionBands({ agent_handle: 'worker@helios', provider: 'openrouter' }, 'opencode', P1, strip, sprite);
    assert.ok(plinth && lintel, 'opencode session builds both plinth and lintel');
    assert.equal(plinth.renderOrder, 5, 'plinth passes in front of column lines');
    assert.equal(lintel.renderOrder, 5, 'lintel passes in front of column lines');
    assert.ok(keys.some((k) => k.includes(':1')), 'texture cache key carries palette version');

    keys.length = 0;
    const [plinth2, lintel2] = sessionBands({ agent_handle: 'worker@helios' }, 'claude-code', P2, strip, sprite);
    assert.ok(plinth2 && lintel2 === null, 'single-vendor tool builds plinth only');
    assert.ok(keys.every((k) => k.endsWith(':2')), 'new palette version produces new texture keys');

    const v = { extras: [{ obj: plinth }, { obj: lintel }] };
    dressBands(v, 10, 40);
    assert.equal(plinth.userData.far, false);
    assert.equal(plinth.material.map, plinth.userData.profiles[0].map);
    dressBands(v, 10, 20);
    assert.equal(plinth.userData.far, true);
    assert.equal(plinth.material.map, plinth.userData.profiles[1].map);
    assert.equal(plinth.material.needsUpdate, true);
    dressBands(v, 10, 29);
    assert.equal(plinth.userData.far, true, 'hysteresis holds far mode at 29px');

    graph.V = vendor;
    buildGeometries(vendor);
    const node = { sess: { agent_handle: 'worker@helios', agent_type: 'opencode', provider: 'openrouter' } };
    const holo = HOLO.agent(node, 10, '#79afff');
    const plain = PLAIN.agent(node, 10, '#79afff');
    assert.deepEqual(holo.extras.filter((e) => e.obj.userData.band).map((e) => e.obj.userData.band), ['plinth', 'lintel']);
    assert.deepEqual(plain.extras.filter((e) => e.obj.userData.band).map((e) => e.obj.userData.band), ['plinth', 'lintel']);
    assert.equal(plain.aretes.material.depthWrite, false, 'column edges do not write depth over the plinth');
  } finally {
    env.restore();
  }
});
