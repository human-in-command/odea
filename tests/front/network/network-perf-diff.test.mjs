import assert from 'node:assert/strict';
import test from 'node:test';

import { createFakeVendor3D, installFakeDom } from './network-test-helpers.mjs';

const STATIC = new URL('../../../web/', import.meta.url).href;

const {
  countsBarSig,
  g5ActivitySig,
  sessionsPanelSig,
  sharingDockSig,
  threadsPanelSig,
  timelineRenderSigs,
} = await import(STATIC + 'js/network/network-panel-diff-pure.js');

test('pure diff signatures stay stable on identical inputs and change on visible deltas', () => {
  const dockBase = {
    active: true,
    open: false,
    tab: 'layers',
    layers: { projects: true, teams: true, organization: true, sharedOnly: false },
    threads: [{ id: 10, subject: 'Alpha', visibility: 'team', teamLabel: 'Core' }],
    lang: 'en',
  };
  assert.equal(sharingDockSig({ ...dockBase, active: false }), 'hidden');
  assert.equal(sharingDockSig(dockBase), sharingDockSig({ ...dockBase }));
  assert.notEqual(sharingDockSig(dockBase), sharingDockSig({ ...dockBase, open: true }));
  assert.notEqual(sharingDockSig(dockBase), sharingDockSig({ ...dockBase, tab: 'shared' }));

  const sSig = sessionsPanelSig({
    lang: 'en',
    period: '24h',
    recentMin: 10,
    subText: '24h',
    max: 5,
    hidden: 0,
    endedShown: false,
    humans: [],
    sessions: [[1, 'c1', 'listening', 5]],
  });
  assert.equal(sSig, sessionsPanelSig({
    lang: 'en',
    period: '24h',
    recentMin: 10,
    subText: '24h',
    max: 5,
    hidden: 0,
    endedShown: false,
    humans: [],
    sessions: [[1, 'c1', 'listening', 5]],
  }));
  assert.notEqual(sSig, threadsPanelSig('list', []));
  assert.notEqual(countsBarSig([1, 2]), countsBarSig([1, 3]));

  const t1 = timelineRenderSigs({ series: [1, 2], tokens: [10, 20], tmax: 20, startLabel: '10:00', buckets: 2, title: 'a' });
  const t2 = timelineRenderSigs({ series: [1, 2], tokens: [10, 20], tmax: 20, startLabel: '10:00', buckets: 2, title: 'b' });
  assert.equal(t1.barresSig, t2.barresSig);
  assert.equal(t1.tokensSig, t2.tokensSig);
  assert.notEqual(t1.metaSig, t2.metaSig);

  assert.equal(
    g5ActivitySig({ cut: null, view: 'circuit', entries: [[2, true], [1, false]] }),
    g5ActivitySig({ cut: null, view: 'circuit', entries: [[1, false], [2, true]] }),
  );
  assert.notEqual(
    g5ActivitySig({ cut: null, view: 'circuit', entries: [[1, false], [2, true]] }),
    g5ActivitySig({ cut: null, view: 'circuit', entries: [[1, true], [2, true]] }),
  );
  assert.equal(
    g5ActivitySig({ cut: 3, view: 'circuit', entries: [[1, false]] }),
    g5ActivitySig({ cut: 3, view: 'circuit', entries: [[1, true]] }),
  );
});

test('renderSharingDock, renderOvSessions, renderOvThreads, and renderTimeline preserve DOM nodes on unchanged polls', async () => {
  const env = installFakeDom();
  try {
    const dom = env.mountNetworkDom();
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    const { renderOvSessions, renderOvThreads, renderSharingDock } = await import(STATIC + 'js/network/network-panels.js');
    const { createTimeline, renderTimeline } = await import(STATIC + 'js/network/network-timeline.js');
    setAppLanguage('en');

    const dock = env.doc.createElement('aside');
    dock.id = 'ov-sharing-dock';
    dom.grid.appendChild(dock);

    let cockpitState = { open: false, tab: 'layers' };
    const layers = { projects: true, teams: true, organization: true, sharedOnly: false };
    const ov = {
      sharing: {
        active: true,
        shared_threads: [{ id: 10, subject: 'Shared one', visibility: 'team', team_name: 'Core' }],
      },
      teams: [{ id: 1, name: 'Core' }],
      window: {
        hours: 24,
        buckets: 4,
        bucket_min: 360,
        since: '2026-12-25T10:00:00Z',
        series: [1, 2, 0, 3],
        counts: { listening: 1, busy: 0, silent: 0, humans: 0, threads: 1, messages: 5 },
        humans: [],
        guests: [],
        sessions: [{
          session_id: 11,
          code: 's11',
          agent_handle: 'claude@host',
          agent_type: 'claude-code',
          state: 'listening',
          messages: 5,
          threads: [10],
          created_at: '2026-12-25T10:00:00Z',
        }],
        threads: [{
          id: 10,
          subject: 'Shared one',
          state: 'open',
          messages: 5,
          messages_total: 5,
          last_activity_at: '2026-12-26T10:00:00Z',
          sessions: [{ code: 's11', messages: 5 }],
          humans: [],
          external: [],
        }],
        thresholds: {},
      },
    };
    const ctx = {
      periodLabel: () => '24 h',
      getShowTerminated: () => true,
      terminatedFilter: () => null,
      recentsText: () => '',
      recentsMark: () => null,
      humLabel: (h) => h.name || h.handle,
      relayedText: () => '',
      humanHl: () => {},
      hlSession: () => {},
      hlThread: () => {},
      openOvSheet: () => {},
      openOvSessionSheet: () => {},
      doOpenDrawer: () => {},
      threadLiveliness: () => 0.8,
      filteredOverview: () => ov,
      getCockpitState: () => cockpitState,
      setCockpitState: (next) => { cockpitState = next; },
      getNetworkLayers: () => layers,
      setNetworkLayer: () => {},
      collapseSharingCockpit: () => {},
      getOvSessSel: () => null,
      clearSessSel: () => {},
      getOvThreadSel: () => null,
      clearThreadSel: () => {},
      getOvSessUi: () => null,
      getStripSheet: () => null,
      setStripSheet: () => {},
      redrawThreadsPanel: () => {},
      oneProposeForOne: () => {},
    };

    renderSharingDock(ov, ctx);
    const firstHandle = dock.querySelector('.ov-cockpit-handle');
    renderSharingDock(ov, ctx);
    assert.equal(dock.querySelector('.ov-cockpit-handle'), firstHandle);

    cockpitState = { open: true, tab: 'layers' };
    renderSharingDock(ov, ctx);
    assert.notEqual(dock.querySelector('.ov-cockpit-handle'), firstHandle);

    renderOvSessions(ov.window, ctx);
    const sessRow1 = env.doc.querySelector('#ov-sess-list .ov-srow');
    renderOvSessions(ov.window, ctx);
    assert.equal(env.doc.querySelector('#ov-sess-list .ov-srow'), sessRow1);
    ov.window.sessions[0].messages = 6;
    renderOvSessions(ov.window, ctx);
    assert.notEqual(env.doc.querySelector('#ov-sess-list .ov-srow'), sessRow1);

    renderOvThreads(ov.window, ctx);
    const threadRow1 = env.doc.querySelector('#ov-threads-panel .ov-trow');
    renderOvThreads(ov.window, ctx);
    assert.equal(env.doc.querySelector('#ov-threads-panel .ov-trow'), threadRow1);
    ov.window.threads[0].messages = 6;
    renderOvThreads(ov.window, ctx);
    assert.notEqual(env.doc.querySelector('#ov-threads-panel .ov-trow'), threadRow1);

    const tl = createTimeline({
      filteredWindow: () => ov.window,
      onReplayChange: () => {},
      isNetworkActive: () => true,
    });
    dom.grid.appendChild(tl);
    renderTimeline(ov.window, null, () => '24 h');
    const bar1 = tl.querySelector('.ov-bars u');
    renderTimeline(ov.window, null, () => '24 h');
    assert.equal(tl.querySelector('.ov-bars u'), bar1);
  } finally {
    env.restore();
  }
});

test('resolveTags, resolveTagsG5, and followIslands batch DOM reads before DOM writes', async () => {
  const env = installFakeDom();
  try {
    env.mountNetworkDom();
    const { THREE } = createFakeVendor3D();
    const { resolveTags, resolveTagsG5 } = await import(STATIC + 'js/network/network-tags.js');
    const { followIslands } = await import(STATIC + 'js/network/network-follow.js');
    const { graph } = await import(STATIC + 'js/network/network-graph.js');

    const log = [];
    const makeTrackedEl = (name, width, height) => {
      const el = env.doc.createElement('div');
      let maxW = '';
      let opacity = '';
      let transform = '';
      Object.defineProperty(el, 'offsetWidth', {
        configurable: true,
        get() { log.push(`R:${name}`); return width; },
      });
      Object.defineProperty(el, 'offsetHeight', {
        configurable: true,
        get() { return height; },
      });
      el.style = new Proxy({}, {
        get(_, prop) {
          if (prop === 'maxWidth') return maxW;
          if (prop === 'opacity') return opacity;
          if (prop === 'transform') return transform;
          if (prop === 'setProperty') return () => {};
          return '';
        },
        set(_, prop, val) {
          if (prop === 'maxWidth') maxW = val;
          else if (prop === 'opacity') { opacity = val; log.push(`W:${name}:op`); }
          else if (prop === 'transform') { transform = val; log.push(`W:${name}:tf`); }
          return true;
        },
      });
      return el;
    };

    const a = makeTrackedEl('a', 90, 18);
    const b = makeTrackedEl('b', 90, 18);
    resolveTags([
      { el: a, key: 'k1', x: 200, y: 200, dCam: 10, hum: false, armed: false },
      { el: b, key: 'k2', x: 205, y: 202, dCam: 20, hum: false, armed: false },
    ], 800, 500, null);
    const firstWriteIdx = log.findIndex((x) => x.startsWith('W:'));
    const lastReadIdx = log.findLastIndex((x) => x.startsWith('R:'));
    assert.ok(lastReadIdx >= 0 && firstWriteIdx > lastReadIdx, `resolveTags reads before post-writes: ${log.join(',')}`);

    log.length = 0;
    const g1 = makeTrackedEl('g1', 90, 18);
    const g2 = makeTrackedEl('g2', 90, 18);
    graph.nodes = new Map([['t:1', { id: 't:1', fil: { id: 1 } }], ['t:2', { id: 't:2', fil: { id: 2 } }]]);
    resolveTagsG5([
      { el: g1, key: 't:1', x: 200, y: 200, nx: 200, ny: 200, r: 10, dCam: 10, hum: false, armed: false },
      { el: g2, key: 't:2', x: 320, y: 260, nx: 320, ny: 260, r: 10, dCam: 20, hum: false, armed: false },
    ], 800, 500, null, { obstacles: [], ellipses: [] });
    const gFirstWrite = log.findIndex((x) => x.startsWith('W:'));
    const gLastRead = log.findLastIndex((x) => x.startsWith('R:'));
    assert.ok(gLastRead >= 0 && gFirstWrite > gLastRead, `resolveTagsG5 reads before post-writes: ${log.join(',')}`);

    log.length = 0;
    const orgEl = makeTrackedEl('org', 120, 18);
    const r1 = makeTrackedEl('r1', 40, 14);
    const r2 = makeTrackedEl('r2', 40, 14);
    r1.__y = 0;
    r2.__y = 20;
    Object.assign(graph, {
      V: { THREE },
      host: null,
      g5: { islands: [], b2: { orgR: 80, rOut: 60, quarters: [] } },
      b2Badges: [],
      b2OrgEl: orgEl,
      regleG5: { x: 0, z: 0, grp: { position: new THREE.Vector3(), rotation: { y: 0 } }, els: [r1, r2] },
      iles: [{ il: { repo: 'r', x: 0, z: 0, R: 10 }, grp: { visible: true }, plaque: { position: new THREE.Vector3(), scale: new THREE.Vector3(1, 1, 1), center: new THREE.Vector2() }, w: 4, h: 0.01 }],
    });
    const cam = { position: new THREE.Vector3(0, 200, 400), matrixWorld: {}, getWorldDirection: (v) => v.set(0, 0, -1) };
    followIslands(cam, 250, 800);
    const fFirstWrite = log.findIndex((x) => x.startsWith('W:'));
    const fLastRead = log.findLastIndex((x) => x.startsWith('R:'));
    assert.ok(fLastRead >= 0 && fFirstWrite > fLastRead, `followIslands reads before writes: ${log.join(',')}`);
  } finally {
    env.restore();
  }
});
