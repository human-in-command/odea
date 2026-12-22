// @ts-check
// Network view, G5 layout: pure logic, neither DOM nor three: tested alone
// (tests/front/network/network-g5-layout.test.mjs).
//
// The G5 mockup (docs/maquettes/reseau-3d-v5*, mockups branch, the one the human chose)
// carried into the scene:
// - each repository is an island on the ground, with a radius large enough for its sessions;
//   islands stand around the human, the same air between neighbors, each on a side of its
//   own;
// - a session is a column on its island: its height says its context used; its place is given
//   by the age of its handoff chain (`network-places-pure.js`, shared by the views);
// - discussion threads float above the columns, on three floors (`threadFloor`): on top those
//   the human takes part in, in the middle those across repositories, at the bottom those of
//   a single repository (the more participants a thread has, the higher); a thread of a
//   single repository above its sessions, a thread of several repositories between their
//   sessions;
// - the human is in the center, at the guests' level, above the floor of their threads: the
//   view turns around them;
// - a graduated ruler on the left says what height measures.
// The layout is computed, not simulated: the sessions present give their places, however
// they arrived.
//
// Frame: ground in x, z; y upward; the camera looks from +z.
//
// The modules below keep this file as their single name: every symbol moved
// to the module that owns its concern, none rewritten; this file only re-exports
// them, and the private helpers two modules share are exported where they live.

export {
  G5,
  NO_REPOSITORY,
  clearOf,
  cmp,
  columnHead,
  columnHeight,
  coversName,
  extentOf,
  floorHeights,
  footprint,
  hidesHuman,
  islandHeight,
  nameHalf,
  namesTouch,
  plateWidth,
  straddle,
  threadFloor,
  unitOf
} from './network-g5-measures-pure.js';

export {
  angularDiff,
  circularMeanAngle,
  normalizeAngle,
  resolveCompassSlots
} from './network-g5-angles-pure.js';

export {
  layoutB2Perimeter,
  lentByTeam,
  lentPlaces,
  lentPlan,
  lentTeamOf,
  normKey
} from './network-g5-perimeter-pure.js';

export {
  placeOrder,
  placeProjects,
  projectAngle,
  projectRadius,
  seatProject,
  sessionSpacing,
  slot
} from './network-places-pure.js';

export {
  setGuests
} from './network-g5-islands-pure.js';

export {
  GLIDE,
  applyGlide,
  makeRoomForBite,
  membership,
  placesOf,
  planGlide
} from './network-g5-glide-pure.js';

export {
  layoutG5
} from './network-g5-layout-pure.js';

export {
  insideEllipse,
  vaultPoint,
  withSomeoneElse
} from './network-g5-vault-pure.js';

// The island topology, its tiers and its temporal stability (#1458): pure modules of their own,
// exported under one namespace each so the scene reads them from this single name.
export * as islandStreams from './network-streams-pure.js';
export * as islandTiers from './network-tiers-pure.js';
export * as islandStability from './network-stability-pure.js';
