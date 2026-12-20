// Behavioral export-preservation guards for split modules (zero source-text reads).
import assert from 'node:assert/strict';
import { test } from 'node:test';

const CORE_EXPORTS = [
  '$', '$$', 'DECISION_KIND', 'ENROLL_STATE', 'HUMAN_TYPE', 'ORDER_STATE',
  'ageS', 'ago', 'agoView', 'all', 'api', 'appendAll', 'byRepo', 'call', 'clear',
  'clearTints', 'copyButton', 'copyNotice', 'copyText', 'doSessionName',
  'editorialSlotColors', 'errorBox', 'fmtHM', 'fmtHMS', 'h', 'hasRepo',
  'humanAgent', 'ident', 'identText', 'ifText', 'inResumption', 'lifeAgeS',
  'machineLabel', 'modelBadge', 'modelLabel', 'navigate', 'now', 'parse', 'plural',
  'readFile', 'recordServerClock', 'reopenApi', 'repoHead', 'sendFile',
  'sessionAddress', 'sessionNameEl', 'sessionState', 'sessionStyle', 'signal',
  'span', 'statePill', 'statePoint', 'svgIcon', 'tag', 'textPresence',
  'timeDateWhen', 'toolLabel', 'toolName', 'viewText', 'when',
];

const NETWORK_STYLE_EXPORTS = [
  'DA', 'currentTrack', 'drawBandBar', 'drawBurst', 'drawCrown', 'drawCrystal',
  'drawDisk', 'drawEngraving', 'drawFramePlate', 'drawFut', 'drawGlass',
  'drawHaloSlot', 'drawHead', 'drawLintel', 'drawPlinth', 'drawRing',
  'drawRingHuman', 'drawSky', 'drawSlice', 'makeIsland', 'makeUnite',
  'sceneCurrentFloor', 'vault', 'vaultRotation',
];

const REACTIONS_CATALOG_EXPORTS = [
  'SET', 'LABELS', 'QUICK_SET', 'CATEGORIES_EMOJIS', 'ALL_LABELS',
];

const SESSIONS_GAUGE_EXPORTS = [
  'GAUGE_THRESHOLD', 'ALERT_THRESHOLD', 'ringLevel', 'maxText', 'measureState',
  'contextText', 'contextTitle', 'workGauge', 'contextGauge', 'contextTooLarge',
];

test('core.js preserves all public exports in bare Node without DOM', async () => {
  const Core = await import('../../web/js/core.js');
  for (const sym of CORE_EXPORTS) {
    assert.ok(sym in Core, `web/js/core.js is missing public export '${sym}'`);
  }
});

test('network-style.js preserves all 24 public exports in bare Node without DOM', async () => {
  const NS = await import('../../web/js/network-style.js');
  for (const sym of NETWORK_STYLE_EXPORTS) {
    assert.ok(sym in NS, `web/js/network-style.js is missing public export '${sym}'`);
  }
});

test('reactions-pure.js re-exports all 5 catalog symbols from reactions-catalog-pure.js', async () => {
  const R = await import('../../web/js/reactions-pure.js');
  const C = await import('../../web/js/reactions-catalog-pure.js');
  for (const sym of REACTIONS_CATALOG_EXPORTS) {
    assert.equal(R[sym], C[sym], `reactions-pure.js must re-export '${sym}' identically`);
  }
});

test('sessions-pure.js re-exports all 10 gauge/context symbols from sessions-gauges-pure.js', async () => {
  const S = await import('../../web/js/sessions-pure.js');
  const G = await import('../../web/js/sessions-gauges-pure.js');
  for (const sym of SESSIONS_GAUGE_EXPORTS) {
    assert.equal(S[sym], G[sym], `sessions-pure.js must re-export '${sym}' identically`);
  }
});
