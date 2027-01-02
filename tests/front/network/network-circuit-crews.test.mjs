import test from 'node:test';
import assert from 'node:assert/strict';

import {
  CREW_CACHE_TTL_MS,
  crewCacheDecision,
  extractCrewsFromStructure,
  isStructureRefreshScope,
  matchCrewRepo,
  missingSeatSlots,
  parseSeatSpecs,
  resolveCircuitCrews,
} from '../../../web/js/network/network-circuit-crews-pure.ts';
import {
  CREW_AUTHORITY_Y,
  CREW_BRACKET_Y,
  CREW_LEADER_FLOAT_LIFT,
  CREW_WIREFRAME_BASE_Y,
  bracketCurvePoints,
  dashedLineTriangles,
  findEmptySeatSpot,
  leaderRingGeometrySpec,
  placeCrewDomLabels,
  ribbonTriangles,
  wireframeCylinderTriangles,
} from '../../../web/js/network/network-circuit-crews-geo-pure.ts';

function sampleStructure() {
  return {
    id: 10,
    version: 3,
    structure: {
      name: 'Delivery Crew',
      plan: {
        seats: [
          { key: 'lead', name: 'Lead', held_by: 1 },
          { key: 'dev', name: 'Dev', above: 'lead', held_by: 1 },
          { key: 'tools', name: 'Tools', above: 'lead', held_by: 1 },
          { key: 'review', name: 'Review', above: 'lead', held_by: 1 },
          { key: 'captures', name: 'Captures', above: 'lead', held_by: 1 },
          { key: 'security', name: 'Security', above: 'lead', held_by: 1 },
        ],
      },
    },
    crews: [
      {
        id: 42,
        name: 'Core Crew',
        repository_id: 7,
        version: 3,
        holders: { lead: 1, dev: 1, tools: 1, review: 1 },
        seated: {
          lead: [{ id: 101, repo: 'app-alpha' }],
          dev: [{ id: 102, repo: 'app-alpha' }],
          tools: [{ id: 103, repo: 'app-alpha' }],
          review: [{ id: 104, repo: 'app-alpha' }],
        },
      },
    ],
  };
}

test('extractCrewsFromStructure ignores archived structures and respects crew version plans', () => {
  assert.deepEqual(extractCrewsFromStructure({ ...sampleStructure(), archived_at: '2026-01-01T00:00:00Z' }), []);

  const olderSeats = parseSeatSpecs([
    { key: 'lead', name: 'Lead', held_by: 1 },
    { key: 'worker', name: 'Worker', above: 'lead', held_by: 'unlimited' },
  ]);
  const view = sampleStructure();
  view.crews[0].version = 2;
  const extracted = extractCrewsFromStructure(view, new Map([[2, olderSeats]]));
  assert.equal(extracted.length, 1);
  assert.deepEqual(extracted[0].seats.map((s) => s.key), ['lead', 'worker']);
  assert.equal(extracted[0].seats[1].heldBy, 'unlimited');
});

test('missingSeatSlots handles finite held_by and unlimited seats', () => {
  assert.equal(missingSeatSlots({ key: 'a', name: 'A', above: null, heldBy: 1 }, 0), 1);
  assert.equal(missingSeatSlots({ key: 'a', name: 'A', above: null, heldBy: 1 }, 1), 0);
  assert.equal(missingSeatSlots({ key: 'a', name: 'A', above: null, heldBy: 3 }, 1), 2);
  assert.equal(missingSeatSlots({ key: 'a', name: 'A', above: null, heldBy: 2 }, 4), 0);
  assert.equal(missingSeatSlots({ key: 'u', name: 'U', above: null, heldBy: 'unlimited' }, 0), 1);
  assert.equal(missingSeatSlots({ key: 'u', name: 'U', above: null, heldBy: 'unlimited' }, 1), 0);
  assert.equal(missingSeatSlots({ key: 'u', name: 'U', above: null, heldBy: 'unlimited' }, 3), 0);
});

test('matchCrewRepo links via seated sessions first, then repository_id canonical/display/aliases', () => {
  const crews = extractCrewsFromStructure(sampleStructure());
  const islands = new Set(['app-alpha', 'app-beta', 'demo-web']);
  const projects = [
    { id: 7, canonicalKey: 'org/app-alpha', displayName: 'App Alpha', keyAliases: ['alpha-alias', 'app-alpha'] },
  ];

  assert.equal(matchCrewRepo(crews[0], new Map([[101, 'app-alpha']]), [], islands), 'app-alpha');
  assert.equal(matchCrewRepo(crews[0], new Map(), projects, islands), 'app-alpha');

  const byDisplay = [{ id: 7, canonicalKey: 'other', displayName: 'DEMO-WEB', keyAliases: [] }];
  assert.equal(matchCrewRepo(crews[0], new Map(), byDisplay, islands), 'demo-web');
  assert.equal(matchCrewRepo(crews[0], new Map(), [{ id: 99, canonicalKey: 'none', displayName: 'None', keyAliases: [] }], islands), null);
});

test('resolveCircuitCrews returns empty when no crews exist and leaves uncrewed projects untouched', () => {
  const islands = [
    { repo: 'app-alpha', x: 180, z: 0, R: 82 },
    { repo: 'app-beta', x: -180, z: 0, R: 52 },
    { repo: 'app-gamma', x: 0, z: 160, R: 46 },
  ];
  const sessions = [
    { nodeId: 's:101', sessionId: 101, repo: 'app-alpha', x: 205, z: 18, r: 8.8, h: 7, visible: true },
    { nodeId: 's:102', sessionId: 102, repo: 'app-alpha', x: 155, z: 18, r: 8.8, h: 7, visible: true },
    { nodeId: 's:103', sessionId: 103, repo: 'app-alpha', x: 155, z: -22, r: 8.8, h: 7, visible: true },
    { nodeId: 's:104', sessionId: 104, repo: 'app-alpha', x: 205, z: -22, r: 8.8, h: 7, visible: true },
    { nodeId: 's:201', sessionId: 201, repo: 'app-beta', x: -180, z: 0, r: 8.8, h: 7, visible: true },
  ];

  assert.deepEqual(resolveCircuitCrews([], islands, sessions, []).crews, []);

  const crews = extractCrewsFromStructure(sampleStructure());
  const plan = resolveCircuitCrews(crews, islands, sessions, []);
  assert.equal(plan.crews.length, 1);

  const resolved = plan.crews[0];
  assert.equal(resolved.repo, 'app-alpha');
  assert.equal(resolved.occupiedCount, 4);
  assert.equal(resolved.totalCount, 6);

  assert.equal(resolved.leaders.length, 1);
  assert.equal(resolved.leaders[0].seatKey, 'lead');
  assert.equal(resolved.leaders[0].nodeId, 's:101');
  assert.equal(resolved.authorityLines.length, 5);

  assert.equal(resolved.emptySeats.length, 2);
  assert.deepEqual(resolved.emptySeats.map((e) => e.seatName), ['Captures', 'Security']);

  const alphaSessions = sessions.filter((s) => s.repo === 'app-alpha');
  for (const empty of resolved.emptySeats) {
    const distCenter = Math.hypot(empty.x - islands[0].x, empty.z - islands[0].z);
    assert.ok(distCenter + empty.r <= islands[0].R + 1, `empty seat ${empty.seatName} stays within island`);
    for (const active of alphaSessions) {
      const d = Math.hypot(empty.x - active.x, empty.z - active.z);
      assert.ok(d >= empty.r + active.r + 1, `empty seat ${empty.seatName} does not overlap active ${active.nodeId}`);
    }
  }
  const betweenEmpty = Math.hypot(
    resolved.emptySeats[0].x - resolved.emptySeats[1].x,
    resolved.emptySeats[0].z - resolved.emptySeats[1].z,
  );
  assert.ok(betweenEmpty >= resolved.emptySeats[0].r + resolved.emptySeats[1].r + 1, 'empty seats do not overlap each other');
});

test('resolveCircuitCrews keeps brackets tight around crew seats when free agents or a second crew share one project', () => {
  const islands = [{ repo: 'shared-repo', x: 0, z: 0, R: 120 }];
  const sessions = [
    { nodeId: 's:1', sessionId: 1, repo: 'shared-repo', x: -65, z: -20, r: 8.8, h: 7, visible: true },
    { nodeId: 's:2', sessionId: 2, repo: 'shared-repo', x: -40, z: -20, r: 8.8, h: 7, visible: true },
    { nodeId: 's:3', sessionId: 3, repo: 'shared-repo', x: 65, z: 20, r: 8.8, h: 7, visible: true },
    { nodeId: 's:9', sessionId: 9, repo: 'shared-repo', x: 75, z: -70, r: 8.8, h: 7, visible: true },
  ];
  const crewA = {
    crewId: 1,
    crewName: 'Crew A',
    structureId: 1,
    structureName: 'Struct A',
    version: 1,
    repositoryId: null,
    seats: [
      { key: 'lead', name: 'Lead A', above: null, heldBy: 1 },
      { key: 'dev', name: 'Dev A', above: 'lead', heldBy: 1 },
    ],
    seated: { lead: [{ id: 1 }], dev: [{ id: 2 }] },
    holders: { lead: 1, dev: 1 },
  };
  const crewB = {
    crewId: 2,
    crewName: 'Crew B',
    structureId: 2,
    structureName: 'Struct B',
    version: 1,
    repositoryId: null,
    seats: [
      { key: 'lead', name: 'Lead B', above: null, heldBy: 1 },
      { key: 'qa', name: 'QA B', above: 'lead', heldBy: 1 },
    ],
    seated: { lead: [{ id: 3 }] },
    holders: { lead: 1 },
  };

  const plan = resolveCircuitCrews([crewA, crewB], islands, sessions, []);
  assert.equal(plan.crews.length, 2);
  const [a, b] = plan.crews;
  assert.ok(a.bounds.cx + a.bounds.rx < 20, 'crew A brackets embrace only crew A seats');
  assert.equal(b.emptySeats.length, 1);
  assert.equal(b.authorityLines.length, 1);
});

test('resolveCircuitCrews supports multi-level leaders (sub-lead with its own subordinates)', () => {
  const islands = [{ repo: 'org-repo', x: 0, z: 0, R: 90 }];
  const sessions = [
    { nodeId: 's:1', sessionId: 1, repo: 'org-repo', x: 0, z: -30, r: 8.8, h: 14, visible: true },
    { nodeId: 's:2', sessionId: 2, repo: 'org-repo', x: -30, z: 10, r: 8.8, h: 10, visible: true },
    { nodeId: 's:3', sessionId: 3, repo: 'org-repo', x: 30, z: 10, r: 8.8, h: 7, visible: true },
  ];
  const crew = {
    crewId: 5,
    crewName: 'Layered',
    structureId: 5,
    structureName: 'Layered',
    version: 1,
    repositoryId: null,
    seats: [
      { key: 'chief', name: 'Chief', above: null, heldBy: 1 },
      { key: 'sublead', name: 'Sublead', above: 'chief', heldBy: 1 },
      { key: 'builder', name: 'Builder', above: 'sublead', heldBy: 1 },
    ],
    seated: { chief: [{ id: 1 }], sublead: [{ id: 2 }], builder: [{ id: 3 }] },
    holders: { chief: 1, sublead: 1, builder: 1 },
  };
  const plan = resolveCircuitCrews([crew], islands, sessions, []);
  assert.deepEqual(plan.crews[0].leaders.map((l) => l.seatKey), ['chief', 'sublead']);
  assert.equal(plan.crews[0].authorityLines.length, 2);
});

test('isStructureRefreshScope and crewCacheDecision avoid redundant fetches while refreshing on structures.changed', () => {
  assert.equal(isStructureRefreshScope({ threads: true, pourtoi: true, sessions: true, network: true, thread: '*' }), true);
  assert.equal(isStructureRefreshScope({ catchUp: true }), true);
  assert.equal(isStructureRefreshScope({ threads: false, pourtoi: false, sessions: true, network: true, thread: null }), false);
  assert.equal(isStructureRefreshScope({ threads: true, pourtoi: true, sessions: false, network: true, thread: 42, families: ['message'], newMessage: true }), false);
  assert.equal(isStructureRefreshScope({ threads: true, pourtoi: true, sessions: true, network: true, thread: '*', only: [12] }), false);

  assert.equal(crewCacheDecision({ fetchedAtMs: null, dirty: false, inFlight: false }, 1000), 'fetch');
  assert.equal(crewCacheDecision({ fetchedAtMs: 1000, dirty: false, inFlight: false }, 1000 + CREW_CACHE_TTL_MS - 1), 'skip');
  assert.equal(crewCacheDecision({ fetchedAtMs: 1000, dirty: false, inFlight: false }, 1000 + CREW_CACHE_TTL_MS), 'fetch');
  assert.equal(crewCacheDecision({ fetchedAtMs: 1000, dirty: true, inFlight: false }, 1005), 'fetch');
  assert.equal(crewCacheDecision({ fetchedAtMs: 1000, dirty: true, inFlight: true }, 999999), 'skip');
});

test('placeCrewDomLabels flips empty seat label below when above is occupied and clamps inside viewport', () => {
  const placed = placeCrewDomLabels(
    [
      { id: 'seat-1', kind: 'seat', anchorX: 400, anchorY: 200, topY: 186, bottomY: 214, w: 80, h: 24, ahead: true },
      { id: 'badge-1', kind: 'badge', anchorX: 780, anchorY: 260, topY: 260, bottomY: 260, w: 96, h: 22, ahead: true },
      { id: 'behind', kind: 'seat', anchorX: 200, anchorY: 200, topY: 190, bottomY: 210, w: 60, h: 20, ahead: false },
    ],
    { width: 800, height: 600, zoneTop: 50, zoneBottom: 60 },
    [{ x: 350, y: 150, w: 100, h: 32 }],
  );
  assert.equal(placed[0].visible, true);
  assert.ok(placed[0].y > 214, 'empty seat label moves below cylinder when above slot is blocked');
  assert.equal(placed[1].visible, true);
  assert.ok(placed[1].x + 48 <= 800 - 6, 'crew badge stays clamped inside right viewport margin');
  assert.equal(placed[2].visible, false);
});

test('placeCrewDomLabels clears project plate for badge and minimizes overlap when crowded', () => {
  const plate = { x: 240, y: 246, w: 130, h: 28 };
  const [badge] = placeCrewDomLabels(
    [{ id: 'badge', kind: 'badge', anchorX: 374, anchorY: 252, topY: 252, bottomY: 252, w: 112, h: 24, ahead: true }],
    { width: 900, height: 600, zoneTop: 40, zoneBottom: 40 },
    [plate],
  );
  const badgeLeft = badge.x - 56;
  const badgeTop = badge.y - 24;
  assert.ok(badgeLeft >= plate.x + plate.w + 6 || badgeTop >= plate.y + plate.h + 6, 'badge clears project plate without biting its corner');

  const cardinalBlockers = [
    { x: 360, y: 150, w: 80, h: 28 },
    { x: 360, y: 218, w: 80, h: 28 },
    { x: 412, y: 185, w: 80, h: 28 },
    { x: 308, y: 185, w: 80, h: 28 },
  ];
  const [escaped] = placeCrewDomLabels(
    [{ id: 'seat-escape', kind: 'seat', anchorX: 400, anchorY: 200, topY: 186, bottomY: 214, w: 72, h: 24, ahead: true }],
    { width: 900, height: 600, zoneTop: 40, zoneBottom: 40 },
    cardinalBlockers,
  );
  const escapedBox = { x: escaped.x - 36, y: escaped.y - 24, w: 72, h: 24 };
  for (const b of cardinalBlockers) {
    const ox = Math.min(escapedBox.x + escapedBox.w, b.x + b.w) - Math.max(escapedBox.x, b.x);
    const oy = Math.min(escapedBox.y + escapedBox.h, b.y + b.h) - Math.max(escapedBox.y, b.y);
    assert.ok(ox <= 0 || oy <= 0, 'seat label uses extended clearance candidate instead of overlapping cardinal blocker');
  }

  const wall = { x: 200, y: 80, w: 230, h: 260 };
  const [minOverlap] = placeCrewDomLabels(
    [{ id: 'seat-wall', kind: 'seat', anchorX: 400, anchorY: 200, topY: 186, bottomY: 214, w: 80, h: 24, ahead: true }],
    { width: 900, height: 600, zoneTop: 40, zoneBottom: 40 },
    [wall],
  );
  assert.ok(minOverlap.x > 420, 'crowded fallback shifts right out of the obstacle wall instead of falling back to candidates[0]');
});

test('findEmptySeatSpot prefers open flank with higher clearance over cramped spot behind leader', () => {
  const island = { x: 0, z: 0, R: 72 };
  const obstacles = [
    { x: 26, z: 16, r: 8.8 },
    { x: 26, z: -18, r: 8.8 },
    { x: -16, z: -18, r: 8.8 },
    { x: -16, z: 16, r: 8.8 },
  ];
  const spot = findEmptySeatSpot(island, obstacles, { x: 26, z: 16 }, 8.8);
  const minClearance = Math.min(...obstacles.map((o) => Math.hypot(spot.x - o.x, spot.z - o.z) - (o.r + 8.8)));
  assert.ok(minClearance >= 14, `expected airy clearance >= 14, got ${minClearance.toFixed(1)}`);
  assert.ok(spot.x < 0, `expected spot on open left flank (x < 0), got (${spot.x.toFixed(1)}, ${spot.z.toFixed(1)})`);
});

test('pure 3D geometry builders emit finite non-empty triangle buffers', () => {
  const bounds = { cx: 100, cz: 0, rx: 45, rz: 35, serifLen: 10, halfSpan: 0.34 * Math.PI };
  const leftPts = bracketCurvePoints(bounds, 'left');
  const rightPts = bracketCurvePoints(bounds, 'right');
  assert.ok(leftPts.length > 10 && rightPts.length === leftPts.length);
  assert.ok(leftPts[0].x > leftPts[1].x, 'left bracket top serif points inward (+x)');
  assert.ok(rightPts[0].x < rightPts[1].x, 'right bracket top serif points inward (-x)');

  const bracketTris = ribbonTriangles(leftPts, 2.1, CREW_BRACKET_Y);
  assert.equal(bracketTris.length % 9, 0);
  assert.ok(bracketTris.length > 0 && bracketTris.every(Number.isFinite));

  const dashTris = dashedLineTriangles({ x: 0, z: 0 }, { x: 40, z: 30 }, CREW_AUTHORITY_Y);
  assert.equal(dashTris.length % 9, 0);
  assert.ok(dashTris.length > 0 && dashTris.every(Number.isFinite));

  const wireTris = wireframeCylinderTriangles(20, -10, 8.8, 7, CREW_WIREFRAME_BASE_Y);
  assert.equal(wireTris.length % 9, 0);
  assert.ok(wireTris.length > 0 && wireTris.every(Number.isFinite));

  const spec = leaderRingGeometrySpec(8.8, 12);
  assert.equal(spec.floatY, 12 + CREW_LEADER_FLOAT_LIFT);
  assert.ok(spec.ringRadius > 8.8 && spec.collarOuter > spec.collarInner);
});
