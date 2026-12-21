// Unit and behavior tests for the visible armed wake-ups of the 3D Network view:
// eligibility (`armedWakeup`), boosted placement priority (`labelRankG5`, `labelSet`,
// `resolveTags`, `resolveTagsG5`), long-period permanent labels (`scaleAndTags`),
// hover tooltip line (`showTipNode`), and clean thread label rebuilds (`threadTag`).
// The `--wakeup` token contrast and cyan-hue checks live in `tests/front/shell/theme.test.mjs`.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-wakeups-3d.test.mjs

import assert from 'node:assert/strict';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const R = await import(STATIC + 'js/network/network-pure.js');
const I = await import(STATIC + 'js/i18n/i18n-pure.js');

// -- the eligibility of armed threads -------------------------------------------

test('armedWakeup: a thread is armed only if its next_wakeup has its time set', () => {
  const at = '2026-12-08T05:30:00Z';
  assert.deepEqual(R.armedWakeup({ next_wakeup: { at } }), { at });
  assert.equal(R.armedWakeup({ next_wakeup: { at: '' } }), null, 'an empty time is unarmed');
  assert.equal(R.armedWakeup({ next_wakeup: { at: null } }), null);
  assert.equal(R.armedWakeup({ next_wakeup: null }), null);
  assert.equal(R.armedWakeup({}), null);
  assert.equal(R.armedWakeup(null), null);
});

// -- the boosted placement of armed labels ------------------------------------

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

// -- behavioral checks on tooltip, labels, and permanent tags -----------------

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

    const cam = { position: new THREE.Vector3(0, 0, 100) };
    const camDir = new THREE.Vector3(0, 0, -1);
    const pending = [];
    // Idle thread is closer (dCam = 50) than armed thread (dCam = 120), at the exact same screen spot
    labelSet('t:2', new THREE.Vector3(0, 0, 0), cam, camDir, 10, 250, 800, true, 50, pending, false);
    labelSet('t:1', new THREE.Vector3(0, 0, 0), cam, camDir, 10, 250, 800, true, 120, pending, false);

    assert.equal(pending[0].armed, false);
    assert.equal(pending[1].armed, true);

    resolveTags(pending, 800, 500, null);
    assert.equal(armedEl.style.opacity, '', 'resolveTags keeps the armed thread visible despite larger dCam');
    assert.equal(idleEl.style.opacity, '0', 'resolveTags hides the overlapping unarmed thread');

    // resolveTagsG5: when only one free slot fits (narrow horizontal band), armed places ahead of idle
    armedEl.style.opacity = '';
    idleEl.style.opacity = '';
    const g5Pending = [
      { el: idleEl, key: 't:2', x: 400, y: 250, nx: 400, ny: 250, r: 10, dCam: 50, hum: false, armed: false },
      { el: armedEl, key: 't:1', x: 400, y: 250, nx: 400, ny: 250, r: 10, dCam: 120, hum: false, armed: true },
    ];
    // Fill every candidate slot around (400, 250) except right (x > 416) so only one label can place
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

test('scaleAndTags keeps armed threads in graph.permanentes on long periods even with zero messages', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { scaleAndTags } = await import(STATIC + 'js/network/network-update-read.js');
    const { selectRendered } = await import(STATIC + 'js/network/network-renders.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');
    I.setAppLanguage('en');

    // Non-epure rendering (avance) uses permanentTags on long periods (>24h)
    selectRendered('avance');
    const threads = Array.from({ length: 30 }, (_, i) => ({
      id: i + 1,
      subject: `Thread ${i + 1}`,
      messages: 50 - i,
      recent: 0,
      next_wakeup: null,
    }));
    const armedThread = {
      id: 99,
      subject: 'Future wakeup',
      messages: 0,
      recent: 0,
      next_wakeup: { at: '2026-12-25T09:00:00Z' },
    };
    const silentThread = { id: 100, subject: 'Silent', messages: 0, recent: 0, next_wakeup: null };

    scaleAndTags({
      ov: {},
      w: { h: 168, buckets: 28, bucket_min: 360, thresholds: {} },
      sessions: [],
      threadList: [...threads, armedThread, silentThread],
    }, []);

    assert.equal(graph.longue, true);
    assert.ok(graph.permanentes.has('t:99'), 'armed thread stays permanent on a long period');
    assert.equal(graph.permanentes.has('t:100'), false, 'unarmed 0-message thread beyond top 25 is not permanent');
    selectRendered('epure');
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

    // Identical input must not rebuild DOM nodes
    threadTag(el, t);
    assert.equal(el.firstChild, wakeSpan, 'unchanged signature does not rebuild the label');

    // Changed wake-up time rebuilds
    threadTag(el, { ...t, next_wakeup: { at: '2026-12-23T11:45:00Z' } });
    assert.notEqual(el.dataset.sig, sig1);
    assert.notEqual(el.firstChild, wakeSpan);
    assert.ok(el.querySelector('.gl-wakeup'));

    // Disarmed thread removes .gl-wakeup
    threadTag(el, { ...t, next_wakeup: null });
    assert.equal(el.querySelector('.gl-wakeup'), null, 'disarmed thread removes .gl-wakeup');
    assert.equal(el.textContent, 'Release checklist');
  } finally {
    env.restore();
  }
});
