// @ts-check
// Frame: ground in x, z; y upward; camera looks from +z.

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
  withSomeoneElse
} from './network-g5-vault-pure.js';

// Island topology, tiers, and stability (#1458) re-exported under stable namespaces.
export * as islandStreams from './network-streams-pure.js';
export * as islandTiers from './network-tiers-pure.js';
export * as islandStability from './network-stability-pure.js';
