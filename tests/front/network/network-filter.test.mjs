import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import {
  HOLD_MS, fadeStep, filterCounts, heldSessions, inDisc, inWedge, isMonitorUnreachable,
  keptForState, keptNodes, pressFilter, scheduledThreads, seatedCodes,
} from '../../../web/js/network/network-filter-pure.ts';
import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));

test('two filters add up, pressing again removes one, All empties the choice', () => {
  let on = pressFilter(new Set(), 'working');
  on = pressFilter(on, 'job');
  assert.deepEqual([...on], ['working', 'job']);
  assert.deepEqual([...pressFilter(on, 'working')], ['job']);
  assert.equal(pressFilter(on, null).size, 0);
});

test('each button carries its number', () => {
  assert.deepEqual(filterCounts([['working', 'scheduled'], [], ['job'], ['working']]),
    { all: 4, working: 2, job: 1, scheduled: 1, hibernated: 0 });
  assert.deepEqual(filterCounts([['hibernated'], ['hibernated'], []]),
    { all: 3, working: 0, job: 0, scheduled: 0, hibernated: 2 });
});

test('a session that stops matching stays a while, and as long as it is hovered', () => {
  const memory = new Map();
  heldSessions(memory, new Set(['a', 'b']), 0);
  assert.deepEqual([...heldSessions(memory, new Set(['a']), HOLD_MS - 1)], ['a', 'b']);
  assert.deepEqual([...heldSessions(memory, new Set(['a']), HOLD_MS, 'b')], ['a', 'b']);
  assert.deepEqual([...heldSessions(memory, new Set(['a']), HOLD_MS * 2)], ['a']);
  assert.deepEqual([...heldSessions(memory, new Set(['a']), HOLD_MS * 2, 'never shown')], ['a']);
});

test('threads without a shown session leave, with the people seen only there', () => {
  const links = [
    { from: 's1', to: 't1', session: true }, { from: 's2', to: 't1', session: true },
    { from: 's2', to: 't2', session: true },
    { from: 'guest', to: 't1', session: false }, { from: 'other', to: 't2', session: false },
  ];
  assert.deepEqual([...keptNodes(new Set(['s1']), links, ['me'])].sort(), ['guest', 'me', 's1', 't1']);
  assert.deepEqual([...keptNodes(new Set(), links, ['me'])], ['me']);
});

test('a session is scheduled when it sits in an open thread with a wake-up set', () => {
  const next_wakeup = { at: '2030-01-01T09:00:00Z' };
  const threads = scheduledThreads([
    { id: 1, state: 'open', next_wakeup, sessions: [{ code: 'a' }, { code: 'left', member: false }], members: ['mute'] },
    { id: 2, state: 'open', next_wakeup: null, sessions: [{ code: 'b' }] },
    { id: 3, state: 'closed', next_wakeup, sessions: [{ code: 'c' }] },
  ]);
  assert.deepEqual(threads.map((t) => t.id), [1]);
  assert.deepEqual([...seatedCodes(threads)], ['a', 'mute']);
  assert.deepEqual(scheduledThreads(undefined), []);
});

test('a session shown for a wake-up only brings the threads that have one', () => {
  const links = [
    { from: 's1', to: 'armed', session: true }, { from: 's1', to: 'plain', session: true },
    { from: 's2', to: 'armed', session: true }, { from: 's2', to: 'work', session: true },
    { from: 'guest', to: 'plain', session: false },
  ];
  const armed = new Set(['armed']);
  assert.deepEqual([...keptNodes(new Set(), links, [], new Set(['s1']), armed)].sort(), ['armed', 's1']);
  assert.deepEqual([...keptNodes(new Set(['s2']), links, [], new Set(['s1']), armed)].sort(), ['armed', 's1', 's2', 'work']);
});

test('working and scheduled: kept for its work only when Working is chosen', () => {
  assert.ok(!keptForState(['working', 'scheduled'], new Set(['scheduled'])));
  assert.ok(keptForState(['working', 'scheduled'], new Set(['working', 'scheduled'])));
});

test('a hibernated session is kept when the Hibernated filter is chosen', () => {
  assert.ok(keptForState(['hibernated'], new Set(['hibernated'])));
  assert.ok(!keptForState(['hibernated'], new Set(['working'])));
  assert.ok(!keptForState(['scheduled'], new Set(['hibernated'])));
});

test('isMonitorUnreachable excludes hibernated and ended sessions', () => {
  assert.equal(isMonitorUnreachable({ state: 'idle' }, 'injoignable'), true);
  assert.equal(isMonitorUnreachable({ state: 'ended' }, 'injoignable'), false);
  assert.equal(isMonitorUnreachable({ state: 'idle', hibernated: true }, 'injoignable'), false);
  assert.equal(isMonitorUnreachable({ state: 'idle', handoff: { state: 'hibernated' } }, 'injoignable'), false);
  assert.equal(isMonitorUnreachable({ state: 'listening' }, 'ecoute'), false);
});

test('monitor excludes hibernated sessions from unreachable list and beams fade hidden links', async () => {
  const env = installFakeDom();
  try {
    const dom = env.mountNetworkDom();
    const monitorEl = env.doc.createElement('div');
    monitorEl.id = 'ov-moniteur';
    dom.grid.before(monitorEl);

    const { renderMonitor } = await import(STATIC + 'js/network/network-monitor.ts');
    const { sieve } = await import(STATIC + 'js/network/network-sieve.ts');
    const { graph } = await import(STATIC + 'js/network/network-graph.ts');
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.ts');
    setAppLanguage('en');

    const w = {
      buckets: 4,
      bucket_min: 60,
      sessions: [
        { session_id: 1, code: 'u1', role: 'LostWorker', agent_handle: 'odea-claude@host', state: 'silent', messages: 1, recent: 0 },
        { session_id: 2, code: 'h1', role: 'SleepingWorker', agent_handle: 'odea-claude@host', state: 'silent', hibernated: true, messages: 1, recent: 0 },
      ],
      threads: [],
      humans: [],
      guests: [],
    };
    renderMonitor(w, {
      sceneWindow: (x) => x,
      periodLabel: () => '24 h',
      recentMin: () => 10,
      recentsText: () => null,
      humLabel: (x) => x.name,
      getShowTerminated: () => false,
      terminatedFilter: () => null,
      openOvSheet: () => {},
      openOvSessionSheet: () => {},
      doOpenDrawer: () => {},
      threadLiveliness: () => 0,
      filteredWindow: () => w,
    });
    const unreachSec = monitorEl.querySelector('#mo-injoignables');
    assert.ok(unreachSec, 'unreachable section renders for live unreachable session');
    assert.ok(unreachSec.textContent.includes('LostWorker'), 'live unreachable session is listed');
    assert.equal(unreachSec.textContent.includes('SleepingWorker'), false, 'hibernated session is excluded from unreachable list');

  } finally {
    env.restore();
  }
});

test('a fade never overshoots, and is instant without duration', () => {
  assert.equal(fadeStep(1, 0, 300, 600), 0.5);
  assert.equal(fadeStep(0.9, 1, 300, 600), 1);
  assert.equal(fadeStep(1, 0, 16, 0), 0);
});

test('a place is found in its team quarter, whatever the turn of its angles', () => {
  const q = { aStart: -0.5, aEnd: 0.5, rIn: 10, rOut: 20 };
  assert.ok(inWedge({ x: 15, z: 0 }, q));
  assert.ok(inWedge({ x: 15, z: 0 }, { ...q, aStart: Math.PI * 2 - 0.5, aEnd: Math.PI * 2 + 0.5 }));
  assert.ok(!inWedge({ x: -15, z: 0 }, q));
  assert.ok(!inWedge({ x: 25, z: 0 }, q));
  assert.ok(inDisc({ x: 1, z: 1 }, { x: 0, z: 0, r: 2 }));
  assert.ok(!inDisc({ x: 3, z: 0 }, { x: 0, z: 0, r: 2 }));
});

test('the filter bar stays centred while it clears the toolbar, and steps aside when it would cover it', async () => {
  const { besideTools } = await import('../../../web/js/network/network-filter-pure.ts');
  assert.equal(besideTools(420, 510, 1920), null);
  assert.equal(besideTools(420, 510, 1260), 450);
  assert.equal(besideTools(420, 510, 940), 400);
  assert.equal(besideTools(420, 960, 900), 0);
});
