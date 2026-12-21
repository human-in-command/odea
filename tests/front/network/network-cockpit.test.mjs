// Pure unit tests: Network view collapsible cockpit state and handle summary
// (network-cockpit-pure.js), plus behavioral check that opening a 1:1 thread dialog
// collapses the right sharing cockpit.
//
// COMMAND (from the repository root):
//   node --test tests/front/network/network-cockpit.test.mjs

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = fileURLToPath(new URL('../../../web/', import.meta.url));
const C = await import(STATIC + 'js/network/network-cockpit-pure.js');
const I = await import(STATIC + 'js/i18n/i18n-pure.js');

test('createCockpitState always starts collapsed while normalizing stored tab', () => {
  assert.deepEqual(C.createCockpitState(), { open: false, tab: 'layers' });
  assert.deepEqual(C.createCockpitState('shared'), { open: false, tab: 'shared' });
  assert.deepEqual(C.createCockpitState('unknown'), { open: false, tab: 'layers' });
});

test('toggleCockpit, selectCockpitTab and collapseCockpit transition cleanly', () => {
  const s0 = C.createCockpitState('layers');
  const s1 = C.toggleCockpit(s0);
  assert.deepEqual(s1, { open: true, tab: 'layers' });

  const s2 = C.selectCockpitTab(s1, 'shared');
  assert.deepEqual(s2, { open: true, tab: 'shared' });

  const s3 = C.collapseCockpit(s2);
  assert.deepEqual(s3, { open: false, tab: 'shared' });

  const s4 = C.toggleCockpit(s3);
  assert.deepEqual(s4, { open: true, tab: 'shared' });

  // Selecting an invalid tab falls back to layers and opens
  assert.deepEqual(C.selectCockpitTab(s3, 'bogus'), { open: true, tab: 'layers' });
});

test('activeLayerFilterCount counts only layers changed from defaults', () => {
  assert.equal(C.activeLayerFilterCount(null), 0);
  assert.equal(C.activeLayerFilterCount({
    projects: true, teams: true, organization: true, sharedOnly: false,
  }), 0);
  assert.equal(C.activeLayerFilterCount({
    projects: false, teams: true, organization: true, sharedOnly: false,
  }), 1);
  assert.equal(C.activeLayerFilterCount({
    projects: false, teams: false, organization: true, sharedOnly: true,
  }), 3);
});

test('cockpitHandleSummary sanitizes counts and tracks filtered layers', () => {
  assert.deepEqual(
    C.cockpitHandleSummary({ projects: true, teams: false, organization: true, sharedOnly: false }, 3),
    { sharedCount: 3, filteredLayers: 1 },
  );
  assert.deepEqual(C.cockpitHandleSummary(null, -2), { sharedCount: 0, filteredLayers: 0 });
  assert.deepEqual(C.cockpitHandleSummary(null, NaN), { sharedCount: 0, filteredLayers: 0 });
});

test('readCockpitTab and writeCockpitTab persist tab safely without throwing', () => {
  assert.equal(C.readCockpitTab(null), 'layers');
  assert.equal(C.writeCockpitTab(null, 'shared'), false);

  const store = new Map();
  const mock = {
    getItem: (k) => (store.has(k) ? store.get(k) : null),
    setItem: (k, v) => store.set(k, v),
  };
  assert.equal(C.writeCockpitTab(mock, 'shared'), true);
  assert.equal(C.readCockpitTab(mock), 'shared');
  assert.equal(C.writeCockpitTab(mock, 'invalid'), true);
  assert.equal(C.readCockpitTab(mock), 'layers');

  const broken = {
    getItem: () => { throw new Error('denied'); },
    setItem: () => { throw new Error('denied'); },
  };
  assert.equal(C.readCockpitTab(broken), 'layers');
  assert.equal(C.writeCockpitTab(broken, 'shared'), false);
});

test('opening the 1:1 thread dialog emits odea:network-one2one and collapses the right sharing cockpit', async () => {
  const env = installFakeDom({
    fetchHandler: async (url) => {
      if (String(url).includes('/api/v3/threads')) {
        return { ok: true, status: 200, headers: new Headers(), json: async () => ({ items: [] }) };
      }
      return { ok: true, status: 200, headers: new Headers(), json: async () => ({}) };
    },
    mediaMatches: (q) => q.includes('max-width: 899px'),
  });
  try {
    env.mountNetworkDom();
    const stateMod = await import(STATIC + 'js/shell/state.js');
    const netMod = await import(STATIC + 'js/network/network.js');
    const vsMod = await import(STATIC + 'js/network/network-view-state.js');
    const oneMod = await import(STATIC + 'js/network/network-one-to-one.js');
    I.setAppLanguage('en');

    stateMod.setCurrent('reseau');
    vsMod.setOverviewData({
      sharing: { active: true },
      teams: [{ id: 1, name: 'Core', members: [] }],
      window: {
        hours: 24,
        buckets: 12,
        bucket_min: 120,
        counts: { listening: 1, busy: 0, silent: 0, humans: 1, threads: 0, messages: 0 },
        sessions: [],
        threads: [],
        humans: [],
        guests: [],
      },
    });
    netMod.renderNetwork();

    const dock = env.doc.querySelector('#ov-sharing-dock');
    const handle = dock.querySelector('.ov-cockpit-handle');
    assert.ok(handle, 'collapsed cockpit handle is mounted');
    assert.equal(dock.querySelector('.ov-cockpit-panel').hidden, true, 'cockpit panel starts hidden');
    handle.click();
    assert.equal(dock.querySelector('.ov-cockpit-panel').hidden, false, 'cockpit expands when handle is clicked');

    let signaled = false;
    globalThis.addEventListener('odea:network-one2one', () => { signaled = true; });
    await oneMod.oneProposeForOne({
      code: 's1',
      agent_handle: 'odea-claude@host',
      state: 'listening',
    });

    assert.equal(signaled, true, '1:1 dialog dispatches odea:network-one2one');
    assert.equal(dock.querySelector('.ov-cockpit-panel').hidden, true, 'network.js collapses the cockpit when 1:1 opens');
    assert.equal(dock.querySelector('.ov-cockpit-handle').getAttribute('aria-expanded'), 'false');
    oneMod.closeDialogOneForOne();
  } finally {
    env.restore();
  }
});
