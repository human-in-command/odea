
import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const R = await import(STATIC + 'js/network/network-pure.js');
const I = await import(STATIC + 'js/i18n/i18n-pure.js');

test('armedWakeup: a thread is armed only if its next_wakeup has its time set', () => {
  const at = '2026-12-08T05:30:00Z';
  assert.deepEqual(R.armedWakeup({ next_wakeup: { at } }), { at });
  assert.equal(R.armedWakeup({ next_wakeup: { at: '' } }), null, 'an empty time is unarmed');
  assert.equal(R.armedWakeup({ next_wakeup: { at: null } }), null);
  assert.equal(R.armedWakeup({ next_wakeup: null }), null);
  assert.equal(R.armedWakeup({}), null);
  assert.equal(R.armedWakeup(null), null);
});

test('labelRankG5: an armed wake-up outranks idle threads, behind working and active', () => {
  const armed = R.labelRankG5({ thread: true, armed: true });
  assert.ok(armed < R.labelRankG5({ thread: true }), 'an armed thread beats an idle thread');
  assert.ok(armed < R.labelRankG5({}), 'an armed thread beats a resting session');
  assert.ok(armed > R.labelRankG5({ active: true, thread: true }), 'an active thread stays ahead');
  assert.ok(armed > R.labelRankG5({ working: true }), 'a working session stays ahead');
  assert.ok(armed > R.labelRankG5({ guard: true }), 'the guarded label stays ahead');
  assert.equal(R.labelRankG5({ thread: true, armed: true }), R.labelRankG5({ armed: true }),
    'an armed session-less label keeps the rank of its wake-up');
  assert.equal(R.labelRankG5({ guard: true, armed: true, working: true, active: true }), 0,
    'the strongest wins when several apply');
});

test('labelRankG5: the tiers of before hold, the armed tier alone in between', () => {
  assert.equal(R.labelRankG5({ guard: true }), 0);
  assert.equal(R.labelRankG5({ working: true }), 1);
  assert.equal(R.labelRankG5({ active: true }), 2);
  assert.equal(R.labelRankG5({ thread: true }), 4, 'an unarmed thread keeps its tier');
  assert.equal(R.labelRankG5({}), 5, 'a resting session keeps the last tier');
});

test('showTipNode renders .tt-wakeup with clock icon only when the thread has an armed wake-up', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { showTipNode } = await import(STATIC + 'js/network/network-tips.js');
    I.setAppLanguage('en');

    const at = '2026-12-22T08:30:00Z';
    showTipNode({
      id: 't:1',
      fil: {
        id: 1,
        subject: 'Scheduled deploy',
        state: 'open',
        messages: 3,
        messages_total: 3,
        recent: 0,
        last_activity_at: '2026-12-21T19:00:00Z',
        next_wakeup: { at },
      },
    });
    const tip = env.doc.querySelector('#gtip');
    const wakeLine = tip.querySelector('.tt-wakeup');
    assert.ok(wakeLine, 'armed thread tooltip shows .tt-wakeup');
    assert.ok(wakeLine.querySelector('svg'), '.tt-wakeup includes the clock SVG');

    showTipNode({
      id: 't:2',
      fil: {
        id: 2,
        subject: 'Plain thread',
        state: 'open',
        messages: 1,
        messages_total: 1,
        recent: 0,
        last_activity_at: '2026-12-21T19:00:00Z',
        next_wakeup: null,
      },
    });
    assert.equal(tip.querySelector('.tt-wakeup'), null, 'unarmed thread tooltip omits .tt-wakeup');
  } finally {
    env.restore();
  }
});

test('labelSet carries the armed flag, and resolveTags / resolveTagsG5 prioritize armed threads over overlapping idle threads', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { THREE } = createFakeVendor3D();
    const { labelSet, resolveTags, resolveTagsG5 } = await import(STATIC + 'js/network/network-tags.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    I.setAppLanguage('en');

    const armedEl = env.doc.createElement('div');
    const idleEl = env.doc.createElement('div');
    armedEl.offsetWidth = 100; armedEl.offsetHeight = 20;
    idleEl.offsetWidth = 100; idleEl.offsetHeight = 20;

    graph.labels = new Map([['t:1', armedEl], ['t:2', idleEl]]);
    graph.nodes = new Map([
      ['t:1', { id: 't:1', fil: { id: 1, next_wakeup: { at: '2026-12-22T08:30:00Z' } } }],
      ['t:2', { id: 't:2', fil: { id: 2, next_wakeup: null } }],
    ]);

    graph.nbrs = new Set(['t:1', 't:2']);
    const cam = { position: new THREE.Vector3(0, 0, 100) };
    const camDir = new THREE.Vector3(0, 0, -1);
    const pending = [];
    labelSet('t:2', new THREE.Vector3(0, 0, 0), cam, camDir, 10, 250, 800, true, 50, pending, false);
    labelSet('t:1', new THREE.Vector3(0, 0, 0), cam, camDir, 10, 250, 800, true, 120, pending, false);

    assert.equal(pending[0].armed, false);
    assert.equal(pending[1].armed, true);
    graph.nbrs = null;

    resolveTags(pending, 800, 500, null);
    assert.equal(armedEl.style.opacity, '', 'resolveTags keeps the armed thread visible despite larger dCam');
    assert.equal(idleEl.style.opacity, '0', 'resolveTags hides the overlapping unarmed thread');

    armedEl.style.opacity = '';
    idleEl.style.opacity = '';
    const g5Pending = [
      { el: idleEl, key: 't:2', x: 400, y: 250, nx: 400, ny: 250, r: 10, dCam: 50, hum: false, armed: false },
      { el: armedEl, key: 't:1', x: 400, y: 250, nx: 400, ny: 250, r: 10, dCam: 120, hum: false, armed: true },
    ];
    // Block all candidate slots around (400, 250) except right (x > 416) so only one label fits.
    const obstacles = [
      { g: 0, d: 410, h2: 0, b: 500 },
      { g: 410, d: 800, h2: 0, b: 235 },
      { g: 410, d: 800, h2: 270, b: 500 },
    ];
    resolveTagsG5(g5Pending, 800, 500, null, { obstacles, ellipses: [] });
    assert.equal(armedEl.style.opacity, '', 'resolveTagsG5 places the armed thread in the only free slot');
    assert.equal(idleEl.style.opacity, '0', 'resolveTagsG5 drops the lower-ranked idle thread');
  } finally {
    env.restore();
  }
});

test('threadTag prepends .gl-wakeup before subject, skips unchanged rebuilds, and removes it when disarmed', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { threadTag } = await import(STATIC + 'js/network/network-names.js');
    I.setAppLanguage('en');

    const el = env.doc.createElement('div');
    const t = { id: 1, subject: 'Release checklist', next_wakeup: { at: '2026-12-22T09:15:00Z' } };
    threadTag(el, t);
    const wakeSpan = el.querySelector('.gl-wakeup');
    assert.ok(wakeSpan, 'armed thread label carries .gl-wakeup');
    assert.equal(el.firstChild, wakeSpan, 'clock and time sit before the subject');
    assert.ok(el.textContent.includes('Release checklist'));
    const sig1 = el.dataset.sig;

    threadTag(el, t);
    assert.equal(el.firstChild, wakeSpan, 'unchanged signature does not rebuild the label');

    threadTag(el, { ...t, next_wakeup: { at: '2026-12-23T11:45:00Z' } });
    assert.notEqual(el.dataset.sig, sig1);
    assert.notEqual(el.firstChild, wakeSpan);
    assert.ok(el.querySelector('.gl-wakeup'));

    threadTag(el, { ...t, next_wakeup: null });
    assert.equal(el.querySelector('.gl-wakeup'), null, 'disarmed thread removes .gl-wakeup');
    assert.equal(el.textContent, 'Release checklist');
  } finally {
    env.restore();
  }
});
