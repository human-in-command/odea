import { CIRCUIT_GAP, circuitHierarchy, towerRadii } from './network-circuit-layout-pure.ts';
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

export function mendProjects({ repos, sessions, seats, nets, human }: MendRequest): TidyMove[] {
  const known: Map<string, At> = new Map(human ? [[human, { x: 0, z: 0 }]] : []);
  for (const n of sessions) {
    const ground = seats.get(n.repo), seat = ground?.seats.get(nameOf(n)), center = centerOf(ground);
    if (seat) known.set(n.id, { x: center.x + seat.x, z: center.z + seat.z });
  }
  const leads: Map<string, string> = new Map();
  const grounds = repos.map((repo) => {
    const members = sessions.filter((n) => n.repo === repo), names = new Set(members.map(nameOf));
    for (const [id, lead] of circuitHierarchy(members).parent) leads.set(id, lead);
    const ground = seats.get(repo), center = centerOf(ground);
    const hidden = [...ground?.seats || []].filter(([name]) => !names.has(name))
      .map(([, seat]) => ({ x: center.x + seat.x, z: center.z + seat.z, r: circuitRadius(0) }));
    return { ids: members.map((n) => n.id), hidden };
  });
  const byId = new Map(sessions.map((n) => [n.id, n]));
  return [...mendSeats(grounds, towerRadii(sessions, nets), CIRCUIT_GAP, { nets, known, leads })].map(([id, at]) => {
    const n = byId.get(id) as Citizen & { repo: string }, center = centerOf(seats.get(n.repo));
    return { repo: n.repo, name: nameOf(n), to: { x: at.x - center.x, z: at.z - center.z } };
  });
}

export function reorderMoves(end: Map<string, Ground>) {
  const moves = [...end].flatMap(([repo, ground]) => [...ground.seats].map(([name, seat]) => ({ repo, name, to: { x: seat.x, z: seat.z } })));
  return { moves, stands: new Map([...end].map(([repo, { size, at, lent }]) => [repo, { size, at, lent }])) };
}
