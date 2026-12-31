import { angularDiff } from './network-g5-angles-pure.ts';
import { extentOf } from './network-g5-measures-pure.ts';
import type { Island, Measures, Rim, Sharing } from './network-g5-measures-pure.ts';
import { facesSomeone, lentPlan, normKey } from './network-g5-perimeter-pure.ts';
import type { B2, Quarter, Satellite } from './network-g5-perimeter-pure.ts';

type At = { x: number; z: number };
type Angles = { teamAngles: Map<number | null, number>; peerAngles: Map<string, number> };
export type Bite = { home: At; center: At; lent: At; u: At; ring?: number };

const SPARE = 16, LOOSE = 0.7;
const LEFT = 0.3, TURN = 0.05, TURNS = 12, OUTWARD = 40, STEPS = 100;

export function heldCircle(home: Island[], rim: Rim, r: Measures) {
  if (!home.length) return rim.circle;
  const needed = Math.max(60, extentOf(home)) + r.circleMargin;
  if (needed > rim.circle) return needed + SPARE;
  return needed < rim.circle * LOOSE ? needed : rim.circle;
}

export function heldAngles(raw: Angles, rim: Rim | null | undefined, sharing: Sharing | null | undefined): Angles {
  if (!rim) return raw;
  if (rim.faced) return { teamAngles: new Map([...raw.teamAngles, ...rim.teams]), peerAngles: new Map([...raw.peerAngles, ...rim.peers]) };
  const known = (sharing?.teams || []).every((team) => rim.teams.has(team.id))
    && (sharing?.standalonePeers || []).every((peer) => rim.peers.has(normKey(peer.name || peer.handle)));
  return known ? { teamAngles: new Map(), peerAngles: new Map() } : raw;
}

function sideBySide(satellites: Satellite[]) {
  const far = Math.max(...satellites.map((sat) => sat.orbitR));
  const outer = satellites.filter((sat) => sat.orbitR === far), inner = satellites.filter((sat) => sat.orbitR !== far);
  return outer.flatMap((sat, i) => (inner[i] ? [sat, inner[i]] : [sat]));
}

export function rimOf(b2: B2, sharing: Sharing | null | undefined, { teamAngles, peerAngles }: Angles): Rim {
  const peers: Map<string, number> = new Map();
  const note = (sat: Satellite, angle: number) => { for (const key of [sat.name, sat.handle]) if (key) peers.set(normKey(key), angle); };
  for (const sat of b2.satellites) if (sat.standalone) note(sat, sat.angle);
  for (const quarter of b2.quarters) {
    const mine = sideBySide(b2.satellites.filter((sat) => !sat.standalone && sat.teamId === quarter.id));
    mine.forEach((sat, i) => note(sat, quarter.aMid + (i - (mine.length - 1) / 2) * 1e-3));
  }
  return { circle: b2.myCircleR, faced: facesSomeone(sharing, teamAngles, peerAngles),
    teams: new Map(b2.quarters.map((quarter) => [quarter.id, quarter.aMid])), peers };
}

export const heldBy = (lent: { team: number; turn: number } | undefined, quarter: Quarter) =>
  !!lent && lent.team === quarter.id && Math.abs(angularDiff(lent.turn, quarter.aMid)) <= TURN;

type Disc = At & { R: number };

const clear = (a: Disc, others: Disc[], gap: number) => others.every((b) => Math.hypot(a.x - b.x, a.z - b.z) >= a.R + b.R + gap);

export function heldBite(ground: Disc, { u, ring }: { u: At; ring: number }, share: number, rIn: number, taken: Disc[]): Bite | null {
  const along = (reach: number) => ({ x: ground.x + u.x * reach, z: ground.z + u.z * reach });
  const center = along(share * ground.R);
  if (Math.abs(rIn - ring) > LEFT * ground.R || !clear({ ...center, R: ground.R }, taken, 0)) return null;
  return { home: { x: ground.x, z: ground.z }, center, lent: along(ground.R), u, ring };
}

export function freeBite(ground: { R: number }, rIn: number, wanted: number, counts: [number, number], taken: Disc[], gap: number): Bite {
  const at = (step: number, k: number) => lentPlan(ground, { rIn: rIn + step * OUTWARD, aMid: wanted + (k % 2 ? 1 : -1) * Math.ceil(k / 2) * TURN }, ...counts);
  for (let step = 0; step < STEPS; step++) for (let k = 0; k <= 2 * TURNS; k++) {
    const plan = at(step, k);
    if (clear({ ...plan.center, R: ground.R }, taken, gap)) return plan;
  }
  return at(0, 0);
}
