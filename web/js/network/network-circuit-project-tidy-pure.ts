import { CIRCUIT_GAP, DISC_PAD, HELD_AIR, circuitHierarchy, middleOf, towerRadii } from './network-circuit-layout-pure.ts';
import type { Disc } from './network-circuit-layout-pure.ts';
import type { Citizen, Ground } from './network-circuit-places-pure.ts';
import type { Net } from './network-circuit-seating-pure.ts';
import { mendSeats } from './network-circuit-seat-pure.ts';
import { circuitRadius } from './network-circuit-size-pure.ts';

type At = { x: number; z: number };
export interface TidyMove { repo: string; name: string; to: At }
export interface MendRequest {
  repos: string[];
  sessions: Array<Citizen & { repo: string }>;
  seats: Map<string, Ground>;
  nets: Net[];
  human: string | null;
}

const nameOf = (n: Citizen) => n.chain || n.id;
const centerOf = (ground: Ground | undefined): At => ground?.at || { x: 0, z: 0 };

function standing(repo: string, ground: Ground, members: Citizen[], known: Map<string, At>, radii: Map<string, number>) {
  const names = new Set(members.map(nameOf)), center = centerOf(ground), small = circuitRadius(0);
  const ids = members.map((n) => n.id).filter((id) => known.has(id));
  const hidden = [...ground.seats].filter(([name]) => !names.has(name))
    .map(([, seat]) => ({ x: center.x + seat.x, z: center.z + seat.z, r: small }));
  const around = (now: Map<string, At>) => (ids.length
    ? middleOf(new Map(ids.map((id) => [id, now.get(id) as At])), (id) => radii.get(id) as number)
    : middleOf(new Map(hidden.map((disc, i) => [`${i}`, disc])), () => small));
  const grows = ground.lent ? ground.size / (around(known).R + DISC_PAD) : 1, share = 1 - 1 / grows;
  const u = ground.lent?.u || { x: 0, z: 0 }, aside = ground.aside || { x: 0, z: 0 };
  const drawn = (now: Map<string, At>) => {
    const { x, z, R } = around(now), size = grows * (R + DISC_PAD);
    return { x: x + aside.x + u.x * share * size, z: z + aside.z + u.z * share * size, r: size };
  };
  return { repo, ids, hidden, around, drawn, spread: grows * (1 + share) };
}

export function mendProjects({ repos, sessions, seats, nets, human }: MendRequest): TidyMove[] {
  const known: Map<string, At> = new Map(human ? [[human, { x: 0, z: 0 }]] : []), radii = towerRadii(sessions, nets);
  for (const n of sessions) {
    const ground = seats.get(n.repo), seat = ground?.seats.get(nameOf(n)), center = centerOf(ground);
    if (seat) known.set(n.id, { x: center.x + seat.x, z: center.z + seat.z });
  }
  const membersOf = (repo: string) => sessions.filter((n) => n.repo === repo);
  const leads: Map<string, string> = new Map(repos.flatMap((repo) => [...circuitHierarchy(membersOf(repo)).parent]));
  const all = [...seats].map(([repo, ground]) => standing(repo, ground, membersOf(repo), known, radii));
  const groundsOf = (now: Map<string, At>) => {
    const discs = new Map(all.map((one) => [one.repo, one.drawn(now)]));
    return all.filter((one) => repos.includes(one.repo)).map(({ repo, ids, hidden, around, spread }) => {
      const own = discs.get(repo) as Disc, { x, z, R } = around(now);
      const room = Math.min(...[...discs].map(([name, disc]) => (name === repo ? Infinity : Math.hypot(disc.x - own.x, disc.z - own.z) - disc.r - own.r - HELD_AIR)));
      return { ids, hidden, within: { x, z, r: R + Math.max(0, room) / spread } };
    });
  };
  const byId = new Map(sessions.map((n) => [n.id, n]));
  return [...mendSeats(groundsOf, radii, CIRCUIT_GAP, { nets, known, leads })].map(([id, at]) => {
    const n = byId.get(id) as Citizen & { repo: string }, center = centerOf(seats.get(n.repo));
    return { repo: n.repo, name: nameOf(n), to: { x: at.x - center.x, z: at.z - center.z } };
  });
}

export function reorderMoves(end: Map<string, Ground>) {
  const moves = [...end].flatMap(([repo, ground]) => [...ground.seats].map(([name, seat]) => ({ repo, name, to: { x: seat.x, z: seat.z } })));
  return { moves, stands: new Map([...end].map(([repo, { size, at, aside, lent }]) => [repo, { size, at, aside, lent }])) };
}
