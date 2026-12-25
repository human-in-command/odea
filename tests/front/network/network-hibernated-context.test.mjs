// Network view: a hibernated session has no live context (#1039, point 8, follow-up of 0.5.4).
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { liveContextMetrics } from '../../../web/js/sessions/warm-hibernate-pure.js';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const metrics = { percent: 92, model: 'm' };

test('a working session keeps its context measure', () => {
  assert.equal(liveContextMetrics({ state: 'working', metrics }), metrics);
});

test('a hibernated session has none, however it is flagged', () => {
  assert.equal(liveContextMetrics({ hibernated: true, metrics }), null);
  assert.equal(liveContextMetrics({ handoff: { state: 'hibernated' }, metrics }), null);
  assert.equal(liveContextMetrics({ state: 'hibernated', metrics }), null);
});

test('no measure and no session give none', () => {
  assert.equal(liveContextMetrics({ state: 'working' }), null);
  assert.equal(liveContextMetrics(null), null);
});

test('pctOf and sessionTag omit column height and context gauge for hibernated sessions', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { pctOf } = await import(STATIC + 'js/network/network-g5-facts.js');
    const { sessionTag } = await import(STATIC + 'js/network/network-tags.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    setAppLanguage('en');

    graph.curvesRead = { readAt: Date.now(), inFlight: false };
    graph.dayCurvesRead = { readAt: Date.now(), inFlight: false };

    const active = { session_id: 1, code: 'a1', agent_handle: 'odea-claude@host', state: 'listening', metrics };
    const hibFlag = { ...active, hibernated: true };
    const hibState = { ...active, state: 'hibernated' };
    const hibHandoff = { ...active, handoff: { state: 'hibernated' } };

    assert.equal(pctOf(active), 92);
    assert.equal(pctOf(hibFlag), null);
    assert.equal(pctOf(hibState), null);
    assert.equal(pctOf(hibHandoff), null);

    const el = env.doc.createElement('div');
    sessionTag(el, active);
    assert.equal(el.dataset.pct, '92');
    assert.ok(el.querySelector('.gl-pct'), 'active session shows context %');
    assert.ok(el.querySelector('.gl-gauge'), 'active session shows context gauge');

    sessionTag(el, hibFlag);
    assert.equal(el.dataset.pct, undefined, 'hibernated session clears dataset.pct');
    assert.equal(el.querySelector('.gl-pct'), null, 'hibernated session hides context %');
    assert.equal(el.querySelector('.gl-gauge'), null, 'hibernated session hides context gauge');
  } finally {
    env.restore();
  }
});
